package pcmplay

import (
	"math"
	"sync/atomic"
	"time"
)

// Mix describes the playback queue as seen by the audio callback.
type Mix struct {
	Current, Next         *Track
	CurrentGain, NextGain float64
	Overlap               time.Duration
	EQ                    *Equalizer
}

// Mixer is driven by a single audio render callback. Configure runs on the
// app thread and publishes one consistent snapshot to the rendering thread.
type Mixer struct {
	config        atomic.Pointer[Mix]
	frame, replay int64
	history       []float32
	fadeTo        *Track
	fadeFrames    int64
	eq            *Equalizer
	filters       [Bands][2]filterState
}

func NewMixer() *Mixer {
	return &Mixer{history: make([]float32, Rate*2)}
}

func (m *Mixer) Configure(conf Mix) { m.config.Store(&conf) }

// ResetClock is called after the output stops for a seek or replacement.
func (m *Mixer) ResetClock(frame int64) {
	m.frame, m.replay = frame, frame
	m.filters = [Bands][2]filterState{}
}

// Rewind saves the position reported by a paused device. The next callback
// replays frames the device discarded when stopping its queue.
func (m *Mixer) Rewind(frame int64) {
	m.replay = max(0, m.frame-int64(len(m.history)/2), min(frame, m.frame))
}

func (m *Mixer) Render(buf []float32) int {
	replay := min(int(m.frame-m.replay), len(buf)/2)
	for i := range replay {
		offset := int(m.replay%int64(len(m.history)/2)) * 2
		copy(buf[i*2:i*2+2], m.history[offset:offset+2])
		m.replay++
	}
	start := m.frame
	written := m.render(buf[replay*2:])
	clear(buf[(replay+written)*2:])
	for i := 0; i < len(buf)/2-replay; i++ {
		offset := int((start+int64(i))%int64(len(m.history)/2)) * 2
		copy(m.history[offset:offset+2], buf[(replay+i)*2:(replay+i+1)*2])
	}
	// Frames already replayed have their original clock coordinates.
	if replay < len(buf)/2 {
		m.replay = m.frame
	}
	return replay + written
}

func (m *Mixer) render(buf []float32) int {
	conf := m.config.Load()
	n := len(buf) / 2
	if n == 0 || conf == nil || conf.Current == nil {
		m.frame += int64(n)
		return 0
	}
	current, next := conf.Current, conf.Next
	if next == nil {
		m.fadeTo = nil
	}
	if conf.EQ != m.eq {
		m.eq = conf.EQ
		m.filters = [Bands][2]filterState{}
	}
	overlap := int64(conf.Overlap.Seconds() * Rate)
	total := current.total.Load()
	if total == 0 {
		total = current.hint.Load()
	}
	if overlap > 0 && next != nil {
		// Each short track keeps at least half its length outside the mix.
		nextLength := next.total.Load()
		if nextLength == 0 {
			nextLength = next.hint.Load()
		}
		overlap = min(overlap, total/2, nextLength/2)
	}
	for i := range n {
		frame := m.frame + int64(i) + 1
		var sample stereo
		if current.available() || current.done.Load() && current.available() {
			left, right := float32(conf.CurrentGain), float32(conf.NextGain)
			var b stereo
			if next != nil && next.Ready() && overlap > 0 && current.read >= total-overlap && next.available() {
				if m.fadeTo != next {
					m.fadeTo = next
					m.fadeFrames = min(overlap, max(1, total-current.read))
				}
				fade := float32(min(m.fadeFrames, next.read+1)) / float32(m.fadeFrames)
				b = next.take(frame)
				left, right = left*(1-fade), right*fade
			}
			a := current.take(frame)
			sample = stereo{a[0]*left + b[0]*right, a[1]*left + b[1]*right}
		} else if current.done.Load() {
			current.end.CompareAndSwap(0, frame)
			if next != nil && next.Ready() && next.available() {
				next.entered.CompareAndSwap(0, frame)
				b := next.take(frame)
				sample = stereo{b[0] * float32(conf.NextGain), b[1] * float32(conf.NextGain)}
			} else {
				break
			}
		} else {
			break
		}
		for ch, v := range sample {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				sample[ch] = 0
			}
		}
		if m.eq != nil {
			sample = m.eq.process(sample, &m.filters)
		}
		for ch, v := range sample {
			buf[i*2+ch] = max(-1, min(1, v))
		}
		if i == n-1 {
			m.publish(current, next, n)
			return n
		}
	}
	// Drivers fill unproduced frames with silence and include them in their
	// device clock. Return the actual count so they can report underruns.
	written := max(0, max(current.lastFrame, lastFrame(next))-m.frame)
	m.publish(current, next, n)
	return int(written)
}

func lastFrame(t *Track) int64 {
	if t == nil {
		return 0
	}
	return t.lastFrame
}

func (m *Mixer) publish(current, next *Track, n int) {
	current.publish()
	if next != nil {
		next.publish()
	}
	m.frame += int64(n)
}
