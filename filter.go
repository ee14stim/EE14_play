package main

import (
	"encoding/binary"
	"math"
)

// Band-filter limits shared by the player and the filter menu: the lower
// cutoff (high-pass) never drops below filterMinHz and the upper cutoff
// (low-pass) never goes above filterMaxHz.
const (
	filterMinHz = 500
	filterMaxHz = 20000
)

// clampFilterBounds keeps the lower cutoff (hpHz) at or above filterMinHz, the
// upper cutoff (lpHz) at or below filterMaxHz, and the band non-empty by
// clamping the lower cutoff to the upper one when they cross.
func clampFilterBounds(hpHz, lpHz int) (int, int) {
	hpHz = clampInt(hpHz, filterMinHz, filterMaxHz)
	lpHz = clampInt(lpHz, filterMinHz, filterMaxHz)
	if hpHz > lpHz {
		hpHz = lpHz
	}
	return hpHz, lpHz
}

// clampInt returns v limited to [lo, hi].
func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// filterHzAt maps a cursor position x on a slider spanning [x0, x1] to a
// frequency in [lo, hi] on a logarithmic scale, so every octave takes the same
// number of pixels. Values are rounded to 10 Hz so the readout stays tidy.
func filterHzAt(x, x0, x1, lo, hi int) int {
	if x1 <= x0 || hi <= lo {
		return lo
	}
	t := float64(x-x0) / float64(x1-x0)
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	hz := float64(lo) * math.Pow(float64(hi)/float64(lo), t)
	return clampInt(int(math.Round(hz/10)*10), lo, hi)
}

// filterXAt maps a frequency on the same logarithmic scale back to a slider
// x position; it is the inverse of filterHzAt.
func filterXAt(hz, x0, x1, lo, hi int) int {
	if x1 <= x0 || hi <= lo {
		return x0
	}
	hz = clampInt(hz, lo, hi)
	t := math.Log(float64(hz)/float64(lo)) / math.Log(float64(hi)/float64(lo))
	return x0 + int(math.Round(t*float64(x1-x0)))
}

// bandKind selects which side of the cutoff a biquad passes.
type bandKind int

const (
	lowPass bandKind = iota
	highPass
)

// biquad is one second-order IIR section (12 dB/octave), run in transposed
// direct form II.
type biquad struct {
	b0, b1, b2 float64
	a1, a2     float64
	z1, z2     float64
}

// newBiquad builds a Butterworth (Q = 1/sqrt(2)) low-pass or high-pass section
// with its cutoff at hz, for samples running at rate. A non-positive hz gives
// the identity filter.
func newBiquad(kind bandKind, hz, rate float64) biquad {
	if hz <= 0 {
		return biquad{b0: 1}
	}
	if hz > rate*0.49 {
		hz = rate * 0.49 // keep the cutoff below Nyquist
	}
	w0 := 2 * math.Pi * hz / rate
	cosW := math.Cos(w0)
	// alpha = sin(w0) / (2*Q) with Q = 1/sqrt(2)
	alpha := math.Sin(w0) * math.Sqrt2 / 2
	a0 := 1 + alpha
	var b0, b1, b2 float64
	switch kind {
	case lowPass:
		b0 = (1 - cosW) / 2
		b1 = 1 - cosW
		b2 = b0
	case highPass:
		b0 = (1 + cosW) / 2
		b1 = -(1 + cosW)
		b2 = b0
	}
	return biquad{
		b0: b0 / a0,
		b1: b1 / a0,
		b2: b2 / a0,
		a1: -2 * cosW / a0,
		a2: (1 - alpha) / a0,
	}
}

// step feeds one sample through the section and returns the filtered sample.
func (b *biquad) step(x float64) float64 {
	y := b.b0*x + b.z1
	b.z1 = b.b1*x - b.a1*y + b.z2
	b.z2 = b.b2*x - b.a2*y
	return y
}

// applyFilters returns a copy of pcm with a high-pass at hpHz and a low-pass
// at lpHz applied: audio below hpHz and above lpHz is cut (12 dB/octave each).
// pcm is the playback format, interleaved stereo signed 16-bit LE at
// sampleRate; a cutoff of 0 skips that filter. pcm itself is never modified.
//
// The output is clamped back to 16-bit, so a full-scale source may clip
// slightly where a filter overshoots.
func applyFilters(pcm []byte, hpHz, lpHz int) []byte {
	frames := len(pcm) / bytesPerFrame
	out := make([]byte, len(pcm))
	copy(out, pcm) // also keeps any trailing partial frame
	if hpHz <= 0 && lpHz <= 0 {
		return out // nothing to filter: hand back a plain copy
	}

	// Filter one channel at a time, striding through the interleaved buffer so
	// each channel keeps its state in scalar locals.
	for ch := 0; ch < channelCount; ch++ {
		hp := newBiquad(highPass, float64(hpHz), sampleRate)
		lp := newBiquad(lowPass, float64(lpHz), sampleRate)
		for i := 0; i < frames; i++ {
			off := i*bytesPerFrame + ch*2
			x := float64(int16(binary.LittleEndian.Uint16(pcm[off:]))) / 32768
			if hpHz > 0 {
				x = hp.step(x)
			}
			if lpHz > 0 {
				x = lp.step(x)
			}
			binary.LittleEndian.PutUint16(out[off:], uint16(toInt16(float32(x))))
		}
	}
	return out
}
