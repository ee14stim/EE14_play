package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/go-mp3"
)

// Playback format shared by the whole app: 44100 Hz, stereo, signed 16-bit LE.
const (
	sampleRate    = 44100
	channelCount  = 2
	bytesPerFrame = channelCount * 2 // 4 bytes per stereo frame
)

// Track is a fully decoded audio file, ready for playback and display.
type Track struct {
	Path     string
	Name     string
	PCM      []byte // interleaved stereo int16 LE at sampleRate
	Duration time.Duration

	// Source stream info, shown in the header.
	SrcRate     int
	SrcChans    int
	SrcBits     int
	Kind        string // "WAV", "WAV (float)" or "MP3"
	BitrateKbps int    // average bitrate, MP3 only (0 when unknown)

	// Waveform peaks per playback channel: peaks[0] is the left channel,
	// peaks[1] the right one. Mono sources feed both, so both sets match.
	peaks [channelCount][]peak
}

// Frames returns the number of stereo frames in PCM.
func (t *Track) Frames() int { return len(t.PCM) / bytesPerFrame }

// streamInfo describes the source stream a PCM buffer was decoded from.
type streamInfo struct {
	rate        int
	chans       int
	bits        int
	kind        string
	bitrateKbps int
	isFloat     bool
}

// decodeFile decodes a .wav or .mp3 file into playback PCM plus waveform peaks.
func decodeFile(path string) (*Track, error) {
	return decodeFileCtx(context.Background(), path, nil)
}

// decodeFileCtx is decodeFile with cancellation and progress reporting.
// progress, when non-nil, is called with values in [0, 1] as loading advances;
// cancelling ctx abandons the decode (and any ffmpeg child process) early.
func decodeFileCtx(ctx context.Context, path string, progress func(float64)) (*Track, error) {
	ext := strings.ToLower(filepath.Ext(path))
	report := func(f float64) {
		if progress != nil {
			progress(f)
		}
	}

	var (
		raw  []byte // source PCM, interleaved, native sample format
		info streamInfo
		err  error
		// ready is true when raw already is in the playback format, in which
		// case the conversion pass is skipped.
		ready bool
	)
	switch ext {
	case ".wav":
		raw, info, err = decodeWAV(path)
	case ".mp3":
		// An installed ffmpeg decodes about ten times faster than the pure-Go
		// decoder, which is what keeps long files responsive.
		if exe, ok := lookFFmpeg(); ok {
			raw, info, err = decodeMP3FFmpeg(ctx, exe, path, func(frac float64) { report(frac * 0.85) })
			ready = err == nil
		} else {
			raw, info, err = decodeMP3(ctx, path, func(frac float64) { report(frac * 0.85) })
		}
	default:
		return nil, fmt.Errorf("unsupported file type %q", ext)
	}
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	pcm := raw
	if !ready {
		srcFrames := 0
		if frameSize := info.chans * info.bits / 8; frameSize > 0 {
			srcFrames = len(raw) / frameSize
		}
		report(0.85)
		pcm = convertToPlayback(raw, info.rate, info.chans, info.bits, info.isFloat, srcFrames)
	}

	t := &Track{
		Path:        path,
		Name:        filepath.Base(path),
		PCM:         pcm,
		Duration:    time.Duration(len(pcm)/bytesPerFrame) * time.Second / sampleRate,
		SrcRate:     info.rate,
		SrcChans:    info.chans,
		SrcBits:     info.bits,
		Kind:        info.kind,
		BitrateKbps: info.bitrateKbps,
	}
	report(0.95)
	t.peaks[0], t.peaks[1] = computePeaks(pcm)
	report(1)
	return t, nil
}

// decodeMP3 decodes an MP3 stream to 16-bit stereo PCM at its native rate.
// go-mp3 always decodes to stereo signed 16-bit LE. progress receives the
// fraction of the compressed file consumed so far.
func decodeMP3(ctx context.Context, path string, progress func(float64)) ([]byte, streamInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, streamInfo{}, err
	}
	defer f.Close()

	total := int64(0)
	if fi, err := f.Stat(); err == nil {
		total = fi.Size()
	}
	dec, err := mp3.NewDecoder(&ctxReader{ctx: ctx, r: f, total: total, progress: progress})
	if err != nil {
		return nil, streamInfo{}, fmt.Errorf("decode mp3: %w", err)
	}
	raw, err := io.ReadAll(dec)
	if err != nil {
		return nil, streamInfo{}, fmt.Errorf("decode mp3: %w", err)
	}
	info := streamInfo{rate: dec.SampleRate(), chans: 2, bits: 16, kind: "MP3"}
	// Average bitrate = file size / decoded duration; good enough for the header.
	if fi, err := f.Stat(); err == nil {
		secs := float64(len(raw)) / float64(bytesPerFrame) / float64(dec.SampleRate())
		if secs > 0 {
			info.bitrateKbps = int(math.Round(float64(fi.Size()) * 8 / secs / 1000))
		}
	}
	return raw, info, nil
}

// ctxReader feeds the MP3 decoder: it stops reading once ctx is done and
// reports how much of the compressed file has been consumed.
type ctxReader struct {
	ctx      context.Context
	r        io.Reader
	total    int64
	read     int64
	progress func(float64)
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.r.Read(p)
	if n > 0 {
		c.read += int64(n)
		if c.progress != nil && c.total > 0 {
			c.progress(float64(c.read) / float64(c.total))
		}
	}
	return n, err
}

// ffmpegOnce and ffmpegExe cache the lookup of the ffmpeg executable, which
// decodes MP3 files when installed; without it go-mp3 does the decoding.
var (
	ffmpegOnce sync.Once
	ffmpegExe  string
)

// lookFFmpeg returns the path of the installed ffmpeg executable, if any.
func lookFFmpeg() (string, bool) {
	ffmpegOnce.Do(func() {
		if p, err := exec.LookPath("ffmpeg"); err == nil {
			ffmpegExe = p
		}
	})
	return ffmpegExe, ffmpegExe != ""
}

// parseFFmpegDuration extracts the duration from an ffmpeg banner line such as
// "  Duration: 00:22:08.25, start: 0.025057, bitrate: 192 kb/s".
func parseFFmpegDuration(line string) (time.Duration, bool) {
	const tag = "Duration: "
	i := strings.Index(line, tag)
	if i < 0 {
		return 0, false
	}
	rest := line[i+len(tag):]
	if j := strings.IndexByte(rest, ','); j >= 0 {
		rest = rest[:j]
	}
	parts := strings.Split(strings.TrimSpace(rest), ":")
	if len(parts) != 3 {
		return 0, false
	}
	h, errH := strconv.Atoi(parts[0])
	m, errM := strconv.Atoi(parts[1])
	sec, errS := strconv.ParseFloat(parts[2], 64)
	if errH != nil || errM != nil || errS != nil {
		return 0, false
	}
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute +
		time.Duration(sec*float64(time.Second)), true
}

// lastLine returns the last non-empty line of s.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) == 0 {
		return ""
	}
	return strings.TrimSpace(lines[len(lines)-1])
}

// decodeMP3FFmpeg decodes path with an ffmpeg executable straight into the
// playback format (44100 Hz stereo signed 16-bit LE), so no conversion pass is
// needed afterwards. progress receives the fraction of the expected output
// decoded so far; it stays at 0 until ffmpeg has announced the duration.
func decodeMP3FFmpeg(ctx context.Context, exe, path string, progress func(float64)) ([]byte, streamInfo, error) {
	cmd := exec.CommandContext(ctx, exe,
		"-hide_banner", "-nostdin", "-v", "info", "-nostats",
		"-i", path,
		"-vn", "-map", "0:a:0",
		"-f", "s16le", "-acodec", "pcm_s16le", "-ac", "2", "-ar", strconv.Itoa(sampleRate),
		"pipe:1",
	)
	hideWindow(cmd)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, streamInfo{}, fmt.Errorf("ffmpeg: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, streamInfo{}, fmt.Errorf("ffmpeg: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, streamInfo{}, fmt.Errorf("ffmpeg: %w", err)
	}

	// The banner on stderr carries the total duration; all stderr lines are kept
	// so that a failure can report ffmpeg's last message.
	var (
		totalNs    atomic.Int64
		stderrBuf  strings.Builder // written by the scanner goroutine only
		stderrDone = make(chan struct{})
	)
	go func() {
		defer close(stderrDone)
		sc := bufio.NewScanner(stderr)
		sc.Buffer(make([]byte, 0, 4096), 64*1024)
		for sc.Scan() {
			line := sc.Text()
			stderrBuf.WriteString(line)
			stderrBuf.WriteByte('\n')
			if d, ok := parseFFmpegDuration(line); ok {
				totalNs.Store(int64(d))
			}
		}
	}()

	var pcm []byte
	if d := time.Duration(totalNs.Load()); d > 0 {
		frames := int(int64(d) * sampleRate / int64(time.Second))
		pcm = make([]byte, 0, frames*bytesPerFrame)
	}
	buf := make([]byte, 256*1024)
	for {
		n, rerr := stdout.Read(buf)
		if n > 0 {
			pcm = append(pcm, buf[:n]...)
			if progress != nil {
				if d := totalNs.Load(); d > 0 {
					expected := float64(d) / float64(time.Second) * float64(sampleRate) * float64(bytesPerFrame)
					frac := float64(len(pcm)) / expected
					if frac > 1 {
						frac = 1
					}
					progress(frac)
				}
			}
		}
		if rerr != nil {
			break
		}
	}

	<-stderrDone
	werr := cmd.Wait()
	if cerr := ctx.Err(); cerr != nil {
		return nil, streamInfo{}, cerr
	}
	if werr != nil {
		if msg := lastLine(stderrBuf.String()); msg != "" {
			return nil, streamInfo{}, fmt.Errorf("ffmpeg: %v (%s)", werr, msg)
		}
		return nil, streamInfo{}, fmt.Errorf("ffmpeg: %w", werr)
	}
	if len(pcm) == 0 {
		return nil, streamInfo{}, errors.New("ffmpeg: decoded no audio")
	}
	info := streamInfo{rate: sampleRate, chans: channelCount, bits: 16, kind: "MP3"}
	// Average bitrate = file size / decoded duration; good enough for the header.
	if fi, err := os.Stat(path); err == nil {
		secs := float64(len(pcm)/bytesPerFrame) / float64(sampleRate)
		if secs > 0 {
			info.bitrateKbps = int(math.Round(float64(fi.Size()) * 8 / secs / 1000))
		}
	}
	return pcm, info, nil
}

// wavFormat holds the fields of a WAV "fmt " chunk we care about.

// wavFormat holds the fields of a WAV "fmt " chunk we care about.
type wavFormat struct {
	tag      uint16 // 1 = PCM, 3 = IEEE float
	channels int
	rate     int
	bits     int
}

// decodeWAV parses a RIFF/WAVE file and returns its raw PCM data chunk.
func decodeWAV(path string) ([]byte, streamInfo, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, streamInfo{}, err
	}
	f, data, err := parseWAV(b)
	if err != nil {
		return nil, streamInfo{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	info := streamInfo{rate: f.rate, chans: f.channels, bits: f.bits, kind: "WAV", isFloat: f.tag == 3}
	if f.tag == 3 {
		info.kind = "WAV (float)"
	}
	return data, info, nil
}

// parseWAV walks the RIFF chunks of b and returns the format and data chunk.
// It accepts PCM (8/16/24/32-bit), IEEE float (32/64-bit) and WAVE_FORMAT_EXTENSIBLE.
func parseWAV(b []byte) (wavFormat, []byte, error) {
	var f wavFormat
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return f, nil, errors.New("not a RIFF/WAVE file")
	}

	var (
		haveFmt  bool
		haveData bool
		data     []byte
	)
	off := 12
	for off+8 <= len(b) {
		id := string(b[off : off+4])
		size := int(binary.LittleEndian.Uint32(b[off+4 : off+8]))
		body := off + 8
		end := body + size
		if end > len(b) || end < body { // truncated chunk
			end = len(b)
		}

		switch id {
		case "fmt ":
			if end-body < 16 {
				return f, nil, errors.New("fmt chunk too small")
			}
			f.tag = binary.LittleEndian.Uint16(b[body:])
			f.channels = int(binary.LittleEndian.Uint16(b[body+2:]))
			f.rate = int(binary.LittleEndian.Uint32(b[body+4:]))
			f.bits = int(binary.LittleEndian.Uint16(b[body+14:]))
			if f.tag == 0xFFFE && end-body >= 40 {
				// WAVE_FORMAT_EXTENSIBLE: the real format tag is the first
				// two bytes of the SubFormat GUID at offset 24 of the chunk.
				f.tag = binary.LittleEndian.Uint16(b[body+24:])
			}
			haveFmt = true
		case "data":
			data = b[body:end]
			haveData = true
		}

		off = body + size
		if size%2 == 1 {
			off++ // chunks are word-aligned
		}
	}

	if !haveFmt {
		return f, nil, errors.New("missing fmt chunk")
	}
	if f.tag != 1 && f.tag != 3 {
		return f, nil, fmt.Errorf("unsupported WAV encoding (format tag %d)", f.tag)
	}
	if f.channels < 1 || f.rate <= 0 {
		return f, nil, fmt.Errorf("invalid WAV format (%d ch, %d Hz)", f.channels, f.rate)
	}
	switch f.bits {
	case 8, 16, 24, 32:
	case 64:
		if f.tag != 3 {
			return f, nil, fmt.Errorf("unsupported WAV bit depth %d", f.bits)
		}
	default:
		return f, nil, fmt.Errorf("unsupported WAV bit depth %d", f.bits)
	}
	if !haveData {
		return f, nil, errors.New("missing data chunk")
	}
	return f, data, nil
}

// convertToPlayback converts raw interleaved PCM (at srcRate with srcChans
// channels) into the app's playback format: 44100 Hz, stereo, signed 16-bit
// LE. Sample rates are converted with linear interpolation; mono is duplicated
// to both channels and streams with more than two channels keep channels 0/1.
func convertToPlayback(raw []byte, srcRate, srcChans, srcBits int, isFloat bool, srcFrames int) []byte {
	bytesPerSample := srcBits / 8
	frameSize := bytesPerSample * srcChans
	if srcFrames <= 0 || frameSize <= 0 || bytesPerSample <= 0 {
		return nil
	}
	if maxFrames := len(raw) / frameSize; srcFrames > maxFrames {
		srcFrames = maxFrames
	}

	// Fast path: 16-bit PCM that already runs at the playback rate needs no
	// resampling. Copy stereo data directly and duplicate mono without going
	// through the per-sample float loop.
	if !isFloat && srcBits == 16 && srcRate == sampleRate {
		switch srcChans {
		case channelCount:
			out := make([]byte, srcFrames*bytesPerFrame)
			copy(out, raw[:srcFrames*bytesPerFrame])
			return out
		case 1:
			out := make([]byte, srcFrames*bytesPerFrame)
			for i := 0; i < srcFrames; i++ {
				s := raw[i*2 : i*2+2]
				o := out[i*bytesPerFrame:]
				o[0], o[1] = s[0], s[1]
				o[2], o[3] = s[0], s[1]
			}
			return out
		}
	}

	ratio := 1.0
	outFrames := srcFrames
	if srcRate != sampleRate && srcRate > 0 {
		ratio = float64(srcRate) / float64(sampleRate)
		outFrames = int(math.Round(float64(srcFrames) / ratio))
	}

	out := make([]byte, outFrames*bytesPerFrame)
	for i := 0; i < outFrames; i++ {
		pos := float64(i) * ratio
		i0 := int(pos)
		if i0 >= srcFrames {
			i0 = srcFrames - 1
		}
		i1 := i0 + 1
		if i1 >= srcFrames {
			i1 = srcFrames - 1
		}
		frac := float32(pos - float64(i0))

		for ch := 0; ch < channelCount; ch++ {
			srcCh := ch
			if srcCh >= srcChans {
				srcCh = 0 // mono source feeds both output channels
			}
			v0 := sampleAt(raw, i0, srcCh, srcChans, bytesPerSample, srcBits, isFloat)
			v1 := sampleAt(raw, i1, srcCh, srcChans, bytesPerSample, srcBits, isFloat)
			v := v0 + (v1-v0)*frac
			binary.LittleEndian.PutUint16(out[i*bytesPerFrame+ch*2:], uint16(toInt16(v)))
		}
	}
	return out
}

// sampleAt reads one sample as a float in [-1, 1].
func sampleAt(raw []byte, frame, ch, chans, bytesPerSample, bits int, isFloat bool) float32 {
	off := (frame*chans + ch) * bytesPerSample
	switch {
	case isFloat && bits == 32:
		return math.Float32frombits(binary.LittleEndian.Uint32(raw[off:]))
	case isFloat && bits == 64:
		return float32(math.Float64frombits(binary.LittleEndian.Uint64(raw[off:])))
	case bits == 8:
		return (float32(raw[off]) - 128) / 128
	case bits == 16:
		return float32(int16(binary.LittleEndian.Uint16(raw[off:]))) / 32768
	case bits == 24:
		v := int32(raw[off]) | int32(raw[off+1])<<8 | int32(raw[off+2])<<16
		v = (v << 8) >> 8 // sign-extend 24 -> 32 bits
		return float32(v) / 8388608
	case bits == 32:
		return float32(int32(binary.LittleEndian.Uint32(raw[off:]))) / 2147483648
	}
	return 0
}

// toInt16 converts a float sample in [-1, 1] to signed 16-bit PCM.
func toInt16(v float32) int16 {
	s := v * 32767
	if s > 32767 {
		return 32767
	}
	if s < -32768 {
		return -32768
	}
	return int16(s)
}
