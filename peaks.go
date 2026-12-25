package main

import (
	"encoding/binary"
	"math"
)

// peakBucketFrames is the number of stereo frames summarized by one peak.
// 256 frames is ~5.8 ms at 44100 Hz: enough resolution for any window width.
const peakBucketFrames = 256

// peak summarizes a block of audio: min/max sample (envelope) and RMS (body).
type peak struct {
	min, max int16
	rms      int16
}

// computePeaks reduces stereo PCM to per-channel peaks: left and right each
// get one peak per peakBucketFrames frames, so a stereo file can be drawn as
// two separate waveforms.
func computePeaks(pcm []byte) (left, right []peak) {
	return channelPeaks(pcm, 0), channelPeaks(pcm, 1)
}

// channelPeaks reduces one channel (0 = left, 1 = right) of stereo PCM to one
// peak per peakBucketFrames frames.
func channelPeaks(pcm []byte, ch int) []peak {
	frames := len(pcm) / bytesPerFrame
	if frames == 0 {
		return nil
	}
	n := (frames + peakBucketFrames - 1) / peakBucketFrames
	peaks := make([]peak, n)

	base := ch * 2
	for b := 0; b < n; b++ {
		start := b * peakBucketFrames
		end := start + peakBucketFrames
		if end > frames {
			end = frames
		}

		// A bucket always contains the zero line so silence renders flat.
		mn, mx := int16(0), int16(0)
		var sumSq float64
		for i := start; i < end; i++ {
			v := int16(binary.LittleEndian.Uint16(pcm[i*bytesPerFrame+base:]))
			if v < mn {
				mn = v
			}
			if v > mx {
				mx = v
			}
			sumSq += float64(v) * float64(v)
		}

		rms := int16(0)
		if count := end - start; count > 0 {
			rms = int16(math.Sqrt(sumSq / float64(count)))
		}
		peaks[b] = peak{min: mn, max: mx, rms: rms}
	}
	return peaks
}

// columnPeaks folds peaks into width columns. For every column it returns the
// widest envelope (min/max) and the strongest RMS over the covered buckets.
func columnPeaks(peaks []peak, frames, width int) (mins, maxs, rmss []int16) {
	mins = make([]int16, width)
	maxs = make([]int16, width)
	rmss = make([]int16, width)
	if len(peaks) == 0 || frames == 0 || width <= 0 {
		return mins, maxs, rmss
	}

	for x := 0; x < width; x++ {
		f0 := int64(x) * int64(frames) / int64(width)
		f1 := int64(x+1) * int64(frames) / int64(width)
		if f1 <= f0 {
			f1 = f0 + 1
		}
		b0 := int(f0) / peakBucketFrames
		b1 := (int(f1)-1)/peakBucketFrames + 1
		if b0 >= len(peaks) {
			break
		}
		if b1 > len(peaks) {
			b1 = len(peaks)
		}

		var mn, mx, rms int16
		for b := b0; b < b1; b++ {
			p := peaks[b]
			if p.min < mn {
				mn = p.min
			}
			if p.max > mx {
				mx = p.max
			}
			if p.rms > rms {
				rms = p.rms
			}
		}
		mins[x], maxs[x], rmss[x] = mn, mx, rms
	}
	return mins, maxs, rmss
}
