package pcmplay

import "math"

const Bands = 10

var Frequencies = [Bands]int{31, 62, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}

type Gains [Bands]int8

type filter struct {
	b0, b1, b2, a1, a2 float64
	active             bool
}

type filterState struct{ z1, z2 float64 }

type Equalizer struct {
	filters [Bands]filter
	preamp  float64
}

func NewEqualizer(gains Gains) *Equalizer {
	eq := &Equalizer{}
	for i, gain := range gains {
		db := float64(max(-12, min(12, gain)))
		if db == 0 {
			continue
		}
		// Cascaded peaking biquads. One octave between adjacent bands.
		amplitude := math.Pow(10, db/40)
		w := 2 * math.Pi * float64(Frequencies[i]) / Rate
		sine, cosine := math.Sincos(w)
		alpha := sine / (2 * 1.41421356237)
		a0 := 1 + alpha/amplitude
		eq.filters[i] = filter{
			b0: (1 + alpha*amplitude) / a0, b1: -2 * cosine / a0, b2: (1 - alpha*amplitude) / a0,
			a1: -2 * cosine / a0, a2: (1 - alpha/amplitude) / a0, active: true,
		}
	}
	// Reserve headroom for the maximum response of the combined filters.
	// Adding all band gains would mute profiles with a broad, flat boost.
	peak := 1.0
	for i := range 512 {
		freq := 8 * math.Pow(float64(Rate/2)/8, float64(i)/511)
		peak = max(peak, eq.response(freq))
	}
	eq.preamp = 1 / math.Sqrt(peak)
	return eq
}

func (e *Equalizer) response(freq float64) float64 {
	w := 2 * math.Pi * freq / Rate
	s1, c1 := math.Sincos(w)
	s2, c2 := math.Sincos(2 * w)
	gain := 1.0
	for _, f := range e.filters {
		if !f.active {
			continue
		}
		nr, ni := f.b0+f.b1*c1+f.b2*c2, f.b1*s1+f.b2*s2
		dr, di := 1+f.a1*c1+f.a2*c2, f.a1*s1+f.a2*s2
		gain *= (nr*nr + ni*ni) / (dr*dr + di*di)
	}
	return gain
}

func (e *Equalizer) process(s stereo, states *[Bands][2]filterState) stereo {
	for ch, sample := range s {
		y := float64(sample) * e.preamp
		for i, f := range e.filters {
			if !f.active {
				continue
			}
			state := &states[i][ch]
			x := y
			y = f.b0*x + state.z1
			state.z1 = f.b1*x - f.a1*y + state.z2
			state.z2 = f.b2*x - f.a2*y
		}
		s[ch] = float32(y)
	}
	return s
}
