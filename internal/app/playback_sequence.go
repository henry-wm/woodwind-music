package app

import (
	"time"

	"github.com/nsgo-dev/nsgo/audio"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/HengWh/woodwind-music/internal/pcmplay"
	"github.com/HengWh/woodwind-music/internal/player"
)

type sequenceOutput struct {
	cx                           *core.Scope
	legacy                       player.NativeOutput
	sink                         *audio.Output
	mixer                        *pcmplay.Mixer
	current, queued              *sequenceTrack
	overlap                      time.Duration
	volume, gain, nextGain       float64
	speed                        float64
	eq                           *pcmplay.Equalizer
	stopFade                     func() bool
	level                        float64
	stop                         func() bool
	paused, usingLegacy, running bool
	nextRouteCheck               time.Time
	onRoute                      func()
}

type sequenceTrack struct {
	stream        music.Stream
	duration      time.Duration
	pcm           *pcmplay.Track
	events        player.NativeEvents
	entered       func(time.Duration)
	loaded, ended bool
	lastPosition  time.Duration
	stationary    int
	buffering     bool
}

func newSequenceOutput(cx *core.Scope, legacy player.NativeOutput) *sequenceOutput {
	return &sequenceOutput{cx: cx, legacy: legacy, mixer: pcmplay.NewMixer(), volume: 1, gain: 1, speed: 1, level: 1}
}

func (o *sequenceOutput) Open(source string, paused bool, events player.NativeEvents) {
	o.OpenStream(music.Stream{URL: source}, 0, 0, paused, events)
}

func (o *sequenceOutput) OpenStream(stream music.Stream, duration, at time.Duration, paused bool, events player.NativeEvents) {
	o.Close()
	o.paused = paused
	o.level = 1
	o.current = &sequenceTrack{stream: stream, duration: duration, events: events}
	if !pcmplay.Supported(stream) {
		o.fallback(at)
		return
	}
	o.current.pcm = pcmplay.Decode(stream, at, duration, o.speed)
	o.configure()
	o.schedule()
}

func (o *sequenceOutput) fallback(at time.Duration) {
	if o.current == nil || o.usingLegacy {
		return
	}
	t := o.current
	o.releasePCM()
	o.usingLegacy = true
	o.legacy.SetSpeed(o.speed)
	o.legacy.SetVolume(min(1, max(0, o.volume*o.gain)))
	events := t.events
	if at > 0 {
		loaded := events.Loaded
		events.Loaded = func(d time.Duration) {
			o.legacy.Seek(at)
			loaded(d)
		}
	}
	if headers, ok := o.legacy.(interface {
		OpenWithHeaders(string, map[string]string, bool, player.NativeEvents)
	}); ok {
		headers.OpenWithHeaders(t.stream.URL, t.stream.Headers, o.paused, events)
	} else {
		o.legacy.Open(t.stream.URL, o.paused, events)
	}
}

func (o *sequenceOutput) CanQueue() bool {
	return o.current != nil && o.current.pcm != nil && o.current.loaded && !o.current.ended && !o.usingLegacy
}

func (o *sequenceOutput) QueueStream(stream music.Stream, duration, overlap time.Duration, events player.NativeEvents, entered func(time.Duration)) bool {
	if !o.CanQueue() || !pcmplay.Supported(stream) {
		return false
	}
	o.clearQueued()
	o.queued = &sequenceTrack{stream: stream, duration: duration, events: events, entered: entered, pcm: pcmplay.Decode(stream, 0, duration, o.speed)}
	o.overlap = overlap
	o.configure()
	return true
}

func (o *sequenceOutput) CancelQueued() {
	if o.queued == nil {
		return
	}
	next := o.queued.pcm
	o.clearQueued()
	o.configure()
	if next.HasRendered() && o.sink != nil {
		// The device buffer can already contain some of the reverted mix.
		o.Seek(o.position())
	}
}

func (o *sequenceOutput) clearQueued() {
	if o.queued != nil {
		o.queued.pcm.Close()
		o.queued = nil
	}
}

func (o *sequenceOutput) SetPaused(paused bool) {
	if o.paused == paused {
		return
	}
	o.paused = paused
	if o.current == nil {
		return
	}
	if o.usingLegacy {
		o.legacy.SetPaused(paused)
		return
	}
	o.cancelFade()
	if o.cx.Env().OS() == core.OSAndroid {
		if paused {
			o.pausePCM()
		}
	} else if paused && o.running && !o.current.ended {
		o.fade(0, 180*time.Millisecond, o.pausePCM)
	} else if paused {
		o.pausePCM()
	} else {
		if !o.running {
			o.level = 0
		}
		o.fade(1, 260*time.Millisecond, nil)
	}
	o.schedule()
}

func (o *sequenceOutput) cancelFade() {
	if o.stopFade != nil {
		o.stopFade()
		o.stopFade = nil
	}
}

func (o *sequenceOutput) fade(to float64, duration time.Duration, done func()) {
	start, from := o.cx.Now(), o.level
	var tick func()
	tick = func() {
		fraction := min(1, float64(o.cx.Now().Sub(start))/float64(duration))
		o.level = from + (to-from)*fraction
		o.configure()
		if fraction == 1 {
			o.stopFade = nil
			if done != nil {
				done()
			}
			return
		}
		o.cx.Run(func() { o.stopFade = o.cx.AfterFunc(16*time.Millisecond, tick) })
	}
	tick()
}

func (o *sequenceOutput) SetVolume(volume float64) { o.SetLevels(volume, 1, 1) }

func (o *sequenceOutput) SetLevels(volume, gain, next float64) {
	o.volume, o.gain, o.nextGain = volume, gain, next
	if o.usingLegacy {
		o.legacy.SetVolume(min(1, max(0, volume*gain)))
	} else {
		o.configure()
	}
}

func (o *sequenceOutput) setEqualizer(gains pcmplay.Gains) {
	if gains == (pcmplay.Gains{}) {
		o.eq = nil
	} else {
		o.eq = pcmplay.NewEqualizer(gains)
	}
	o.configure()
}

func (o *sequenceOutput) SetSpeed(speed float64) {
	if o.speed == speed {
		return
	}
	o.speed = speed
	if o.usingLegacy {
		o.legacy.SetSpeed(speed)
	} else if o.current != nil && o.current.pcm != nil {
		o.Seek(o.position())
	}
}

func (o *sequenceOutput) Seek(at time.Duration) {
	if o.usingLegacy {
		o.legacy.Seek(at)
		return
	}
	if t := o.current; t != nil {
		o.clearQueued()
		o.pausePCM()
		if o.sink != nil {
			frame, _ := o.sink.Position()
			o.mixer.ResetClock(frame)
		}
		t.pcm.Close()
		t.pcm = pcmplay.Decode(t.stream, at, t.duration, o.speed)
		t.ended, t.buffering = false, false
		t.stationary = 0
		o.configure()
		o.schedule()
	}
}

func (o *sequenceOutput) Close() {
	o.releasePCM()
	o.legacy.Close()
	o.current, o.usingLegacy = nil, false
}

func (o *sequenceOutput) releasePCM() {
	o.cancelFade()
	if o.stop != nil {
		o.stop()
		o.stop = nil
	}
	if o.sink != nil {
		o.sink.Close()
		o.sink = nil
	}
	o.running = false
	o.clearQueued()
	if o.current != nil && o.current.pcm != nil {
		o.current.pcm.Close()
		o.current.pcm = nil
	}
	o.mixer.ResetClock(0)
	o.configure()
}

func (o *sequenceOutput) configure() {
	conf := pcmplay.Mix{CurrentGain: o.volume * o.gain * o.level, NextGain: o.volume * o.nextGain * o.level, Overlap: o.overlap, EQ: o.eq}
	if o.current != nil {
		conf.Current = o.current.pcm
	}
	if o.queued != nil {
		conf.Next = o.queued.pcm
	}
	o.mixer.Configure(conf)
}

func (o *sequenceOutput) schedule() {
	if o.stop != nil || o.current == nil || o.usingLegacy {
		return
	}
	o.cx.Run(func() {
		o.stop = o.cx.AfterFunc(25*time.Millisecond, func() {
			o.stop = nil
			o.tick()
		})
	})
}

func (o *sequenceOutput) tick() {
	t := o.current
	if t == nil || t.pcm == nil || o.usingLegacy {
		return
	}
	if err := t.pcm.Err(); err != nil {
		o.fallback(o.position())
		return
	}
	if q := o.queued; q != nil && q.pcm.Err() != nil {
		o.clearQueued()
		o.configure()
	}
	if !t.pcm.Ready() {
		o.schedule()
		return
	}
	if !t.loaded {
		t.loaded = true
		t.duration = t.pcm.Duration()
		t.events.Loaded(t.duration)
	}
	if !o.paused && !o.running {
		if o.sink == nil {
			o.openSink()
		}
		if o.sink == nil || o.sink.Start() != nil {
			o.fallback(o.position())
			return
		}
		o.running = true
	}
	if o.paused && !o.running || o.sink == nil {
		return
	}
	if o.onRoute != nil && !o.cx.Now().Before(o.nextRouteCheck) {
		o.nextRouteCheck = o.cx.Now().Add(2 * time.Second)
		o.onRoute()
	}
	frame, _ := o.sink.Position()
	if q := o.queued; q != nil && q.pcm.EnterFrame() > 0 && frame >= q.pcm.EnterFrame() {
		o.current, o.queued = q, nil
		o.gain, o.nextGain = o.nextGain, 1
		t.pcm.Close()
		q.loaded = true
		q.duration = q.pcm.Duration()
		o.configure()
		q.entered(q.pcm.Position(frame))
		t = q
	}
	if end := t.pcm.EndFrame(); end > 0 && frame >= end-1 {
		// The last frame can arrive one callback before the first next frame.
		// Give a rendered boundary precedence over a conventional end.
		if q := o.queued; q == nil || q.pcm.EnterFrame() == 0 {
			o.cancelFade()
			o.pausePCM()
			t.ended = true
			t.events.Ended()
			return
		}
	}
	pos := t.pcm.Position(frame)
	if pos == t.lastPosition {
		t.stationary++
	} else {
		t.lastPosition, t.stationary = pos, 0
	}
	if buffering := t.stationary >= 8; buffering != t.buffering {
		t.buffering = buffering
		t.events.Buffer(buffering)
	}
	t.events.Progress(pos, t.pcm.Duration())
	o.schedule()
}

func (o *sequenceOutput) openSink() {
	sink, err := audio.NewOutput(o.cx, audio.OutputConfig{SampleRate: pcmplay.Rate, Channels: 2,
		Render: o.mixer.Render, OnInterrupt: func(err error) {
			o.running = false
			if o.onRoute != nil {
				o.onRoute()
			}
			if o.sink != nil {
				frame, _ := o.sink.Position()
				o.mixer.Rewind(frame)
			}
			o.schedule()
		},
	})
	if err == nil {
		o.sink = sink
		if o.onRoute != nil {
			o.onRoute()
		}
	}
}

func (o *sequenceOutput) position() time.Duration {
	frame := int64(0)
	if o.sink != nil {
		frame, _ = o.sink.Position()
	}
	return o.current.pcm.Position(frame)
}

func (o *sequenceOutput) pausePCM() {
	if o.sink == nil || !o.running {
		return
	}
	o.sink.Pause()
	o.running = false
	frame, _ := o.sink.Position()
	o.mixer.Rewind(frame)
}
