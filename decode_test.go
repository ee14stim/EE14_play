package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// buildWAV encodes interleaved samples (in [-1, 1]) into a RIFF/WAVE byte slice.
// tag 1 = PCM (8/16/24/32-bit), tag 3 = IEEE float (32/64-bit).
// With extraChunk a harmless LIST chunk is placed before "fmt " to exercise
// chunk skipping.
func buildWAV(rate, chans, bits int, tag uint16, samples []float32, extraChunk bool) []byte {
	bytesPerSample := bits / 8
	data := make([]byte, len(samples)*bytesPerSample)
	for i, v := range samples {
		off := i * bytesPerSample
		switch {
		case tag == 3 && bits == 32:
			binary.LittleEndian.PutUint32(data[off:], math.Float32bits(v))
		case tag == 3 && bits == 64:
			binary.LittleEndian.PutUint64(data[off:], math.Float64bits(float64(v)))
		case bits == 8:
			data[off] = byte(int(v*127) + 128)
		case bits == 16:
			binary.LittleEndian.PutUint16(data[off:], uint16(int16(v*32767)))
		case bits == 24:
			n := int32(v * 8388607)
			data[off] = byte(n)
			data[off+1] = byte(n >> 8)
			data[off+2] = byte(n >> 16)
		case bits == 32:
			binary.LittleEndian.PutUint32(data[off:], uint32(int32(v*2147483647)))
		}
	}

	blockAlign := chans * bytesPerSample
	var body bytes.Buffer
	if extraChunk {
		body.WriteString("LIST")
		body.Write([]byte{4, 0, 0, 0})
		body.WriteString("INFO")
	}
	body.WriteString("fmt ")
	binary.Write(&body, binary.LittleEndian, uint32(16))
	binary.Write(&body, binary.LittleEndian, tag)
	binary.Write(&body, binary.LittleEndian, uint16(chans))
	binary.Write(&body, binary.LittleEndian, uint32(rate))
	binary.Write(&body, binary.LittleEndian, uint32(rate*blockAlign))
	binary.Write(&body, binary.LittleEndian, uint16(blockAlign))
	binary.Write(&body, binary.LittleEndian, uint16(bits))
	body.WriteString("data")
	binary.Write(&body, binary.LittleEndian, uint32(len(data)))
	body.Write(data)

	var out bytes.Buffer
	out.WriteString("RIFF")
	binary.Write(&out, binary.LittleEndian, uint32(body.Len()+4))
	out.WriteString("WAVE")
	out.Write(body.Bytes())
	return out.Bytes()
}

// sineSamples returns frames of interleaved sine wave samples in [-1, 1].
func sineSamples(rate, chans, frames int, freq float64, amp float32) []float32 {
	s := make([]float32, frames*chans)
	for i := 0; i < frames; i++ {
		v := amp * float32(math.Sin(2*math.Pi*freq*float64(i)/float64(rate)))
		for ch := 0; ch < chans; ch++ {
			s[i*chans+ch] = v
		}
	}
	return s
}

func pcmAt(t *testing.T, pcm []byte, frame, ch int) float32 {
	t.Helper()
	off := frame*bytesPerFrame + ch*2
	if off+2 > len(pcm) {
		t.Fatalf("frame %d out of range (%d bytes)", frame, len(pcm))
	}
	return float32(int16(binary.LittleEndian.Uint16(pcm[off:]))) / 32768
}

func writeTempFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDecodeFileWAV16Stereo(t *testing.T) {
	dir := t.TempDir()
	const rate, chans, frames = 44100, 2, 44100 // exactly 1 second
	wav := buildWAV(rate, chans, 16, 1, sineSamples(rate, chans, frames, 440, 0.8), true)
	path := writeTempFile(t, dir, "sine.wav", wav)

	track, err := decodeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if track.Duration != time.Second {
		t.Errorf("duration = %v, want 1s", track.Duration)
	}
	if got := len(track.PCM); got != frames*bytesPerFrame {
		t.Fatalf("pcm length = %d, want %d", got, frames*bytesPerFrame)
	}
	if track.Kind != "WAV" || track.SrcRate != rate || track.SrcChans != 2 || track.SrcBits != 16 {
		t.Errorf("unexpected stream info: %+v", track)
	}
	if track.Name != "sine.wav" {
		t.Errorf("name = %q", track.Name)
	}
	// Compare against the source wave at a few frames.
	for _, f := range []int{0, 100, 500, 1000, 22050, 44099} {
		want := 0.8 * float32(math.Sin(2*math.Pi*440*float64(f)/rate))
		for ch := 0; ch < 2; ch++ {
			if got := pcmAt(t, track.PCM, f, ch); math.Abs(float64(got-want)) > 1e-3 {
				t.Errorf("frame %d ch %d = %v, want %v", f, ch, got, want)
			}
		}
	}
	if len(track.peaks[0]) == 0 || len(track.peaks[1]) == 0 {
		t.Fatal("peaks not computed for both channels")
	}
}

func TestDecodeFileStereoPeaksPerChannel(t *testing.T) {
	dir := t.TempDir()
	const rate, chans, frames = 44100, 2, 4410 // 0.1 second
	samples := make([]float32, frames*chans)
	for i := 0; i < frames; i++ {
		samples[2*i] = 0.8 * float32(math.Sin(2*math.Pi*440*float64(i)/rate)) // left loud, right silent
	}
	wav := buildWAV(rate, chans, 16, 1, samples, true)

	track, err := decodeFile(writeTempFile(t, dir, "left-only.wav", wav))
	if err != nil {
		t.Fatal(err)
	}
	if len(track.peaks[0]) == 0 || len(track.peaks[1]) == 0 {
		t.Fatal("peaks not computed for both channels")
	}
	var lMax, rMax int16
	for _, p := range track.peaks[0] {
		if p.max > lMax {
			lMax = p.max
		}
	}
	for _, p := range track.peaks[1] {
		if p.max > rMax {
			rMax = p.max
		}
	}
	if lMax < 20000 {
		t.Errorf("left channel peak max = %d, want ~26000", lMax)
	}
	if rMax != 0 {
		t.Errorf("right channel peak max = %d, want 0 (silent)", rMax)
	}
}

func TestDecodeFileMonoResampled(t *testing.T) {
	dir := t.TempDir()
	const rate, chans, frames = 22050, 1, 11025 // 0.5 second mono, half the playback rate
	wav := buildWAV(rate, chans, 16, 1, sineSamples(rate, chans, frames, 440, 0.8), false)
	path := writeTempFile(t, dir, "mono22k.wav", wav)

	track, err := decodeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Resampling must preserve the duration: 0.5s at 44100 Hz = 22050 frames.
	if d := track.Duration - 500*time.Millisecond; d < -2*time.Millisecond || d > 2*time.Millisecond {
		t.Errorf("duration = %v, want ~500ms", track.Duration)
	}
	// Mono is duplicated to both output channels.
	mid := 11025 // 0.25s in
	l, r := pcmAt(t, track.PCM, mid, 0), pcmAt(t, track.PCM, mid, 1)
	if l != r {
		t.Errorf("mono channels differ: L=%v R=%v", l, r)
	}
	// Output frame 11050 maps to source frame 5525 (ratio 0.5), where the
	// 440 Hz sine is at its positive peak (~0.8).
	want := 0.8 * float32(math.Sin(2*math.Pi*440*float64(5525)/rate))
	if got := pcmAt(t, track.PCM, 11050, 0); math.Abs(float64(got-want)) > 0.05 {
		t.Errorf("resampled sample = %v, want ~%v", got, want)
	}
	if track.SrcRate != rate || track.SrcChans != 1 {
		t.Errorf("unexpected stream info: %+v", track)
	}
}

func TestDecodeFileWAVFormats(t *testing.T) {
	tests := []struct {
		name  string
		rate  int
		chans int
		bits  int
		tag   uint16
		kind  string
	}{
		{"8-bit mono", 44100, 1, 8, 1, "WAV"},
		{"24-bit stereo", 44100, 2, 24, 1, "WAV"},
		{"32-bit stereo", 44100, 2, 32, 1, "WAV"},
		{"float32 stereo", 44100, 2, 32, 3, "WAV (float)"},
		{"float64 stereo", 44100, 2, 64, 3, "WAV (float)"},
		{"48k stereo", 48000, 2, 16, 1, "WAV"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			frames := tc.rate / 4 // 0.25 second
			wav := buildWAV(tc.rate, tc.chans, tc.bits, tc.tag, sineSamples(tc.rate, tc.chans, frames, 440, 0.8), true)
			track, err := decodeFile(writeTempFile(t, dir, "x.wav", wav))
			if err != nil {
				t.Fatal(err)
			}
			if d := track.Duration - 250*time.Millisecond; d < -3*time.Millisecond || d > 3*time.Millisecond {
				t.Errorf("duration = %v, want ~250ms", track.Duration)
			}
			if track.Kind != tc.kind || track.SrcBits != tc.bits || track.SrcChans != tc.chans {
				t.Errorf("unexpected stream info: %+v", track)
			}
			// The signal must actually carry the sine wave.
			peak := float32(0)
			for i := 0; i < track.Frames(); i++ {
				if v := float32(math.Abs(float64(pcmAt(t, track.PCM, i, 0)))); v > peak {
					peak = v
				}
			}
			if peak < 0.5 || peak > 0.95 {
				t.Errorf("peak amplitude = %v, want ~0.8", peak)
			}
		})
	}
}

func TestDecodeFileRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"garbage.wav": "not a wav file at all",
		"empty.wav":   "",
		"photo.png":   "whatever",
	}
	for name, content := range cases {
		p := writeTempFile(t, dir, name, []byte(content))
		if _, err := decodeFile(p); err == nil {
			t.Errorf("%s: expected an error, got nil", name)
		}
	}
}

func TestComputePeaks(t *testing.T) {
	frames := peakBucketFrames * 3
	pcm := make([]byte, frames*bytesPerFrame)
	var pos, neg int16 = 16384, -16384
	for i := 0; i < frames; i++ {
		off := i * bytesPerFrame
		binary.LittleEndian.PutUint16(pcm[off:], uint16(pos))
		binary.LittleEndian.PutUint16(pcm[off+2:], uint16(neg))
	}
	left, right := computePeaks(pcm)
	if len(left) != 3 || len(right) != 3 {
		t.Fatalf("len(peaks) = %d/%d, want 3/3", len(left), len(right))
	}
	for i := 0; i < 3; i++ {
		// Left is constant +16384: the zero line to +16384 (min stays 0).
		if left[i].max != 16384 || left[i].min != 0 {
			t.Errorf("left peak %d = [%d, %d], want [0, 16384]", i, left[i].min, left[i].max)
		}
		// Right is constant -16384: -16384 up to the zero line.
		if right[i].min != -16384 || right[i].max != 0 {
			t.Errorf("right peak %d = [%d, %d], want [-16384, 0]", i, right[i].min, right[i].max)
		}
		for _, p := range []peak{left[i], right[i]} {
			if p.rms < 16000 || p.rms > 16600 {
				t.Errorf("peak %d rms = %d, want ~16384", i, p.rms)
			}
		}
	}
	if l, r := computePeaks(nil); l != nil || r != nil {
		t.Errorf("computePeaks(nil) = %v, %v, want nil, nil", l, r)
	}
}

func TestColumnPeaks(t *testing.T) {
	// 6 buckets: the first 3 loud, the last 3 silent.
	peaks := []peak{
		{min: -1000, max: 1000, rms: 500},
		{min: -2000, max: 2000, rms: 900},
		{min: -3000, max: 3000, rms: 700},
		{min: 0, max: 0, rms: 0},
		{min: 0, max: 0, rms: 0},
		{min: 0, max: 0, rms: 0},
	}
	frames := peakBucketFrames * len(peaks)

	// Fewer columns than buckets: 3 columns over 6 buckets means each column
	// folds 2 buckets (column 0 = buckets 0-1, column 1 = buckets 2-3, ...).
	mins, maxs, rmss := columnPeaks(peaks, frames, 3)
	if len(mins) != 3 || len(maxs) != 3 || len(rmss) != 3 {
		t.Fatalf("unexpected column sizes: %d %d %d", len(mins), len(maxs), len(rmss))
	}
	if maxs[0] != 2000 || mins[0] != -2000 || rmss[0] != 900 {
		t.Errorf("column 0 = [%d, %d] rms %d, want [-2000, 2000] rms 900", mins[0], maxs[0], rmss[0])
	}
	if maxs[1] != 3000 || mins[1] != -3000 || rmss[1] != 700 {
		t.Errorf("column 1 = [%d, %d] rms %d, want [-3000, 3000] rms 700", mins[1], maxs[1], rmss[1])
	}
	if maxs[2] != 0 || rmss[2] != 0 {
		t.Errorf("column 2 = [%d, %d] rms %d, want silent", mins[2], maxs[2], rmss[2])
	}

	// More columns than buckets: must not panic and must stay in range.
	mins, maxs, _ = columnPeaks(peaks, frames, 200)
	nonzero := 0
	for i := range maxs {
		if maxs[i] > 0 {
			nonzero++
		}
		if mins[i] > maxs[i] {
			t.Fatalf("column %d: min %d > max %d", i, mins[i], maxs[i])
		}
	}
	if nonzero == 0 || nonzero == len(maxs) {
		t.Errorf("expected a loud half and a silent half, got %d/%d loud columns", nonzero, len(maxs))
	}

	// Empty input must be safe.
	mins, maxs, rmss = columnPeaks(nil, 0, 10)
	if len(mins) != 10 || len(maxs) != 10 || len(rmss) != 10 {
		t.Errorf("unexpected sizes for empty input")
	}
}

func TestScanFolder(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "b.wav", []byte("x"))
	writeTempFile(t, dir, "A.MP3", []byte("x"))
	writeTempFile(t, dir, "notes.txt", []byte("x"))
	sub := filepath.Join(dir, "nested")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTempFile(t, sub, "inside.wav", []byte("x"))

	files, err := scanFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("scanFolder = %v, want 2 files", files)
	}
	got := map[string]bool{filepath.Base(files[0]): true, filepath.Base(files[1]): true}
	if !got["b.wav"] || !got["A.MP3"] {
		t.Errorf("scanFolder = %v, want b.wav and A.MP3 only", files)
	}
}

// TestDecodeExternalFolder decodes every .wav/.mp3 in the folder named by the
// GPLAY_DEMO_DIR environment variable, exercising the real decoders on real
// files. It is skipped when the variable is unset.
func TestDecodeExternalFolder(t *testing.T) {
	dir := os.Getenv("GPLAY_DEMO_DIR")
	if dir == "" {
		t.Skip("GPLAY_DEMO_DIR not set")
	}
	files, err := scanFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no audio files in %s", dir)
	}
	for _, f := range files {
		track, err := decodeFile(f)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		if track.Duration <= 0 || len(track.PCM) == 0 || len(track.peaks[0]) == 0 || len(track.peaks[1]) == 0 {
			t.Errorf("%s: decoded empty track: %+v", f, track)
		}
		t.Logf("%s: %v, %s, %d Hz, %d ch, %d-bit, %d kbps, %d/%d peaks",
			track.Name, track.Duration, track.Kind, track.SrcRate, track.SrcChans,
			track.SrcBits, track.BitrateKbps, len(track.peaks[0]), len(track.peaks[1]))
	}
}

func TestFormatTime(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{0, "0:00.0"},
		{-5 * time.Second, "0:00.0"},
		{120 * time.Millisecond, "0:00.1"},
		{15*time.Second + 200*time.Millisecond, "0:15.2"},
		{3*time.Minute + 7*time.Second + 900*time.Millisecond, "3:07.9"},
		{time.Hour + 2*time.Minute + 3*time.Second, "1:02:03.0"},
	}
	for _, tc := range cases {
		if got := formatTime(tc.d); got != tc.want {
			t.Errorf("formatTime(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestParseFFmpegDuration(t *testing.T) {
	tests := []struct {
		line string
		want time.Duration
		ok   bool
	}{
		{"  Duration: 00:22:08.25, start: 0.025057, bitrate: 192 kb/s", 22*time.Minute + 8*time.Second + 250*time.Millisecond, true},
		{"  Duration: 00:00:00.05, start: 0.000000, bitrate: 128 kb/s", 50 * time.Millisecond, true},
		{"  Duration: 01:02:03.50, start: 0.000000, bitrate: 64 kb/s", time.Hour + 2*time.Minute + 3500*time.Millisecond, true},
		{"  Duration: N/A, bitrate: N/A", 0, false},
		{"Input #0, mp3, from 'x.mp3':", 0, false},
		{"  Duration: 00:22:08", 22*time.Minute + 8*time.Second, true},
		{"  Duration: 22:08.25", 0, false},
	}
	for _, tc := range tests {
		got, ok := parseFFmpegDuration(tc.line)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseFFmpegDuration(%q) = %v, %v; want %v, %v", tc.line, got, ok, tc.want, tc.ok)
		}
	}
}

// TestDecodeFileFastPathPCM16 checks that 16-bit PCM already at the playback
// rate keeps its samples: stereo is copied and mono is duplicated to both
// channels.
func TestDecodeFileFastPathPCM16(t *testing.T) {
	dir := t.TempDir()
	const rate, frames = 44100, 441

	// Stereo at the playback rate: samples are copied unchanged.
	st := sineSamples(rate, 2, frames, 330, 0.6)
	tr, err := decodeFile(writeTempFile(t, dir, "st.wav", buildWAV(rate, 2, 16, 1, st, false)))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(tr.PCM), frames*bytesPerFrame; got != want {
		t.Fatalf("stereo pcm length = %d, want %d", got, want)
	}
	for i, v := range st {
		got := int16(binary.LittleEndian.Uint16(tr.PCM[i*2:]))
		if want := int16(v * 32767); got != want {
			t.Fatalf("sample %d = %d, want %d", i, got, want)
		}
	}

	// Mono at the playback rate: each frame is written to both channels.
	mo := sineSamples(rate, 1, frames, 330, 0.6)
	tr, err = decodeFile(writeTempFile(t, dir, "mo.wav", buildWAV(rate, 1, 16, 1, mo, false)))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(tr.PCM), frames*bytesPerFrame; got != want {
		t.Fatalf("mono pcm length = %d, want %d", got, want)
	}
	for f, v := range mo {
		want := int16(v * 32767)
		l := int16(binary.LittleEndian.Uint16(tr.PCM[f*4:]))
		r := int16(binary.LittleEndian.Uint16(tr.PCM[f*4+2:]))
		if l != want || r != want {
			t.Fatalf("frame %d = %d/%d, want %d", f, l, r, want)
		}
	}
}

func TestDecodeFileCtxProgress(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "p.wav",
		buildWAV(44100, 2, 16, 1, sineSamples(44100, 2, 4410, 440, 0.5), false))

	var vals []float64
	track, err := decodeFileCtx(context.Background(), path, func(f float64) { vals = append(vals, f) })
	if err != nil {
		t.Fatal(err)
	}
	if track == nil {
		t.Fatal("nil track")
	}
	if len(vals) == 0 {
		t.Fatal("progress was never reported")
	}
	prev := -1.0
	for _, f := range vals {
		if f < 0 || f > 1 {
			t.Errorf("progress %v out of [0, 1]", f)
		}
		if f < prev {
			t.Errorf("progress went backwards: %v after %v", f, prev)
		}
		prev = f
	}
	if last := vals[len(vals)-1]; last != 1 {
		t.Errorf("last progress = %v, want 1", last)
	}
}

func TestDecodeFileCtxCancelled(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "c.wav",
		buildWAV(44100, 2, 16, 1, sineSamples(44100, 2, 4410, 440, 0.5), false))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := decodeFileCtx(ctx, path, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled decode error = %v, want context.Canceled", err)
	}
}

// TestDecodeMP3FFmpeg compares the ffmpeg decoder with the pure-Go decoder on
// the MP3 named by the GPLAY_MP3 environment variable; it is skipped when the
// variable is unset or ffmpeg is not installed.
func TestDecodeMP3FFmpeg(t *testing.T) {
	path := os.Getenv("GPLAY_MP3")
	if path == "" {
		t.Skip("GPLAY_MP3 not set")
	}
	exe, ok := lookFFmpeg()
	if !ok {
		t.Skip("ffmpeg not installed")
	}
	ctx := context.Background()
	raw, info, err := decodeMP3FFmpeg(ctx, exe, path, nil)
	if err != nil {
		t.Fatalf("decodeMP3FFmpeg: %v", err)
	}
	if info.rate != sampleRate || info.chans != 2 || info.bits != 16 || info.kind != "MP3" {
		t.Errorf("unexpected stream info: %+v", info)
	}
	if len(raw) == 0 || len(raw)%bytesPerFrame != 0 {
		t.Fatalf("ffmpeg pcm length = %d, not a whole number of frames", len(raw))
	}
	goPCM, goInfo, err := decodeMP3(ctx, path, nil)
	if err != nil {
		t.Fatalf("decodeMP3: %v", err)
	}
	if goInfo.rate <= 0 {
		t.Fatalf("go-mp3 sample rate = %d", goInfo.rate)
	}
	goDur := time.Duration(len(goPCM)/bytesPerFrame) * time.Second / time.Duration(goInfo.rate)
	ffDur := time.Duration(len(raw)/bytesPerFrame) * time.Second / sampleRate
	// The decoders trim encoder padding differently, so the durations may differ
	// by a few frames, but not by more than a tenth of a second.
	if d := ffDur - goDur; d < -100*time.Millisecond || d > 100*time.Millisecond {
		t.Errorf("ffmpeg duration %v, go-mp3 duration %v", ffDur, goDur)
	}
}
