package app

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/audio"
	"github.com/nsgo-dev/nsgo/audio/sequence"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/HengWh/woodwind-music/internal/player"
)

func TestOpenSequenceSourceFixtures(t *testing.T) {
	fixtures := []struct {
		path string
		typ  string
	}{
		{"../../testdata/tone.mp3", "mp3"},
		{"../player/testdata/seek.mp3", "mp3"},
		{"../player/testdata/seek.flac", "flac"},
		{"../player/testdata/seek.ogg", "ogg"},
		{"../player/testdata/seek.aac", "aac"},
		{"../player/testdata/seek-aac.m4a", "m4a"},
	}
	for _, fx := range fixtures {
		t.Run(filepath.Base(fx.path), func(t *testing.T) {
			abs, err := filepath.Abs(fx.path)
			if err != nil {
				t.Fatal(err)
			}
			src, err := openSequenceSource(context.Background(), music.Stream{URL: music.FileURL(abs), Type: fx.typ}, pcmRate)
			if err != nil {
				t.Fatalf("openSequenceSource: %v", err)
			}
			tr, err := sequence.Prepare(context.Background(), src, 0)
			if err != nil {
				t.Fatalf("Prepare: %v", err)
			}
			defer tr.Close()
			var mixer sequence.Mixer
			mixer.Set(tr, nil, 0)
			buf := make([]float32, 1024*2)
			var frames int64
			for i := 0; i < 5000; i++ {
				n := mixer.Render(buf)
				frames += int64(n)
				if tr.EndFrame() > 0 {
					break
				}
				if n == 0 {
					time.Sleep(time.Millisecond)
				}
			}
			if tr.Err() != nil {
				t.Errorf("unexpected track err: %v", tr.Err())
			}
			if tr.EndFrame() == 0 {
				t.Errorf("EndFrame stayed 0 (frames=%d src.Frames=%d)", frames, src.Frames)
			}
		})
	}
}

type fakePCMSink struct {
	mu      sync.Mutex
	render  func([]float32) int
	running bool
	frames  int64
}

func (s *fakePCMSink) Start() error {
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
	return nil
}

func (s *fakePCMSink) Pause() {
	s.mu.Lock()
	s.running = false
	s.mu.Unlock()
}

func (s *fakePCMSink) Close() { s.Pause() }

func (s *fakePCMSink) Position() (int64, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.frames, time.Now()
}

func (s *fakePCMSink) pull(frames int) int {
	s.mu.Lock()
	running := s.running
	render := s.render
	s.mu.Unlock()
	if !running || render == nil {
		return 0
	}
	buf := make([]float32, frames*2)
	produced := render(buf)
	s.mu.Lock()
	s.frames += int64(frames)
	s.mu.Unlock()
	return produced
}

// WaitUntil advances the virtual clock while the decoder runs in real time.
// Pump an output buffer at each step, including paths that fail before opening a sink.
func pumpPCMUntil(ui *nsgotest.App, sink func() *fakePCMSink, done func() bool) {
	ui.WaitUntil(10*time.Second, func() bool {
		if done() {
			return true
		}
		if s := sink(); s != nil {
			s.pull(1024)
		}
		return false
	})
}

type fakePCMReader struct {
	remaining int64
	tailErr   error
}

func (r *fakePCMReader) ReadFrames(out []float32) (int, error) {
	if r.remaining <= 0 {
		if r.tailErr != nil {
			return 0, r.tailErr
		}
		return 0, io.EOF
	}
	n := min(int64(len(out)/2), r.remaining)
	for i := range n {
		out[2*i] = 0.25
		out[2*i+1] = 0.25
	}
	r.remaining -= n
	if r.remaining == 0 {
		if r.tailErr != nil {
			return int(n), r.tailErr
		}
		return int(n), io.EOF
	}
	return int(n), nil
}

func (r *fakePCMReader) Close() error { return nil }

type stubLegacyOutput struct {
	opened   int
	openedAt time.Duration
	seeks    []time.Duration
	paused   bool
	events   player.NativeEvents
	duration time.Duration
}

func (l *stubLegacyOutput) Open(_ string, paused bool, events player.NativeEvents) {
	l.OpenFallbackStream(music.Stream{}, 0, paused, events)
}

func (l *stubLegacyOutput) OpenFallbackStream(_ music.Stream, at time.Duration, paused bool, events player.NativeEvents) {
	l.opened++
	l.openedAt = at
	l.paused = paused
	l.events = events
	if l.duration > 0 && events.Loaded != nil {
		events.Loaded(l.duration)
	}
}

func (l *stubLegacyOutput) SetPaused(p bool)     { l.paused = p }
func (l *stubLegacyOutput) SetVolume(float64)    {}
func (l *stubLegacyOutput) SetSpeed(float64)     {}
func (l *stubLegacyOutput) Seek(d time.Duration) { l.seeks = append(l.seeks, d) }
func (l *stubLegacyOutput) Close()               {}

func TestSequenceOutputShortTailEOFFinishesWithoutFallback(t *testing.T) {
	var out *sequenceOutput
	var sink *fakePCMSink
	legacy := &stubLegacyOutput{}

	ui := nsgotest.StartApp(t, func(cx *core.Scope) {
		out = newSequenceOutput(cx, legacy)
		out.openSinkFn = func(cfg audio.OutputConfig) (pcmSink, error) {
			sink = &fakePCMSink{render: cfg.Render}
			return sink, nil
		}
		// Declared 2.0s (96000 frames), actual audio is 1.95s (93600 frames):
		// sequence.Track reports io.ErrUnexpectedEOF during the last 0.68s lookahead.
		out.openSrcFn = func(_ context.Context, _ music.Stream, _ int) (sequence.Source, error) {
			return sequence.Source{
				Frames: 2 * pcmRate,
				Open: func(_ context.Context, start int64) (sequence.Reader, error) {
					return &fakePCMReader{remaining: max(0, int64(1.95*pcmRate)-start), tailErr: io.EOF}, nil
				},
			}, nil
		}
		cx.SetMainView(func(*core.Scope) core.Node { return core.View{} })
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Audio: true}))

	var loaded time.Duration
	var ended int
	ui.Post(func() {
		out.OpenStream(music.Stream{URL: "file:///short-tail.mp3", Type: "mp3"}, 2*time.Second, 0, false, player.NativeEvents{
			Loaded:   func(d time.Duration) { loaded = d },
			Progress: func(time.Duration, time.Duration) {},
			Buffer:   func(bool) {},
			Ended:    func() { ended++ },
			Error:    func(err error) { t.Error(err) },
		})
	})

	// Wait for preparation and sink start.
	ui.WaitUntil(3*time.Second, func() bool { return sink != nil })
	if loaded != 2*time.Second {
		t.Fatalf("track did not start: sink=%v loaded=%v", sink, loaded)
	}

	// Pull audio past the declared 2.0s boundary so the short tail drains naturally.
	pumpPCMUntil(ui, func() *fakePCMSink { return sink }, func() bool { return ended > 0 })

	if ended != 1 {
		t.Fatalf("ended=%d, want 1 (legacy.opened=%d)", ended, legacy.opened)
	}
	if legacy.opened != 0 {
		t.Fatalf("short-tail EOF spuriously triggered fallback %d times", legacy.opened)
	}
}

func TestSequenceOutputShortTailEOFPromotesQueuedTrackGaplessly(t *testing.T) {
	var out *sequenceOutput
	var sink *fakePCMSink
	legacy := &stubLegacyOutput{}

	ui := nsgotest.StartApp(t, func(cx *core.Scope) {
		out = newSequenceOutput(cx, legacy)
		out.openSinkFn = func(cfg audio.OutputConfig) (pcmSink, error) {
			sink = &fakePCMSink{render: cfg.Render}
			return sink, nil
		}
		out.openSrcFn = func(_ context.Context, st music.Stream, _ int) (sequence.Source, error) {
			actual := int64(2 * pcmRate)
			if st.URL == "file:///a.mp3" {
				actual = int64(1.95 * pcmRate)
			}
			return sequence.Source{
				Frames: 2 * pcmRate,
				Open: func(_ context.Context, start int64) (sequence.Reader, error) {
					return &fakePCMReader{remaining: max(0, actual-start), tailErr: io.EOF}, nil
				},
			}, nil
		}
		cx.SetMainView(func(*core.Scope) core.Node { return core.View{} })
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Audio: true}))

	var firstEnded, nextEntered int
	ui.Post(func() {
		out.OpenStream(music.Stream{URL: "file:///a.mp3", Type: "mp3"}, 2*time.Second, 0, false, player.NativeEvents{
			Loaded:   func(time.Duration) {},
			Progress: func(time.Duration, time.Duration) {},
			Buffer:   func(bool) {},
			Ended:    func() { firstEnded++ },
			Error:    func(err error) { t.Error(err) },
		})
	})

	ui.WaitUntil(3*time.Second, func() bool { return sink != nil && out.CanQueue() })

	ui.Post(func() {
		ok := out.QueueStream(music.Stream{URL: "file:///b.mp3", Type: "mp3"}, 2*time.Second, 0, player.NativeEvents{
			Loaded:   func(time.Duration) {},
			Progress: func(time.Duration, time.Duration) {},
			Buffer:   func(bool) {},
			Ended:    func() {},
			Error:    func(err error) { t.Error(err) },
		}, func(time.Duration) { nextEntered++ })
		if !ok {
			t.Error("QueueStream returned false")
		}
	})

	// Allow queued track to prepare before track A finishes.
	ui.WaitUntil(3*time.Second, func() bool {
		return out.queued != nil && out.queued.ready.Load()
	})

	pumpPCMUntil(ui, func() *fakePCMSink { return sink }, func() bool { return nextEntered > 0 })

	if nextEntered != 1 || firstEnded != 0 || legacy.opened != 0 {
		t.Fatalf("got nextEntered=%d firstEnded=%d legacy.opened=%d, want 1/0/0", nextEntered, firstEnded, legacy.opened)
	}
}

func TestSequenceOutputMidTrackErrorFallsBackWithoutJumpingToQueued(t *testing.T) {
	var out *sequenceOutput
	var sink *fakePCMSink
	legacy := &stubLegacyOutput{duration: 10 * time.Second}

	ui := nsgotest.StartApp(t, func(cx *core.Scope) {
		out = newSequenceOutput(cx, legacy)
		out.openSinkFn = func(cfg audio.OutputConfig) (pcmSink, error) {
			sink = &fakePCMSink{render: cfg.Render}
			return sink, nil
		}
		out.openSrcFn = func(_ context.Context, st music.Stream, _ int) (sequence.Source, error) {
			if st.URL == "file:///mid-err.mp3" {
				// Declared 10s, truncates at 1s (far from tail).
				return sequence.Source{
					Frames: 10 * pcmRate,
					Open: func(_ context.Context, _ int64) (sequence.Reader, error) {
						return &fakePCMReader{remaining: pcmRate, tailErr: errors.New("corrupt frame")}, nil
					},
				}, nil
			}
			return sequence.Source{
				Frames: 2 * pcmRate,
				Open: func(_ context.Context, _ int64) (sequence.Reader, error) {
					return &fakePCMReader{remaining: 2 * pcmRate}, nil
				},
			}, nil
		}
		cx.SetMainView(func(*core.Scope) core.Node { return core.View{} })
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Audio: true}))

	var nextEntered, ended int
	ui.Post(func() {
		out.OpenStream(music.Stream{URL: "file:///mid-err.mp3", Type: "mp3"}, 10*time.Second, 0, false, player.NativeEvents{
			Loaded:   func(time.Duration) {},
			Progress: func(time.Duration, time.Duration) {},
			Buffer:   func(bool) {},
			Ended:    func() { ended++ },
			Error:    func(err error) { t.Error(err) },
		})
	})

	ui.WaitUntil(3*time.Second, func() bool { return sink != nil && out.CanQueue() })
	ui.Post(func() {
		out.QueueStream(music.Stream{URL: "file:///next.mp3", Type: "mp3"}, 2*time.Second, 0, player.NativeEvents{
			Loaded:   func(time.Duration) {},
			Progress: func(time.Duration, time.Duration) {},
			Buffer:   func(bool) {},
			Ended:    func() {},
			Error:    func(err error) { t.Error(err) },
		}, func(time.Duration) { nextEntered++ })
	})

	pumpPCMUntil(ui, func() *fakePCMSink { return sink }, func() bool { return legacy.opened > 0 })

	if legacy.opened != 1 || nextEntered != 0 || ended != 0 {
		t.Fatalf("got legacy.opened=%d nextEntered=%d ended=%d, want 1/0/0", legacy.opened, nextEntered, ended)
	}
	if legacy.openedAt < 900*time.Millisecond || legacy.openedAt > 1100*time.Millisecond {
		t.Fatalf("fallback opened at %v, want ~1s", legacy.openedAt)
	}
}

func TestSequenceOutputFallbackAtEndCompletesInsteadOfStalling(t *testing.T) {
	var out *sequenceOutput
	var sink *fakePCMSink
	// Legacy reports actual duration 5s while sequence metadata claimed 10s,
	// so fallback at ~5s lands at the end of legacy's duration.
	legacy := &stubLegacyOutput{duration: 5 * time.Second}

	ui := nsgotest.StartApp(t, func(cx *core.Scope) {
		out = newSequenceOutput(cx, legacy)
		out.openSinkFn = func(cfg audio.OutputConfig) (pcmSink, error) {
			sink = &fakePCMSink{render: cfg.Render}
			return sink, nil
		}
		out.openSrcFn = func(_ context.Context, _ music.Stream, _ int) (sequence.Source, error) {
			return sequence.Source{
				Frames: 10 * pcmRate,
				Open: func(_ context.Context, _ int64) (sequence.Reader, error) {
					return &fakePCMReader{remaining: 5 * pcmRate, tailErr: io.EOF}, nil
				},
			}, nil
		}
		cx.SetMainView(func(*core.Scope) core.Node { return core.View{} })
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Audio: true}))

	var ended int
	ui.Post(func() {
		out.OpenStream(music.Stream{URL: "file:///bogus-header.mp3", Type: "mp3"}, 10*time.Second, 0, false, player.NativeEvents{
			Loaded:   func(time.Duration) {},
			Progress: func(time.Duration, time.Duration) {},
			Buffer:   func(bool) {},
			Ended:    func() { ended++ },
			Error:    func(err error) { t.Error(err) },
		})
	})

	ui.WaitUntil(3*time.Second, func() bool { return sink != nil })
	pumpPCMUntil(ui, func() *fakePCMSink { return sink }, func() bool { return ended > 0 })

	if legacy.opened != 1 || ended != 1 {
		t.Fatalf("got legacy.opened=%d ended=%d, want 1/1", legacy.opened, ended)
	}
}

func TestSequenceOutputZeroFrameDecodeErrorFallsBack(t *testing.T) {
	var out *sequenceOutput
	var sink *fakePCMSink
	legacy := &stubLegacyOutput{duration: 30 * time.Second}

	ui := nsgotest.StartApp(t, func(cx *core.Scope) {
		out = newSequenceOutput(cx, legacy)
		out.openSinkFn = func(cfg audio.OutputConfig) (pcmSink, error) {
			sink = &fakePCMSink{render: cfg.Render}
			return sink, nil
		}
		out.openSrcFn = func(_ context.Context, _ music.Stream, _ int) (sequence.Source, error) {
			return sequence.Source{
				Frames: 30 * pcmRate,
				Open: func(_ context.Context, _ int64) (sequence.Reader, error) {
					return &fakePCMReader{remaining: 0, tailErr: io.ErrUnexpectedEOF}, nil
				},
			}, nil
		}
		cx.SetMainView(func(*core.Scope) core.Node { return core.View{} })
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Audio: true}))

	ui.Post(func() {
		out.OpenStream(music.Stream{URL: "file:///empty.mp3", Type: "mp3"}, 30*time.Second, 0, false, player.NativeEvents{
			Loaded:   func(time.Duration) {},
			Progress: func(time.Duration, time.Duration) {},
			Buffer:   func(bool) {},
			Ended:    func() {},
			Error:    func(err error) { t.Error(err) },
		})
	})

	pumpPCMUntil(ui, func() *fakePCMSink { return sink }, func() bool { return legacy.opened > 0 })
	if legacy.opened != 1 {
		t.Fatalf("zero-frame decode error did not trigger fallback: legacy.opened=%d", legacy.opened)
	}
}

func TestAudioOutputUnexpectedPauseNearEndFiresEnded(t *testing.T) {
	const source = "file:///music/end-pause.m4a"
	var out *audioOutput
	ui := nsgotest.StartApp(t, func(cx *core.Scope) {
		out = newAudioOutput(cx)
		cx.SetMainView(func(*core.Scope) core.Node { return core.View{} })
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Audio: true}))
	ui.AudioDurations = map[string]time.Duration{source: time.Minute}

	var ended, interrupted int
	ui.Post(func() {
		out.OpenFallbackStream(music.Stream{URL: source}, 0, false, player.NativeEvents{
			Loaded:      func(time.Duration) {},
			Progress:    func(time.Duration, time.Duration) {},
			Buffer:      func(bool) {},
			Interrupted: func() { interrupted++ },
			Ended:       func() { ended++ },
			Error:       func(err error) { t.Error(err) },
		})
	})
	ui.Settle()

	// Advance into the final 300ms and simulate AVPlayer pausing at end without AudioEnded.
	ui.Advance(59*time.Second + 700*time.Millisecond)
	ui.Post(func() { out.current.Pause() })
	ui.Settle()

	if ended != 1 || interrupted != 0 {
		t.Fatalf("unexpected pause near end: ended=%d interrupted=%d, want 1/0", ended, interrupted)
	}
}

func TestAudioOutputUnexpectedPauseMidTrackFiresInterrupted(t *testing.T) {
	const source = "file:///music/mid-pause.m4a"
	var out *audioOutput
	ui := nsgotest.StartApp(t, func(cx *core.Scope) {
		out = newAudioOutput(cx)
		cx.SetMainView(func(*core.Scope) core.Node { return core.View{} })
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Audio: true}))
	ui.AudioDurations = map[string]time.Duration{source: time.Minute}

	var ended, interrupted int
	ui.Post(func() {
		out.OpenFallbackStream(music.Stream{URL: source}, 0, false, player.NativeEvents{
			Loaded:      func(time.Duration) {},
			Progress:    func(time.Duration, time.Duration) {},
			Buffer:      func(bool) {},
			Interrupted: func() { interrupted++ },
			Ended:       func() { ended++ },
			Error:       func(err error) { t.Error(err) },
		})
	})
	ui.Settle()

	ui.Advance(20 * time.Second)
	ui.Post(func() { out.current.Pause() })
	ui.Settle()

	if interrupted != 1 || ended != 0 {
		t.Fatalf("unexpected pause mid-track: interrupted=%d ended=%d, want 1/0", interrupted, ended)
	}
}

func TestSequenceOutputTimeStretchesAtOutputRateAndQueuesNextAtNormalSpeed(t *testing.T) {
	var out *sequenceOutput
	var sink *fakePCMSink
	legacy := &stubLegacyOutput{}
	var requestedRates []int
	var mu sync.Mutex

	ui := nsgotest.StartApp(t, func(cx *core.Scope) {
		out = newSequenceOutput(cx, legacy)
		out.openSinkFn = func(cfg audio.OutputConfig) (pcmSink, error) {
			sink = &fakePCMSink{render: cfg.Render}
			return sink, nil
		}
		out.openSrcFn = func(_ context.Context, _ music.Stream, rate int) (sequence.Source, error) {
			mu.Lock()
			requestedRates = append(requestedRates, rate)
			mu.Unlock()
			return sequence.Source{
				Frames: 2 * pcmRate,
				Open: func(_ context.Context, start int64) (sequence.Reader, error) {
					return &fakePCMReader{remaining: max(0, 2*pcmRate-start), tailErr: io.EOF}, nil
				},
			}, nil
		}
		cx.SetMainView(func(*core.Scope) core.Node { return core.View{} })
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Audio: true}))

	var loadedDur time.Duration
	var nextEntered int
	ui.Post(func() {
		out.SetSpeed(2)
		out.OpenStream(music.Stream{URL: "file:///a.mp3", Type: "mp3"}, 2*time.Second, 0, false, player.NativeEvents{
			Loaded:   func(d time.Duration) { loadedDur = d },
			Progress: func(time.Duration, time.Duration) {},
			Buffer:   func(bool) {},
			Ended:    func() {},
			Error:    func(err error) { t.Error(err) },
		})
	})

	ui.WaitUntil(3*time.Second, func() bool { return sink != nil && out.CanQueue() })
	if loadedDur != 2*time.Second {
		t.Fatalf("loaded duration=%v, want 2s", loadedDur)
	}

	ui.Post(func() {
		ok := out.QueueStream(music.Stream{URL: "file:///b.mp3", Type: "mp3"}, 2*time.Second, 0, player.NativeEvents{
			Loaded:   func(time.Duration) {},
			Progress: func(time.Duration, time.Duration) {},
			Buffer:   func(bool) {},
			Ended:    func() {},
			Error:    func(err error) { t.Error(err) },
		}, func(time.Duration) { nextEntered++ })
		if !ok {
			t.Error("QueueStream returned false")
		}
	})

	ui.WaitUntil(3*time.Second, func() bool {
		return out.queued != nil && out.queued.ready.Load()
	})
	if out.queued.speed != 1 {
		t.Fatalf("queued track speed=%v, want 1", out.queued.speed)
	}

	// Track A is 2s at 2x speed, so it finishes in ~1s of output frames (48000 frames)
	// and promotes Track B at 1x speed.
	pumpPCMUntil(ui, func() *fakePCMSink { return sink }, func() bool { return nextEntered > 0 })
	framesBeforeB, _ := sink.Position()
	if framesBeforeB < 40000 || framesBeforeB > 60000 {
		t.Fatalf("2s track at 2x promoted next after %d output frames, want ~48000", framesBeforeB)
	}
	if out.speed != 1 {
		t.Fatalf("output speed after promotion=%v, want 1", out.speed)
	}
	if legacy.opened != 0 {
		t.Fatalf("unexpected fallback: legacy.opened=%d", legacy.opened)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, r := range requestedRates {
		if r != pcmRate {
			t.Fatalf("openSrcFn called with rate %d, want fixed %d", r, pcmRate)
		}
	}
}
