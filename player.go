package main

import (
	"bytes"
	"io"
	"time"

	"github.com/ebitengine/oto/v3"
)

// filterResult is a finished background render of the band filter.
type filterResult struct {
	gen int
	pcm []byte
}

// audioPlayer plays one Track at a time through oto and tracks the playback
// position for the playhead. All methods must be called from the same
// goroutine (the Ebiten main loop); only the render goroutine started by
// startRender runs elsewhere, and it just reads its snapshot and replies on
// filterRes.
type audioPlayer struct {
	ctx    *oto.Context
	player *oto.Player
	src    *bytes.Reader

	// rawPCM is the track as loaded and pcm is what actually plays: rawPCM
	// with the band filter (high-pass at hpHz, low-pass at lpHz) applied.
	// The filter is rendered off the main loop: filterGen marks the settings
	// the player wants, rendering is true while a render runs, and filterRes
	// carries the finished buffer back to poll. The file on disk is never
	// touched.
	// filterEnabled is false when the band filter is bypassed entirely and
	// rawPCM plays unfiltered.
	rawPCM    []byte
	pcm       []byte
	hpHz      int // lower cutoff: high-pass, never below filterMinHz
	lpHz      int // upper cutoff: low-pass, never above filterMaxHz
	filterGen int
	rendering bool
	filterRes chan filterResult
	filterEnabled bool

	duration time.Duration
	volume   float64

	playing     bool
	pendingPlay bool // play requested while the filtered buffer was rendering
	// anchor is the playback position while paused, or the position at the
	// moment playback (re)started while playing.
	anchor    time.Duration
	startedAt time.Time
}

// newAudioPlayer opens the default audio device for 44100 Hz stereo int16 PCM.
// The band filter starts at its widest allowed setting: 500 Hz .. 20 kHz.
func newAudioPlayer() (*audioPlayer, error) {
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   sampleRate,
		ChannelCount: channelCount,
		Format:       oto.FormatSignedInt16LE,
	})
	if err != nil {
		return nil, err
	}
	<-ready // wait for the audio device to become ready
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &audioPlayer{
		ctx:           ctx,
		volume:        1,
		hpHz:          filterMinHz,
		lpHz:          filterMaxHz,
		filterRes:     make(chan filterResult, 1),
		filterEnabled: true,
	}, nil
}

// load replaces the current track. Playback stops and rewinds to 0; the
// filtered buffer is rendered in the background and installed by poll.
func (a *audioPlayer) load(t *Track) {
	a.dropPlayer()
	a.rawPCM = nil
	a.pcm = nil
	a.duration = 0
	a.anchor = 0
	a.playing = false
	a.pendingPlay = false
	a.filterGen++ // discard any render still running for the old track
	if t == nil || len(t.PCM) == 0 {
		return
	}
	a.rawPCM = t.PCM
	a.duration = t.Duration
	a.startRender()
}

// setFilterBounds sets the band filter cutoffs in Hz: audio below hpHz is cut
// by a high-pass and audio above lpHz by a low-pass. The buffer is re-rendered
// in the background; playback keeps running on the old buffer until poll
// installs the new one at the same position.
func (a *audioPlayer) setFilterBounds(hpHz, lpHz int) {
	hpHz, lpHz = clampFilterBounds(hpHz, lpHz)
	if hpHz == a.hpHz && lpHz == a.lpHz {
		return
	}
	a.hpHz, a.lpHz = hpHz, lpHz
	if len(a.rawPCM) == 0 {
		return // nothing loaded yet: the next load renders with these bounds
	}
	a.filterGen++
	a.startRender()
}

// setFilterEnabled turns the band filter on or off. When disabled, rawPCM is
// played unfiltered (applyFilters is skipped). The buffer is re-rendered in
// the background if a track is loaded.
func (a *audioPlayer) setFilterEnabled(enabled bool) {
	if a.filterEnabled == enabled {
		return
	}
	a.filterEnabled = enabled
	if len(a.rawPCM) == 0 {
		return // nothing loaded yet: the next load renders with this setting
	}
	a.filterGen++
	a.startRender()
}

// startRender launches a background render of rawPCM through the current
// filter bounds. Only one render runs at a time; a change made while one is
// in flight is picked up by poll when it finishes.
func (a *audioPlayer) startRender() {
	if a.rendering || len(a.rawPCM) == 0 {
		return
	}
	a.rendering = true
	gen, raw, hpHz, lpHz := a.filterGen, a.rawPCM, a.hpHz, a.lpHz
	go func() {
		var pcm []byte
		if a.filterEnabled {
			pcm = applyFilters(raw, hpHz, lpHz)
		} else {
			pcm = append([]byte(nil), raw...) // filter off: play raw, unfiltered
		}
		a.filterRes <- filterResult{gen: gen, pcm: pcm}
	}()
}

// poll installs a finished background render. It must be called once per
// frame from the main loop.
func (a *audioPlayer) poll() {
	for {
		select {
		case res := <-a.filterRes:
			a.rendering = false
			if res.gen != a.filterGen {
				a.startRender() // settings or track changed while it ran
				continue
			}
			a.install(res.pcm)
		default:
			return
		}
	}
}

// install swaps in a freshly rendered buffer, keeping the play position and
// the play/pause state.
func (a *audioPlayer) install(pcm []byte) {
	wasPlaying := a.playing || a.pendingPlay
	pos := a.pos()
	a.playing = false
	a.pendingPlay = false
	a.dropPlayer()
	a.pcm = pcm
	a.src = bytes.NewReader(pcm)
	a.player = a.ctx.NewPlayer(a.src)
	a.player.SetVolume(a.volume)
	a.seek(pos)
	if wasPlaying {
		a.play()
	}
}

// dropPlayer stops and releases the underlying oto player. PauseAndStopReading
// is called first so the old player goes silent immediately instead of when
// the garbage collector gets to it.
func (a *audioPlayer) dropPlayer() {
	if a.player != nil {
		a.player.PauseAndStopReading()
		a.player = nil
	}
	a.src = nil
}

// pos returns the current playback position.
func (a *audioPlayer) pos() time.Duration {
	if a.duration == 0 {
		return 0
	}
	p := a.anchor
	if a.playing {
		p += time.Since(a.startedAt)
	}
	if p > a.duration {
		p = a.duration
	}
	if p < 0 {
		p = 0
	}
	return p
}

// play starts or resumes playback.
func (a *audioPlayer) play() {
	if a.playing || a.duration == 0 {
		return
	}
	if a.anchor >= a.duration {
		a.seek(0) // pressing play at the end restarts the track
	}
	if a.player == nil {
		// The filtered buffer is still rendering; install() starts playback
		// as soon as it lands.
		a.pendingPlay = true
		return
	}
	a.startedAt = time.Now()
	a.playing = true
	a.player.Play()
}

// pause pauses playback, keeping the position.
func (a *audioPlayer) pause() {
	a.pendingPlay = false
	if !a.playing {
		return
	}
	a.anchor = a.pos()
	a.playing = false
	if a.player != nil {
		a.player.Pause()
	}
}

// toggle switches between playing and paused.
func (a *audioPlayer) toggle() {
	if a.playing || a.pendingPlay {
		a.pause()
	} else {
		a.play()
	}
}

// stop halts playback and rewinds to the start of the track.
func (a *audioPlayer) stop() {
	a.pause()
	a.seek(0)
}

// seek moves the playhead to d, keeping the play/pause state.
func (a *audioPlayer) seek(d time.Duration) {
	if a.duration == 0 {
		return
	}
	if d < 0 {
		d = 0
	}
	if d > a.duration {
		d = a.duration
	}
	a.anchor = d
	if a.player == nil {
		// No audio installed yet; install() starts from the anchor.
		return
	}

	frame := int64(d) * sampleRate / int64(time.Second)
	byteOff := frame * bytesPerFrame
	if byteOff > int64(len(a.pcm)) {
		byteOff = int64(len(a.pcm))
	}

	if _, err := a.player.Seek(byteOff, io.SeekStart); err != nil {
		// Fallback: rebuild the player from the new offset.
		wasPlaying := a.playing
		a.dropPlayer()
		a.src = bytes.NewReader(a.pcm[byteOff:])
		a.player = a.ctx.NewPlayer(a.src)
		a.player.SetVolume(a.volume)
		a.playing = false
		if wasPlaying {
			a.play()
		}
		return
	}
	if a.playing {
		a.startedAt = time.Now() // restart the position clock
	}
}

// setVolume sets the volume in [0, 1].
func (a *audioPlayer) setVolume(v float64) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	a.volume = v
	if a.player != nil {
		a.player.SetVolume(v)
	}
}

// tick checks for the end of the track. It reports true exactly once, at the
// moment playback reaches the end.
func (a *audioPlayer) tick() bool {
	if !a.playing {
		return false
	}
	if a.pos() < a.duration {
		return false
	}
	a.playing = false
	a.anchor = a.duration
	if a.player != nil {
		a.player.PauseAndStopReading()
	}
	return true
}
