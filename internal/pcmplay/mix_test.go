package pcmplay

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/HengWh/woodwind-music/internal/music"
)

type memoryAudio struct{ *bytes.Reader }

func (memoryAudio) Close() error { return nil }

func wave(samples []int16) music.Stream {
	data := make([]byte, 44+len(samples)*2)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], Rate)
	binary.LittleEndian.PutUint32(data[28:], Rate*2)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(len(samples)*2))
	for i, s := range samples {
		binary.LittleEndian.PutUint16(data[44+i*2:], uint16(s))
	}
	return music.Stream{Type: "wav", OpenAudio: func(context.Context) (io.ReadSeekCloser, error) {
		return memoryAudio{bytes.NewReader(data)}, nil
	}}
}

func decoded(t *testing.T, samples []int16) *Track {
	t.Helper()
	track := Decode(wave(samples), 0, 0, 1)
	t.Cleanup(track.Close)
	deadline := time.Now().Add(2 * time.Second)
	for !track.done.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !track.done.Load() || !track.Ready() || track.Err() != nil {
		t.Fatalf("decoder not ready: %v", track.Err())
	}
	return track
}

func TestGaplessWAVBoundary(t *testing.T) {
	samples := []int16{-600, -400, -100, 400, 500, 700, 800}
	a, b := decoded(t, samples[:3]), decoded(t, samples[3:])
	m := NewMixer()
	m.Configure(Mix{Current: a, Next: b, CurrentGain: 1, NextGain: 1})
	got := make([]float32, len(samples)*2)
	if n := m.Render(got[:4]); n != 2 {
		t.Fatalf("first callback rendered %d frames", n)
	}
	if n := m.Render(got[4:]); n != 5 {
		t.Fatalf("boundary callback rendered %d frames", n)
	}
	for i, s := range samples {
		if got[i*2] != float32(s)/32768 || got[i*2] != got[i*2+1] {
			t.Fatalf("at frame %d: want %d, got %g (%g)", i, s, got[i*2], got[i*2+1])
		}
	}
	if b.EnterFrame() != 4 || a.EndFrame() != 4 {
		t.Fatalf("boundary marks: end %v, entered %v", a.EndFrame(), b.EnterFrame())
	}
}

func TestCrossfadeAppliesIndependentTrackGains(t *testing.T) {
	const length = 12
	a := decoded(t, slices.Repeat([]int16{8192}, length))
	b := decoded(t, slices.Repeat([]int16{16384}, length))
	m := NewMixer()
	m.Configure(Mix{Current: a, Next: b, CurrentGain: .5, NextGain: .75, Overlap: 4*time.Second/Rate + 1})
	got := make([]float32, (length+1)*2)
	if n := m.Render(got); n != length+1 {
		t.Fatalf("rendered %d frames", n)
	}
	want := []float32{.125, .1875, .25, .3125, .375, .375}
	for i, v := range want {
		if result := got[(length-5+i)*2]; result != v {
			t.Errorf("fade frame %d: want %g, got %g", i, v, result)
		}
	}
	if b.publishedRead.Load() != 5 || b.EnterFrame() != length+1 {
		t.Fatal("overlap did not advance the incoming track's position")
	}
}

func TestRewindReplaysFramesDiscardedByDevice(t *testing.T) {
	a := decoded(t, []int16{300, 400, 500, 600, 700})
	m := NewMixer()
	m.Configure(Mix{Current: a, CurrentGain: 1})
	first, second := make([]float32, 8), make([]float32, 6)
	m.Render(first)
	m.Rewind(2)
	if n := m.Render(second); n != 3 {
		t.Fatalf("rendered %d frames after pause/resume", n)
	}
	if !slices.Equal(first[4:], second[:4]) || second[4] != 700.0/32768 || a.publishedRead.Load() != 5 {
		t.Fatalf("pause/resume lost samples: %v, %v", first, second)
	}
}

func TestEqualizerBoostsBandRelativeToOthersWithoutClipping(t *testing.T) {
	var gains Gains
	gains[5] = 12
	eq := NewEqualizer(gains)
	measure := func(freq float64) float64 {
		var state [Bands][2]filterState
		var square float64
		for i := range Rate / 4 {
			s := float32(math.Sin(2 * math.Pi * freq * float64(i) / Rate))
			got := float64(eq.process(stereo{s, s}, &state)[0])
			if math.Abs(got) > 1.01 {
				t.Fatalf("equalizer output exceeds full scale: %g", got)
			}
			if i > Rate/8 {
				square += got * got
			}
		}
		return square
	}
	if at, away := measure(1000), measure(100); at < 10*away {
		t.Fatalf("1kHz energy %g, away from band %g", at, away)
	}
}
