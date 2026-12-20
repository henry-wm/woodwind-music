package pcm

import (
	"context"
	"errors"
	"io"
	"math"

	"github.com/nsgo-dev/nsgo/audio/sequence"
)

const (
	minStretchSpeed = 0.5
	maxStretchSpeed = 2.0
)

// TimeStretch changes the playback speed of a stereo PCM source without
// changing its pitch using Waveform Similarity Overlap-Add (WSOLA).
// Speed must be in [0.5, 2.0]. Speed == 1 returns source unchanged.
// Returned Frames and Open start offsets are measured in stretched output frames.
func TimeStretch(source sequence.Source, sampleRate int, speed float64) (sequence.Source, error) {
	if source.Open == nil || source.Frames < 0 || sampleRate < 4000 || sampleRate > 768000 {
		return sequence.Source{}, errors.New("audio sequence: invalid PCM source or sample rate")
	}
	if math.IsNaN(speed) || math.IsInf(speed, 0) || speed < minStretchSpeed || speed > maxStretchSpeed {
		return sequence.Source{}, errors.New("audio sequence: invalid playback speed")
	}
	if speed == 1 {
		return source, nil
	}

	var outFrames int64
	if source.Frames > 0 {
		scaled := math.Round(float64(source.Frames) / speed)
		if math.IsInf(scaled, 0) || scaled > float64(math.MaxInt64) {
			return sequence.Source{}, errors.New("audio sequence: stretched track is too long")
		}
		outFrames = max(1, int64(scaled))
	}

	hs := max(32, int(math.Round(0.020*float64(sampleRate))))
	win := 2 * hs
	delta := max(16, hs/2)
	stride := max(1, sampleRate/12000)
	hann := make([]float32, win)
	for i := range win {
		hann[i] = float32(0.5 * (1 - math.Cos(2*math.Pi*float64(i)/float64(win))))
	}

	result := source
	result.Frames = outFrames
	result.Open = func(ctx context.Context, start int64) (sequence.Reader, error) {
		if start < 0 || (outFrames > 0 && start >= outFrames) {
			return nil, errors.New("audio sequence: stretch start is outside the track")
		}
		srcStart := int64(math.Round(float64(start) * speed))
		if source.Frames > 0 && srcStart >= source.Frames {
			srcStart = source.Frames - 1
		}
		input, err := source.Open(ctx, srcStart)
		if err != nil {
			return nil, err
		}
		if input == nil {
			return nil, errors.New("audio sequence: stretch source returned no reader")
		}
		var srcExpected int64
		if source.Frames > 0 {
			srcExpected = source.Frames - srcStart
		}
		return &wsolaReader{
			input:       input,
			speed:       speed,
			hs:          hs,
			win:         win,
			delta:       delta,
			stride:      stride,
			hann:        hann,
			tail:        make([]float32, hs*2),
			refMono:     make([]float32, hs),
			out:         make([]float32, 0, win*2),
			buf:         make([]float32, 0, (win+2*delta+1024)*2),
			srcExpected: srcExpected,
			left:        outFrames - start,
			bounded:     outFrames > 0,
		}, nil
	}
	return result, nil
}

type wsolaReader struct {
	input  sequence.Reader
	speed  float64
	hs     int
	win    int
	delta  int
	stride int
	hann   []float32

	raw         [2 * 1024]float32
	buf         []float32
	bufStart    int64
	totalRead   int64
	srcExpected int64
	eof         bool
	readErr     error

	inited  bool
	done    bool
	nominal float64
	tailEnd int64
	tail    []float32
	refMono []float32

	out    []float32
	outAt  int
	outEnd int

	left    int64
	bounded bool
}

func (r *wsolaReader) fillUntil(wantEnd int64) {
	for !r.eof && r.bufStart+int64(len(r.buf)/2) < wantEnd {
		n, err := r.input.ReadFrames(r.raw[:])
		if n < 0 || n > len(r.raw)/2 {
			r.eof = true
			r.readErr = errors.New("audio sequence: invalid PCM frame count")
			return
		}
		if n > 0 {
			r.buf = append(r.buf, r.raw[:n*2]...)
			r.totalRead += int64(n)
		}
		if err != nil {
			r.eof = true
			r.readErr = err
			return
		}
		if n == 0 {
			r.eof = true
			r.readErr = io.ErrNoProgress
			return
		}
	}
}

func (r *wsolaReader) discardBefore(keepFrom int64) {
	if keepFrom <= r.bufStart {
		return
	}
	drop := min(keepFrom-r.bufStart, int64(len(r.buf)/2))
	if drop <= 0 {
		return
	}
	dropSamples := int(drop) * 2
	remain := len(r.buf) - dropSamples
	copy(r.buf[:remain], r.buf[dropSamples:])
	r.buf = r.buf[:remain]
	r.bufStart += drop
}

func (r *wsolaReader) scoreAt(cand, center int64, step int, refEnergy float64) float64 {
	off := int(cand-r.bufStart) * 2
	var dot, candEnergy float64
	for i := 0; i < r.hs; i += step {
		c := 0.5 * (float64(r.buf[off+2*i]) + float64(r.buf[off+2*i+1]))
		ref := float64(r.refMono[i])
		dot += ref * c
		candEnergy += c * c
	}
	if candEnergy < 1e-12 {
		return -math.MaxFloat64
	}
	cosine := dot / math.Sqrt(refEnergy*candEnergy)
	// Gently prefer candidates closer to the nominal position when periodic peaks tie.
	dist := math.Abs(float64(cand-center)) / float64(max(1, r.delta))
	return cosine - 0.001*dist
}

func (r *wsolaReader) bestOffset(lo, hi, center int64) int64 {
	if lo >= hi {
		return lo
	}
	var refEnergyCoarse float64
	for i := 0; i < r.hs; i += r.stride {
		v := float64(r.refMono[i])
		refEnergyCoarse += v * v
	}
	if refEnergyCoarse < 1e-12 {
		return min(hi, max(lo, center))
	}

	best := min(hi, max(lo, center))
	bestScore := -math.MaxFloat64

	step := int64(r.stride)
	for cand := lo; cand <= hi; cand += step {
		if s := r.scoreAt(cand, center, r.stride, refEnergyCoarse); s > bestScore {
			bestScore, best = s, cand
		}
	}
	if (hi-lo)%step != 0 {
		if s := r.scoreAt(hi, center, r.stride, refEnergyCoarse); s > bestScore {
			bestScore, best = s, hi
		}
	}

	if r.stride > 1 {
		var refEnergyFine float64
		for i := range r.hs {
			v := float64(r.refMono[i])
			refEnergyFine += v * v
		}
		if refEnergyFine < 1e-12 {
			return best
		}
		fineLo := max(lo, best-step)
		fineHi := min(hi, best+step)
		bestScore = -math.MaxFloat64
		for cand := fineLo; cand <= fineHi; cand++ {
			if s := r.scoreAt(cand, center, 1, refEnergyFine); s > bestScore {
				bestScore, best = s, cand
			}
		}
	}
	return best
}

func (r *wsolaReader) produceNext() {
	r.out = r.out[:0]
	if !r.inited {
		r.inited = true
		r.fillUntil(int64(r.win))
		avail := int64(len(r.buf) / 2)
		if avail == 0 {
			r.done = true
			return
		}
		if avail < int64(r.win) {
			r.out = append(r.out, r.buf...)
			r.done = true
			return
		}
		r.out = append(r.out, r.buf[:r.hs*2]...)
		copy(r.tail, r.buf[r.hs*2:r.win*2])
		for i := range r.hs {
			r.refMono[i] = 0.5 * (r.tail[2*i] + r.tail[2*i+1])
		}
		r.tailEnd = int64(r.win)
		r.nominal = float64(r.hs) * r.speed
		r.discardBefore(max(0, int64(math.Floor(r.nominal))-int64(r.delta)))
		return
	}

	center := int64(math.Round(r.nominal))
	lo := max(r.bufStart, center-int64(r.delta))
	hi := center + int64(r.delta)
	r.fillUntil(hi + int64(r.win))
	bufEnd := r.bufStart + int64(len(r.buf)/2)

	if center+int64(r.win) <= bufEnd {
		hi = min(hi, bufEnd-int64(r.win))
		cand := r.bestOffset(lo, hi, center)
		off := int(cand-r.bufStart) * 2
		r.out = r.out[:r.hs*2]
		for i := range r.hs {
			wTail := r.hann[r.hs+i]
			wCand := r.hann[i]
			r.out[2*i] = r.tail[2*i]*wTail + r.buf[off+2*i]*wCand
			r.out[2*i+1] = r.tail[2*i+1]*wTail + r.buf[off+2*i+1]*wCand
		}
		tailOff := off + r.hs*2
		copy(r.tail, r.buf[tailOff:tailOff+r.hs*2])
		for i := range r.hs {
			r.refMono[i] = 0.5 * (r.tail[2*i] + r.tail[2*i+1])
		}
		r.tailEnd = cand + int64(r.win)
		r.nominal += float64(r.hs) * r.speed
		r.discardBefore(max(0, int64(math.Floor(r.nominal))-int64(r.delta)))
		return
	}

	// Drain the remaining natural ending smoothly once input hits EOF.
	r.out = append(r.out, r.tail...)
	if r.tailEnd >= r.bufStart && r.tailEnd < bufEnd {
		r.out = append(r.out, r.buf[int(r.tailEnd-r.bufStart)*2:]...)
	}
	r.done = true
}

func (r *wsolaReader) ReadFrames(out []float32) (int, error) {
	wantFrames := len(out) / 2
	written := 0
	for written < wantFrames {
		if r.bounded && r.left == 0 {
			return written, io.EOF
		}
		if r.outAt >= r.outEnd {
			if !r.done {
				r.outAt = 0
				r.produceNext()
				r.outEnd = len(r.out)
			}
			if r.outAt >= r.outEnd {
				if r.readErr != nil && !errors.Is(r.readErr, io.EOF) {
					return written, r.readErr
				}
				if r.bounded {
					maxSlack := int64(math.Ceil(float64(r.win)/r.speed)) + int64(r.hs)
					if r.totalRead >= r.srcExpected && r.left <= maxSlack {
						pad := min(int64(wantFrames-written), r.left)
						clear(out[written*2 : (written+int(pad))*2])
						written += int(pad)
						r.left -= pad
						if r.left == 0 {
							return written, io.EOF
						}
						return written, nil
					}
					return written, io.ErrUnexpectedEOF
				}
				return written, io.EOF
			}
		}
		avail := (r.outEnd - r.outAt) / 2
		n := min(wantFrames-written, avail)
		if r.bounded && int64(n) > r.left {
			n = int(r.left)
		}
		copy(out[written*2:(written+n)*2], r.out[r.outAt:r.outAt+n*2])
		r.outAt += n * 2
		written += n
		if r.bounded {
			r.left -= int64(n)
		}
	}
	return written, nil
}

func (r *wsolaReader) Close() error { return r.input.Close() }
