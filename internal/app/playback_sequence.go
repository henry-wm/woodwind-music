package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/HengWh/woodwind-music/internal/pcm"
	"github.com/HengWh/woodwind-music/internal/pcm/codec"
	"github.com/nsgo-dev/nsgo/audio"
	"github.com/nsgo-dev/nsgo/audio/sequence"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/HengWh/woodwind-music/internal/player"
)

const pcmRate = 48000

type pcmSink interface {
	Start() error
	Pause()
	Close()
	Position() (int64, time.Time)
}

type sequenceOutput struct {
	cx                           *core.Scope
	legacy                       player.NativeOutput
	sink                         pcmSink
	openSinkFn                   func(audio.OutputConfig) (pcmSink, error)
	openSrcFn                    func(context.Context, music.Stream, int) (sequence.Source, error)
	mixer                        pcm.Mixer
	current, queued              *sequenceTrack
	overlap                      time.Duration
	volume, gain, nextGain       float64
	speed                        float64
	fadeOut                      *pcm.VolumeRamp
	stop                         func() bool
	paused, usingLegacy, running bool
	audioEnabled                 bool
}

type sequenceTrack struct {
	stream        music.Stream
	duration      time.Duration
	events        player.NativeEvents
	entered       func(time.Duration)
	loaded, ended bool
	lastPosition  time.Duration
	stationary    int
	buffering     bool

	mu           sync.Mutex
	cancel       context.CancelFunc
	pcm          *sequence.Track
	ready        atomic.Bool
	failure      atomic.Pointer[error]
	startAt      time.Duration
	resumeAt     time.Duration
	needsPrepare bool
	speed        float64
	initialGain  float64
	total        time.Duration
}

func newSequenceOutput(cx *core.Scope, legacy player.NativeOutput) *sequenceOutput {
	return &sequenceOutput{cx: cx, legacy: legacy, volume: 1, gain: 1, nextGain: 1, speed: 1}
}

func sequenceSupported(stream music.Stream) bool {
	switch stream.Type {
	case "wav", "flac", "ogg", "mp3", "aac", "m4a":
		return true
	default:
		return false
	}
}

func (o *sequenceOutput) Open(source string, paused bool, events player.NativeEvents) {
	o.OpenStream(music.Stream{URL: source}, 0, 0, paused, events)
}

func (o *sequenceOutput) OpenStream(stream music.Stream, duration, at time.Duration, paused bool, events player.NativeEvents) {
	o.Close()
	o.paused = paused
	o.current = &sequenceTrack{stream: stream, duration: duration, events: events, startAt: at, resumeAt: at}
	if !sequenceSupported(stream) {
		o.fallback(at)
		return
	}
	o.prepare(o.current, at, o.gain, o.speed)
	o.applyVolume(0)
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
	streams, seeksOnOpen := o.legacy.(interface {
		OpenFallbackStream(music.Stream, time.Duration, bool, player.NativeEvents)
	})
	if at > 0 {
		loaded := events.Loaded
		ended := events.Ended
		events.Loaded = func(d time.Duration) {
			if !o.paused && d > 0 && at >= d-100*time.Millisecond {
				if loaded != nil {
					loaded(d)
				}
				o.legacy.SetPaused(true)
				if ended != nil {
					ended()
				}
				return
			}
			if !seeksOnOpen {
				o.legacy.Seek(at)
			}
			if loaded != nil {
				loaded(d)
			}
		}
	}
	if seeksOnOpen {
		streams.OpenFallbackStream(t.stream, at, o.paused, events)
	} else if headers, ok := o.legacy.(interface {
		OpenWithHeaders(string, map[string]string, bool, player.NativeEvents)
	}); ok {
		headers.OpenWithHeaders(t.stream.URL, t.stream.Headers, o.paused, events)
	} else {
		o.legacy.Open(t.stream.URL, o.paused, events)
	}
}

func (o *sequenceOutput) CanQueue() bool {
	return o.current != nil && o.current.track() != nil && o.current.loaded && !o.current.ended && !o.usingLegacy
}

func (o *sequenceOutput) QueueStream(stream music.Stream, duration, overlap time.Duration, events player.NativeEvents, entered func(time.Duration)) bool {
	if !o.CanQueue() || !sequenceSupported(stream) {
		return false
	}
	o.clearQueued()
	q := &sequenceTrack{stream: stream, duration: duration, events: events, entered: entered}
	o.queued = q
	o.overlap = overlap
	o.prepare(q, 0, o.nextGain, 1)
	o.configure()
	return true
}

func (o *sequenceOutput) CancelQueued() {
	if o.queued == nil {
		return
	}
	next := o.queued.track()
	o.clearQueued()
	o.configure()
	if next != nil && next.EnteredFrame() > 0 && o.sink != nil {
		o.Seek(o.position())
	}
}

func (o *sequenceOutput) clearQueued() {
	if o.queued != nil {
		o.queued.close()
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
	o.fadeOut = nil
	if o.cx.Env().OS() == core.OSAndroid {
		if paused {
			o.pausePCM()
		} else {
			o.prepareForResume()
			o.applyVolume(0)
		}
	} else if paused && o.running && !o.current.ended {
		o.fadeOut = o.mixer.SetVolume(0, int64(0.18*pcmRate))
	} else if paused {
		o.pausePCM()
	} else {
		o.prepareForResume()
		if !o.running {
			o.mixer.SetVolume(0, 0)
		}
		o.applyVolume(int64(0.26 * pcmRate))
	}
	o.schedule()
}

func (o *sequenceOutput) prepareForResume() {
	if t := o.current; t != nil && t.needsPrepare {
		t.needsPrepare = false
		o.prepare(t, t.resumeAt, o.gain, o.speed)
		o.configure()
	}
}

func (o *sequenceOutput) SetVolume(volume float64) { o.SetLevels(volume, 1, 1) }

func (o *sequenceOutput) SetLevels(volume, gain, next float64) {
	o.volume, o.gain, o.nextGain = volume, gain, next
	if o.usingLegacy {
		o.legacy.SetVolume(min(1, max(0, volume*gain)))
		return
	}
	if o.fadeOut == nil {
		o.applyVolume(0)
	}
}

func (o *sequenceOutput) targetVolume() float64 {
	level := o.volume
	if o.current != nil && o.current.initialGain > 0 {
		level *= o.gain / o.current.initialGain
	} else {
		level *= o.gain
	}
	return min(1, max(0, level))
}

func (o *sequenceOutput) applyVolume(frames int64) {
	o.mixer.SetVolume(o.targetVolume(), frames)
}

func (o *sequenceOutput) setEqualizer(gains eqGains) {
	if gains == (eqGains{}) {
		o.mixer.SetEqualizer(nil)
		return
	}
	var values [eqBands]float64
	for i, g := range gains {
		values[i] = float64(max(-12, min(12, g)))
	}
	if eq, err := pcm.NewEqualizer(pcmRate, values); err == nil {
		o.mixer.SetEqualizer(eq)
	}
}

func (o *sequenceOutput) SetSpeed(speed float64) {
	if o.speed == speed {
		return
	}
	o.speed = speed
	if o.usingLegacy {
		o.legacy.SetSpeed(speed)
	} else if o.current != nil {
		o.Seek(o.position())
	}
}

func (o *sequenceOutput) Seek(at time.Duration) {
	if o.usingLegacy {
		o.legacy.Seek(at)
		return
	}
	if t := o.current; t != nil {
		o.fadeOut = nil
		o.clearQueued()
		o.stopSinkAndReset()
		t.close()
		t.ended, t.buffering, t.needsPrepare = false, false, false
		t.stationary = 0
		t.startAt, t.resumeAt = at, at
		o.prepare(t, at, o.gain, o.speed)
		o.applyVolume(0)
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
	o.fadeOut = nil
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
	if o.current != nil {
		o.current.close()
	}
	o.mixer.Set(nil, nil, 0)
	o.mixer.ResetClock(0)
}

func (o *sequenceOutput) configure() {
	var cur, next *sequence.Track
	if o.current != nil {
		cur = o.current.track()
	}
	if o.queued != nil {
		next = o.queued.track()
	}
	overlapFrames := int64(o.overlap.Seconds() * pcmRate)
	o.mixer.Set(cur, next, overlapFrames)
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
	if t == nil || o.usingLegacy {
		return
	}
	if err := t.prepareErr(); err != nil {
		o.fallback(o.position())
		return
	}
	if q := o.queued; q != nil {
		if q.prepareErr() != nil {
			o.clearQueued()
			o.configure()
		} else if qt := q.track(); qt != nil {
			if qerr := qt.Err(); qerr != nil && !errors.Is(qerr, io.ErrUnexpectedEOF) {
				o.clearQueued()
				o.configure()
			}
		}
	}
	if !t.ready.Load() {
		o.schedule()
		return
	}
	o.configure()
	if !t.loaded {
		t.loaded = true
		t.duration = t.knownDuration()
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
		if o.cx.Env().OS() != core.OSAndroid {
			o.applyVolume(int64(0.26 * pcmRate))
		} else {
			o.applyVolume(0)
		}
	}
	if o.paused && !o.running || o.sink == nil {
		return
	}
	frame, _ := o.sink.Position()
	if o.fadeOut != nil {
		if done := o.fadeOut.DoneFrame(); done > 0 && frame >= done {
			o.fadeOut = nil
			o.pausePCM()
			return
		}
	}
	if q := o.queued; q != nil {
		if qt := q.track(); qt != nil && qt.EnteredFrame() > 0 && frame >= qt.EnteredFrame() {
			o.current, o.queued = q, nil
			o.gain, o.nextGain = o.nextGain, 1
			o.speed = q.speed
			t.close()
			q.loaded = true
			q.duration = q.knownDuration()
			o.configure()
			if o.fadeOut == nil {
				o.applyVolume(0)
			}
			q.entered(q.positionAt(frame))
			t = q
		}
	}
	cur := t.track()
	if cur != nil {
		decodeErr := cur.Err()
		if decodeErr != nil && o.queued != nil && !t.isTailEOF(decodeErr, t.positionAt(frame)) {
			// A mid-track decode failure must fall back rather than jump to the next track.
			o.clearQueued()
			o.configure()
		}
		if end := cur.EndFrame(); end > 0 && frame >= end-1 {
			var nextEntered int64
			if q := o.queued; q != nil {
				if qt := q.track(); qt != nil {
					nextEntered = qt.EnteredFrame()
				}
			}
			if nextEntered == 0 {
				if decodeErr != nil && !t.isTailEOF(decodeErr, t.positionAt(end)) {
					o.fallback(t.positionAt(end))
					return
				}
				o.fadeOut = nil
				o.pausePCM()
				t.ended = true
				t.events.Ended()
				return
			}
		}
		if decodeErr != nil && cur.EnteredFrame() == 0 && t.stationary >= 2 {
			// Decoder exited before producing any audio frame, so EndFrame will never be set.
			if !o.paused && t.startAt > 0 && t.isTailEOF(decodeErr, t.startAt) {
				o.fadeOut = nil
				o.pausePCM()
				t.ended = true
				t.events.Ended()
				return
			}
			o.fallback(o.position())
			return
		}
	}
	pos := t.positionAt(frame)
	if pos == t.lastPosition {
		t.stationary++
	} else {
		t.lastPosition, t.stationary = pos, 0
	}
	if buffering := t.stationary >= 8; buffering != t.buffering {
		t.buffering = buffering
		t.events.Buffer(buffering)
	}
	t.events.Progress(pos, t.knownDuration())
	o.schedule()
}

func (o *sequenceOutput) openSink() {
	cfg := audio.OutputConfig{
		SampleRate: pcmRate,
		Channels:   2,
		Render:     o.mixer.Render,
		OnInterrupt: func(error) {
			o.handleInterrupt()
		},
	}
	if o.openSinkFn != nil {
		if sink, err := o.openSinkFn(cfg); err == nil {
			o.sink = sink
		}
		return
	}
	if !o.audioEnabled {
		o.audioEnabled = true
		// NSGo v0.6.0's core.Scope.NewAudioOutput omits enableService(AudioEnabler.EnableAudio),
		// leaving Android's msgAudioOutputReport reply handler unregistered until another audio
		// API enables it. OnInterruption invokes observeAudio -> EnableAudio unconditionally.
		audio.OnInterruption(o.cx, func(audio.Interruption) {})
	}
	sink, err := audio.NewOutput(o.cx, cfg)
	if err == nil {
		o.sink = sink
	}
}

func (o *sequenceOutput) handleInterrupt() {
	if !o.running {
		return
	}
	o.fadeOut = nil
	o.paused = true
	o.pausePCM()
	if o.current != nil && o.current.events.Interrupted != nil {
		o.current.events.Interrupted()
	}
}

func (o *sequenceOutput) position() time.Duration {
	if o.current == nil {
		return 0
	}
	if o.current.needsPrepare {
		return o.current.resumeAt
	}
	frame := int64(0)
	if o.sink != nil {
		frame, _ = o.sink.Position()
	}
	return o.current.positionAt(frame)
}

func (o *sequenceOutput) stopSinkAndReset() {
	if o.sink == nil {
		o.running = false
		return
	}
	if o.running {
		o.sink.Pause()
		o.running = false
	}
	frame, _ := o.sink.Position()
	o.mixer.ResetClock(frame)
}

func (o *sequenceOutput) pausePCM() {
	if o.current != nil {
		o.current.resumeAt = o.position()
	}
	o.stopSinkAndReset()
	o.clearQueued()
	o.mixer.Set(nil, nil, 0)
	if o.current != nil {
		o.current.close()
		o.current.needsPrepare = true
	}
}

func (o *sequenceOutput) prepare(t *sequenceTrack, at time.Duration, gain, speed float64) {
	t.close()
	if math.IsNaN(speed) || math.IsInf(speed, 0) || speed < 0.5 || speed > 2 {
		speed = 1
	}
	if gain <= 0 {
		gain = 1
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.mu.Lock()
	t.cancel = cancel
	t.pcm = nil
	t.startAt = at
	t.resumeAt = at
	t.speed = speed
	t.initialGain = gain
	t.total = t.duration
	t.mu.Unlock()
	t.ready.Store(false)
	t.failure.Store(nil)

	stream := t.stream
	openSrc := o.openSrcFn
	if openSrc == nil {
		openSrc = openSequenceSource
	}
	go func() {
		src, err := openSrc(ctx, stream, pcmRate)
		if err != nil {
			if ctx.Err() == nil {
				t.failure.Store(&err)
			}
			return
		}
		origFrames := src.Frames
		if speed != 1 {
			src, err = pcm.TimeStretch(src, pcmRate, speed)
			if err != nil {
				if ctx.Err() == nil {
					t.failure.Store(&err)
				}
				return
			}
		}
		src.Gain = float32(gain)
		startFrame := max(0, int64(math.Round(at.Seconds()*float64(pcmRate)/speed)))
		if src.Frames > 0 && startFrame >= src.Frames {
			startFrame = src.Frames - 1
		}
		track, err := sequence.Prepare(ctx, src, startFrame)
		if err != nil {
			if ctx.Err() == nil {
				t.failure.Store(&err)
			}
			return
		}
		t.mu.Lock()
		if ctx.Err() != nil {
			t.mu.Unlock()
			track.Close()
			return
		}
		t.pcm = track
		if origFrames > 0 {
			t.total = time.Duration(float64(origFrames) / float64(pcmRate) * float64(time.Second))
		}
		t.mu.Unlock()
		t.ready.Store(true)
	}()
}

func (t *sequenceTrack) track() *sequence.Track {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.pcm
}

func (t *sequenceTrack) prepareErr() error {
	if err := t.failure.Load(); err != nil {
		return *err
	}
	return nil
}

func (t *sequenceTrack) tailWindow() time.Duration {
	t.mu.Lock()
	speed := t.speed
	t.mu.Unlock()
	if speed <= 0 {
		speed = 1
	}
	// sequence.Track reads ahead by 32768 output frames (~0.68s at 48 kHz, longer at
	// faster speeds). Allow extra slack for container/header length rounding.
	lookahead := time.Duration(float64(32768) * speed / float64(pcmRate) * float64(time.Second))
	return lookahead + 2*time.Second
}

func (t *sequenceTrack) isTailEOF(err error, pos time.Duration) bool {
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		return false
	}
	dur := t.knownDuration()
	return dur <= 0 || pos+t.tailWindow() >= dur
}

func (t *sequenceTrack) close() {
	t.mu.Lock()
	cancel, tr := t.cancel, t.pcm
	t.cancel, t.pcm = nil, nil
	t.mu.Unlock()
	t.ready.Store(false)
	if cancel != nil {
		cancel()
	}
	if tr != nil {
		tr.Close()
	}
}

func (t *sequenceTrack) knownDuration() time.Duration {
	t.mu.Lock()
	d := t.total
	t.mu.Unlock()
	if d > 0 {
		return d
	}
	return t.duration
}

func (t *sequenceTrack) positionAt(heardFrame int64) time.Duration {
	t.mu.Lock()
	tr, startAt, speed, total := t.pcm, t.startAt, t.speed, t.total
	t.mu.Unlock()
	if tr == nil || speed <= 0 {
		return startAt
	}
	entered := tr.EnteredFrame()
	if entered <= 0 || heardFrame < entered {
		return startAt
	}
	played := heardFrame - entered
	pos := startAt + time.Duration(float64(played)*speed/float64(pcmRate)*float64(time.Second))
	if total > 0 {
		pos = min(pos, total)
	}
	return pos
}

func openSequenceSource(ctx context.Context, stream music.Stream, outputRate int) (sequence.Source, error) {
	open := func(openCtx context.Context) (io.ReadSeekCloser, error) {
		return openStreamReader(openCtx, stream)
	}
	switch stream.Type {
	case "wav":
		return sequence.WAV(ctx, open, outputRate)
	case "mp3":
		return codec.Open(ctx, codec.MP3, open, outputRate)
	case "flac":
		return codec.Open(ctx, codec.FLAC, open, outputRate)
	case "ogg":
		return codec.Open(ctx, codec.Vorbis, open, outputRate)
	case "aac":
		return codec.Open(ctx, codec.AAC, open, outputRate)
	case "m4a":
		return codec.Open(ctx, codec.M4A, open, outputRate)
	default:
		return sequence.Source{}, errors.New("unsupported PCM format")
	}
}

func openStreamReader(ctx context.Context, stream music.Stream) (io.ReadSeekCloser, error) {
	if stream.OpenAudio != nil {
		return stream.OpenAudio(ctx)
	}
	if path, ok := music.PathOf(stream.URL); ok {
		return os.Open(path)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, stream.URL, nil)
	if err != nil {
		return nil, err
	}
	if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
		return nil, errors.New("unsupported PCM source")
	}
	for k, v := range stream.Headers {
		req.Header.Set(k, v)
	}
	return &httpAudio{req: req, client: music.HeadersStay(http.DefaultClient, req.URL.Hostname(), stream.Headers), size: stream.Size}, nil
}

// httpAudio keeps sequential reads on one request and issues Range requests on seek.
type httpAudio struct {
	req    *http.Request
	client *http.Client
	body   io.ReadCloser
	offset int64
	size   int64
}

func (r *httpAudio) Read(p []byte) (int, error) {
	if r.body == nil {
		if r.size > 0 && r.offset >= r.size {
			return 0, io.EOF
		}
		req := r.req.Clone(r.req.Context())
		req.Header.Set("Accept-Encoding", "identity")
		req.Header.Del("Range")
		if r.offset != 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", r.offset))
		}
		res, err := r.client.Do(req)
		if err != nil {
			return 0, err
		}
		if res.StatusCode == http.StatusPartialContent {
			contentRange := res.Header.Get("Content-Range")
			if !strings.HasPrefix(contentRange, fmt.Sprintf("bytes %d-", r.offset)) {
				res.Body.Close()
				return 0, errors.New("invalid audio range")
			}
			if _, size, ok := strings.Cut(contentRange, "/"); ok {
				if total, err := strconv.ParseInt(size, 10, 64); err == nil && total > 0 {
					r.size = total
				}
			}
		} else if res.StatusCode != http.StatusOK || r.offset != 0 {
			res.Body.Close()
			return 0, fmt.Errorf("audio request: %s", res.Status)
		} else if res.ContentLength > 0 {
			r.size = res.ContentLength
		}
		r.body = res.Body
	}
	n, err := r.body.Read(p)
	r.offset += int64(n)
	return n, err
}

func (r *httpAudio) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += r.offset
	case io.SeekEnd:
		if r.size <= 0 {
			return 0, errors.New("audio size unavailable")
		}
		offset += r.size
	default:
		return 0, errors.New("invalid audio seek")
	}
	if offset < 0 {
		return 0, errors.New("negative audio offset")
	}
	if offset != r.offset {
		r.Close()
		r.offset = offset
	}
	return offset, nil
}

func (r *httpAudio) Close() error {
	if r.body == nil {
		return nil
	}
	err := r.body.Close()
	r.body = nil
	return err
}
