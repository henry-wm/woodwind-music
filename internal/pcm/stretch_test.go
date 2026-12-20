package pcm

import (
	"context"
	"errors"
	"io"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/audio/sequence"
)

type sineSource struct {
	rate        int
	frames      int64
	actual      int64
	leftHz      float64
	rightHz     float64
	tailErr     error
	bounded     bool
	openOffsets []int64
}

func (s *sineSource) source() sequence.Source {
	frames := int64(0)
	if s.bounded {
		frames = s.frames
	}
	return sequence.Source{
		Frames: frames,
		Open: func(_ context.Context, start int64) (sequence.Reader, error) {
			s.openOffsets = append(s.openOffsets, start)
			return &sineReader{
				rate:    s.rate,
				pos:     start,
				end:     s.actual,
				leftHz:  s.leftHz,
				rightHz: s.rightHz,
				tailErr: s.tailErr,
			}, nil
		},
	}
}

type sineReader struct {
	rate    int
	pos     int64
	end     int64
	leftHz  float64
	rightHz float64
	tailErr error
}

func (r *sineReader) ReadFrames(out []float32) (int, error) {
	if r.pos >= r.end {
		if r.tailErr != nil {
			return 0, r.tailErr
		}
		return 0, io.EOF
	}
	n := min(int64(len(out)/2), r.end-r.pos)
	for i := range n {
		t := float64(r.pos+i) / float64(r.rate)
		out[2*i] = float32(0.5 * math.Sin(2*math.Pi*r.leftHz*t))
		out[2*i+1] = float32(0.5 * math.Sin(2*math.Pi*r.rightHz*t))
	}
	r.pos += n
	if r.pos >= r.end {
		if r.tailErr != nil {
			return int(n), r.tailErr
		}
		return int(n), io.EOF
	}
	return int(n), nil
}

func (r *sineReader) Close() error { return nil }

func readAllFrames(t *testing.T, src sequence.Source, start int64) ([]float32, error) {
	t.Helper()
	r, err := src.Open(context.Background(), start)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	buf := make([]float32, 1024*2)
	var all []float32
	for {
		n, err := r.ReadFrames(buf)
		if n > 0 {
			all = append(all, buf[:n*2]...)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return all, nil
			}
			return all, err
		}
	}
}

// dominantFreq estimates the strongest frequency in [100, 1500] Hz on one channel.
func dominantFreq(interleaved []float32, channel, rate int) float64 {
	// Analyze the middle segment to avoid boundary effects.
	totalFrames := len(interleaved) / 2
	start := totalFrames / 4
	length := min(totalFrames/2, rate/2)
	if length < 256 {
		start = 0
		length = totalFrames
	}
	var bestFreq, bestMag float64
	for hz := 100.0; hz <= 1500.0; hz += 5.0 {
		var re, im float64
		step := 2 * math.Pi * hz / float64(rate)
		for i := range length {
			v := float64(interleaved[(start+i)*2+channel])
			sin, cos := math.Sincos(step * float64(i))
			re += v * cos
			im -= v * sin
		}
		mag := re*re + im*im
		if mag > bestMag {
			bestMag, bestFreq = mag, hz
		}
	}
	return bestFreq
}

func TestTimeStretchPreservesPitchAndDuration(t *testing.T) {
	const rate = 48000
	const origFrames = 2 * rate // 2 seconds

	for _, speed := range []float64{0.5, 0.75, 1, 1.25, 1.5, 1.75, 2} {
		t.Run("speed", func(t *testing.T) {
			gen := &sineSource{
				rate:    rate,
				frames:  origFrames,
				actual:  origFrames,
				leftHz:  440,
				rightHz: 660,
				bounded: true,
			}
			stretched, err := TimeStretch(gen.source(), rate, speed)
			if err != nil {
				t.Fatalf("speed %v: TimeStretch: %v", speed, err)
			}
			wantFrames := int64(math.Round(float64(origFrames) / speed))
			if stretched.Frames != wantFrames {
				t.Fatalf("speed %v: Frames=%d, want %d", speed, stretched.Frames, wantFrames)
			}
			samples, err := readAllFrames(t, stretched, 0)
			if err != nil {
				t.Fatalf("speed %v: readAllFrames: %v", speed, err)
			}
			gotFrames := int64(len(samples) / 2)
			if gotFrames != wantFrames {
				t.Fatalf("speed %v: read %d frames, want %d", speed, gotFrames, wantFrames)
			}
			for i, v := range samples {
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || v < -1.01 || v > 1.01 {
					t.Fatalf("speed %v: invalid sample[%d]=%v", speed, i, v)
				}
			}
			leftPeak := dominantFreq(samples, 0, rate)
			rightPeak := dominantFreq(samples, 1, rate)
			if math.Abs(leftPeak-440) > 15 {
				t.Errorf("speed %v: left pitch=%v Hz, want ~440 Hz", speed, leftPeak)
			}
			if math.Abs(rightPeak-660) > 15 {
				t.Errorf("speed %v: right pitch=%v Hz, want ~660 Hz", speed, rightPeak)
			}
		})
	}
}

func TestTimeStretchSeekAndErrors(t *testing.T) {
	const rate = 48000

	t.Run("seek maps output offset to source offset", func(t *testing.T) {
		gen := &sineSource{
			rate:    rate,
			frames:  3 * rate,
			actual:  3 * rate,
			leftHz:  440,
			rightHz: 440,
			bounded: true,
		}
		stretched, err := TimeStretch(gen.source(), rate, 1.5)
		if err != nil {
			t.Fatal(err)
		}
		startOut := int64(rate) // 1s of output == 1.5s of source
		samples, err := readAllFrames(t, stretched, startOut)
		if err != nil {
			t.Fatal(err)
		}
		if len(gen.openOffsets) != 1 || gen.openOffsets[0] != int64(1.5*rate) {
			t.Fatalf("source opened at %v, want [%d]", gen.openOffsets, int64(1.5*rate))
		}
		if got := int64(len(samples) / 2); got != stretched.Frames-startOut {
			t.Fatalf("remaining frames=%d, want %d", got, stretched.Frames-startOut)
		}
		if pitch := dominantFreq(samples, 0, rate); math.Abs(pitch-440) > 15 {
			t.Fatalf("seeked pitch=%v Hz, want ~440 Hz", pitch)
		}
	})

	t.Run("truncation reports unexpected EOF", func(t *testing.T) {
		gen := &sineSource{
			rate:    rate,
			frames:  4 * rate,
			actual:  rate,
			leftHz:  440,
			rightHz: 440,
			bounded: true,
		}
		stretched, err := TimeStretch(gen.source(), rate, 1.5)
		if err != nil {
			t.Fatal(err)
		}
		_, err = readAllFrames(t, stretched, 0)
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("err=%v, want io.ErrUnexpectedEOF", err)
		}
	})

	t.Run("decoder error propagates", func(t *testing.T) {
		boom := errors.New("corrupt frame")
		gen := &sineSource{
			rate:    rate,
			frames:  4 * rate,
			actual:  rate,
			leftHz:  440,
			rightHz: 440,
			tailErr: boom,
			bounded: true,
		}
		stretched, err := TimeStretch(gen.source(), rate, 1.5)
		if err != nil {
			t.Fatal(err)
		}
		_, err = readAllFrames(t, stretched, 0)
		if !errors.Is(err, boom) {
			t.Fatalf("err=%v, want %v", err, boom)
		}
	})

	t.Run("unbounded short stream finishes cleanly", func(t *testing.T) {
		gen := &sineSource{
			rate:    rate,
			actual:  500, // shorter than one WSOLA window
			leftHz:  440,
			rightHz: 440,
			bounded: false,
		}
		stretched, err := TimeStretch(gen.source(), rate, 2)
		if err != nil {
			t.Fatal(err)
		}
		samples, err := readAllFrames(t, stretched, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(samples)/2 != 500 {
			t.Fatalf("frames=%d, want 500", len(samples)/2)
		}
	})

	t.Run("validation rejects invalid inputs", func(t *testing.T) {
		valid := (&sineSource{rate: rate, frames: rate, actual: rate, bounded: true}).source()
		for _, bad := range []float64{0, -1, 0.49, 2.01, math.NaN(), math.Inf(1)} {
			if _, err := TimeStretch(valid, rate, bad); err == nil {
				t.Fatalf("accepted invalid speed %v", bad)
			}
		}
		if _, err := TimeStretch(valid, 1000, 1.5); err == nil {
			t.Fatal("accepted invalid sample rate")
		}
		if _, err := TimeStretch(sequence.Source{}, rate, 1.5); err == nil {
			t.Fatal("accepted nil Open")
		}
	})
}
