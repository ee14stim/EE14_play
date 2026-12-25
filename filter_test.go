package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// repeatStereo encodes mono samples (in [-1, 1]) as playback-format stereo
// PCM: signed 16-bit LE at sampleRate, the same value in both channels.
func repeatStereo(mono []float32) []byte {
	pcm := make([]byte, len(mono)*bytesPerFrame)
	for i, v := range mono {
		s := uint16(toInt16(v))
		binary.LittleEndian.PutUint16(pcm[i*bytesPerFrame:], s)
		binary.LittleEndian.PutUint16(pcm[i*bytesPerFrame+2:], s)
	}
	return pcm
}

// pcmRMS returns the RMS level (in [0, 1]) of channel ch over frames [from, to).
func pcmRMS(pcm []byte, ch, from, to int) float64 {
	var sum float64
	n := 0
	for i := from; i < to; i++ {
		v := float64(int16(binary.LittleEndian.Uint16(pcm[i*bytesPerFrame+ch*2:]))) / 32768
		sum += v * v
		n++
	}
	if n == 0 {
		return 0
	}
	return math.Sqrt(sum / float64(n))
}

// sineMono returns frames of a mono sine wave in [-1, 1].
func sineMono(rate, frames int, freq, amp float64) []float32 {
	s := make([]float32, frames)
	for i := 0; i < frames; i++ {
		s[i] = float32(amp * math.Sin(2*math.Pi*freq*float64(i)/float64(rate)))
	}
	return s
}

func TestApplyFiltersStopsBelowLowerCutoff(t *testing.T) {
	const frames, skip = 44100, 4410 // 1 s, ignore the first 100 ms of settling
	src := repeatStereo(sineMono(sampleRate, frames, 60, 0.5))
	got := applyFilters(src, filterMinHz, filterMaxHz)
	if len(got) != len(src) {
		t.Fatalf("filtered length = %d, want %d", len(got), len(src))
	}
	in, out := pcmRMS(src, 0, skip, frames), pcmRMS(got, 0, skip, frames)
	if in == 0 {
		t.Fatal("silent input")
	}
	// 60 Hz is well below the 500 Hz lower cutoff: a 12 dB/oct high-pass
	// leaves only a small fraction of it.
	if ratio := out / in; ratio > 0.15 {
		t.Errorf("60 Hz through 500 Hz high-pass: rms ratio = %.3f, want < 0.15", ratio)
	}
}

func TestApplyFiltersKeepsBand(t *testing.T) {
	const frames, skip = 44100, 4410
	src := repeatStereo(sineMono(sampleRate, frames, 1000, 0.5))
	got := applyFilters(src, filterMinHz, filterMaxHz)
	in := pcmRMS(src, 0, skip, frames)
	// 1 kHz sits one octave above the 500 Hz high-pass: -0.5 dB, so almost all
	// of it survives, in both channels.
	for ch := 0; ch < channelCount; ch++ {
		out := pcmRMS(got, ch, skip, frames)
		if ratio := out / in; ratio < 0.9 || ratio > 1.05 {
			t.Errorf("ch %d: 1 kHz through 500 Hz..20 kHz band: rms ratio = %.3f, want 0.9..1.05", ch, ratio)
		}
	}
}

func TestApplyFiltersStopsAboveUpperCutoff(t *testing.T) {
	const frames, skip = 44100, 4410
	src := repeatStereo(sineMono(sampleRate, frames, 12000, 0.5))
	got := applyFilters(src, filterMinHz, 4000)
	in, out := pcmRMS(src, 0, skip, frames), pcmRMS(got, 0, skip, frames)
	// 12 kHz is ~1.6 octaves above the 4 kHz low-pass: nearly all cut.
	if ratio := out / in; ratio > 0.2 {
		t.Errorf("12 kHz through 4 kHz low-pass: rms ratio = %.3f, want < 0.2", ratio)
	}
}

func TestApplyFiltersLeavesSourceAlone(t *testing.T) {
	src := repeatStereo(sineMono(sampleRate, 4410, 440, 0.8))
	orig := append([]byte(nil), src...)
	got := applyFilters(src, filterMinHz, filterMaxHz)
	if !bytes.Equal(src, orig) {
		t.Error("applyFilters modified its input")
	}
	if bytes.Equal(got, src) {
		t.Error("filtered PCM identical to source, want it filtered")
	}
	// Identical channels must stay identical: the filter treats each channel
	// independently and deterministically.
	for i := 0; i < 4410; i++ {
		l := binary.LittleEndian.Uint16(got[i*bytesPerFrame:])
		r := binary.LittleEndian.Uint16(got[i*bytesPerFrame+2:])
		if l != r {
			t.Fatalf("frame %d: channels differ (%d != %d)", i, l, r)
		}
	}
}

func TestApplyFiltersBypassAndEmpty(t *testing.T) {
	src := repeatStereo(sineMono(sampleRate, 1000, 440, 0.8))
	got := applyFilters(src, 0, 0)
	if len(got) != len(src) || !bytes.Equal(got, src) {
		t.Error("applyFilters(src, 0, 0) should be a plain copy of src")
	}
	if got := applyFilters(nil, filterMinHz, filterMaxHz); len(got) != 0 {
		t.Errorf("applyFilters(nil) = %d bytes, want 0", len(got))
	}
}

func TestClampFilterBounds(t *testing.T) {
	tests := []struct {
		hp, lp int
		wantHP int
		wantLP int
	}{
		{filterMinHz, filterMaxHz, filterMinHz, filterMaxHz},
		{100, 30000, filterMinHz, filterMaxHz}, // out of range on both sides
		{0, 0, filterMinHz, filterMinHz},       // zero clamps to the floor
		{9000, 3000, 3000, 3000},               // crossed: lower clamps to upper
		{1000, 9000, 1000, 9000},               // valid band unchanged
	}
	for _, tc := range tests {
		hp, lp := clampFilterBounds(tc.hp, tc.lp)
		if hp != tc.wantHP || lp != tc.wantLP {
			t.Errorf("clampFilterBounds(%d, %d) = (%d, %d), want (%d, %d)",
				tc.hp, tc.lp, hp, lp, tc.wantHP, tc.wantLP)
		}
	}
}

func TestFilterSliderMapping(t *testing.T) {
	const x0, x1 = 56, 196
	if got := filterHzAt(x0, x0, x1, filterMinHz, filterMaxHz); got != filterMinHz {
		t.Errorf("left end = %d Hz, want %d", got, filterMinHz)
	}
	if got := filterHzAt(x1, x0, x1, filterMinHz, filterMaxHz); got != filterMaxHz {
		t.Errorf("right end = %d Hz, want %d", got, filterMaxHz)
	}
	// Positions outside the track clamp to the ends.
	if got := filterHzAt(x0-100, x0, x1, filterMinHz, filterMaxHz); got != filterMinHz {
		t.Errorf("x left of track = %d Hz, want %d", got, filterMinHz)
	}
	if got := filterHzAt(x1+100, x0, x1, filterMinHz, filterMaxHz); got != filterMaxHz {
		t.Errorf("x right of track = %d Hz, want %d", got, filterMaxHz)
	}
	// The scale is logarithmic: the middle is the geometric mean, ~3160 Hz.
	mid := filterHzAt((x0+x1)/2, x0, x1, filterMinHz, filterMaxHz)
	if mid < 3000 || mid > 3300 {
		t.Errorf("mid slider = %d Hz, want ~3160", mid)
	}
	// filterXAt inverts filterHzAt within a pixel.
	for x := x0; x <= x1; x++ {
		hz := filterHzAt(x, x0, x1, filterMinHz, filterMaxHz)
		back := filterXAt(hz, x0, x1, filterMinHz, filterMaxHz)
		if diff := back - x; diff < -1 || diff > 1 {
			t.Fatalf("x=%d -> %d Hz -> x=%d, want within 1 px", x, hz, back)
		}
	}
	// Out-of-range frequencies clamp inside the track.
	if got := filterXAt(1, x0, x1, filterMinHz, filterMaxHz); got != x0 {
		t.Errorf("filterXAt(1) = %d, want %d", got, x0)
	}
	if got := filterXAt(99999, x0, x1, filterMinHz, filterMaxHz); got != x1 {
		t.Errorf("filterXAt(99999) = %d, want %d", got, x1)
	}
}

func TestFilterMenuLayout(t *testing.T) {
	g := &Game{}
	for _, w := range []int{520, 920, 1600} {
		m := g.filterMenuRect(w)
		if m.Min.X < sidePad || m.Max.X > w-sidePad {
			t.Errorf("w=%d: menu %v leaves the window", w, m)
		}
		if m.Min.Y < topBarH {
			t.Errorf("w=%d: menu %v overlaps the top bar", w, m)
		}
		for row := 0; row < filterRowCount; row++ {
			r := g.filterRowRect(w, row)
			tr := g.filterTrackRect(w, row)
			hit := g.filterHitRect(w, row)
			if !r.In(m) {
				t.Errorf("w=%d row %d: %v is outside the menu %v", w, row, r, m)
			}
			if tr.Dx() < 40 {
				t.Errorf("w=%d row %d: slider track only %d px wide", w, row, tr.Dx())
			}
			if !tr.In(r) || !hit.In(m) {
				t.Errorf("w=%d row %d: track %v / hit %v misaligned (row %v, menu %v)", w, row, tr, hit, r, m)
			}
		}
	}
	// The toolbar buttons must not overlap each other.
	btns := g.buttons(winW)
	for i := 1; i < len(btns); i++ {
		if btns[i-1].rect.Max.X > btns[i].rect.Min.X {
			t.Errorf("buttons %d and %d overlap: %v %v", i-1, i, btns[i-1].rect, btns[i].rect)
		}
	}
}

// TestSetFilterFromXClamps drives the slider-to-player path without an audio
// device: with nothing loaded setFilterBounds only updates the cutoffs.
func TestSetFilterFromXClamps(t *testing.T) {
	newGame := func(hp, lp int) *Game {
		return &Game{audio: &audioPlayer{hpHz: hp, lpHz: lp}}
	}
	const w = winW * 2 // any width; the track rect is derived from it
	g := newGame(filterMinHz, filterMaxHz)
	tr := g.filterTrackRect(w, 0)
	// Lower slider all the way right: it may reach the upper cutoff, and the
	// upper cutoff never moves.
	g.setFilterFromX(0, tr.Max.X+50, w)
	if g.audio.hpHz != filterMaxHz || g.audio.lpHz != filterMaxHz {
		t.Errorf("lower dragged to max: hp=%d lp=%d, want %d/%d", g.audio.hpHz, g.audio.lpHz, filterMaxHz, filterMaxHz)
	}
	// Lower slider all the way left: never below the 500 Hz floor.
	g.setFilterFromX(0, tr.Min.X-50, w)
	if g.audio.hpHz != filterMinHz {
		t.Errorf("lower dragged to min: hp=%d, want %d", g.audio.hpHz, filterMinHz)
	}
	// Upper slider dragged below the lower cutoff: stops at the lower one.
	g2 := newGame(4000, filterMaxHz)
	g2.setFilterFromX(1, g2.filterTrackRect(w, 1).Min.X-50, w)
	if g2.audio.lpHz != 4000 || g2.audio.hpHz != 4000 {
		t.Errorf("upper dragged to min: hp=%d lp=%d, want 4000/4000", g2.audio.hpHz, g2.audio.lpHz)
	}
	// Upper slider all the way right: stops at 20 kHz.
	g3 := newGame(filterMinHz, 1000)
	g3.setFilterFromX(1, g3.filterTrackRect(w, 1).Max.X+50, w)
	if g3.audio.lpHz != filterMaxHz || g3.audio.hpHz != filterMinHz {
		t.Errorf("upper dragged to max: hp=%d lp=%d, want %d/%d", g3.audio.hpHz, g3.audio.lpHz, filterMinHz, filterMaxHz)
	}
	// No track loaded: setFilterBounds must not spawn a render or panic.
	if g3.audio.rendering {
		t.Error("render started with no track loaded")
	}
}

// BenchmarkApplyFilters measures a 3-minute stereo track render: the worst
// case the background renderer has to handle when a cutoff is moved.
func BenchmarkApplyFilters(b *testing.B) {
	frames := sampleRate * 180
	src := repeatStereo(sineMono(sampleRate, frames, 440, 0.5))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		applyFilters(src, 1000, 8000)
	}
}
