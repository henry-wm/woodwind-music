package player

import (
	"math"
	"testing"
	"time"

	"github.com/HengWh/woodwind-music/internal/music"
)

func TestPlaybackSpeedResetsOnTrackSwitchAndRestart(t *testing.T) {
	p, output, ch := newNativeTest()
	t.Cleanup(p.Close)
	output.autoLoad = true
	p.PlayQueue([]music.Track{{ID: "one"}, {ID: "two"}}, 0)
	nativeUntil(t, ch, p.Ready)
	p.SetSpeed(1.5)
	if p.Speed() != 1.5 || output.speed != 1.5 {
		t.Fatal("loaded output lost its playback rate")
	}
	p.Next()
	nativeUntil(t, ch, p.Ready)
	if p.Speed() != 1 || output.speed != 1 {
		t.Fatalf("track change did not reset speed: player=%v output=%v", p.Speed(), output.speed)
	}
	p.TogglePlay()
	p.Seek(time.Second)
	p.SetSpeed(0.75)
	session, ok := p.Session()
	if !ok || session.Speed != 0 || session.Position != 1000 {
		t.Fatalf("session should not persist speed: %+v", session)
	}
	// Restoring any session (even legacy ones with Speed set) resets speed to 1x.
	session.Speed = 0.75
	p.Restore(session)
	nativeUntil(t, ch, p.Ready)
	if p.Speed() != 1 || output.speed != 1 || !output.paused || p.Playing() || p.Position() != time.Second {
		t.Fatalf("restore should reset speed while preserving pause and position: speed=%v out=%v paused=%t pos=%v",
			p.Speed(), output.speed, output.paused, p.Position())
	}
}

func TestPlaybackSpeedSingleRepeatKeepsSpeedUntilManualSwitch(t *testing.T) {
	p, out, ch := newNativeTest()
	t.Cleanup(p.Close)
	p.PlayQueue([]music.Track{{ID: "one"}, {ID: "two"}}, 0)
	nativeUntil(t, ch, func() bool { return out.source != "" })
	out.events.Loaded(time.Minute)
	nativeUntil(t, ch, p.Ready)
	p.TogglePlay()
	p.Seek(12 * time.Second)
	p.SetSpeed(0.5)
	if out.speed != 0.5 || !out.paused || p.Position() != 12*time.Second {
		t.Fatal("native rate change altered pause or position")
	}
	p.TogglePlay()
	p.SetPlaybackMode(ModeSingleLoop)
	before := p.native
	out.events.Ended()
	nativeUntil(t, ch, func() bool { return p.native != before && out.source != "" })
	if p.Speed() != 0.5 || out.speed != 0.5 || out.paused {
		t.Fatalf("single repeat did not retain speed: player=%v out=%v paused=%t", p.Speed(), out.speed, out.paused)
	}
	// Manually switching tracks still resets speed even while in single loop mode.
	before = p.native
	p.Next()
	nativeUntil(t, ch, func() bool { return p.native != before && out.source != "" })
	if p.Speed() != 1 || out.speed != 1 {
		t.Fatalf("manual Next in single loop did not reset speed: player=%v out=%v", p.Speed(), out.speed)
	}
}

func TestPlaybackSpeedResetsOnSeamlessPromotion(t *testing.T) {
	p, _, ch := newNativeTest()
	t.Cleanup(p.Close)
	out := &sequenceFixture{}
	p.Native = out
	p.PlayQueue([]music.Track{{ID: "a"}, {ID: "b"}}, 0)
	nativeUntil(t, ch, func() bool { return out.opens == 1 })
	out.events.Loaded(time.Minute)
	nativeUntil(t, ch, func() bool { return out.entered != nil })
	p.SetSpeed(1.5)
	nativeUntil(t, ch, func() bool { return out.entered != nil })
	if p.Speed() != 1.5 {
		t.Fatalf("speed=%v, want 1.5", p.Speed())
	}
	out.entered(0)
	nativeUntil(t, ch, func() bool { return p.Current().ID == "b" })
	if p.Speed() != 1 {
		t.Fatalf("seamless transition did not reset speed: got %v, want 1", p.Speed())
	}
}

func TestPlaybackSpeedValidationAndRemote(t *testing.T) {
	p := New(func(fn func()) { fn() })
	t.Cleanup(p.Close)
	if p.Speed() != 1 {
		t.Fatal("default speed")
	}
	out := &nativeOutput{paused: true}
	p.Native = out
	p.Seek(500 * time.Millisecond)
	for _, speed := range Speeds() {
		p.SetSpeed(speed)
		if out.speed != speed || !out.paused || p.Position() != 500*time.Millisecond {
			t.Fatalf("speed %v altered transport", speed)
		}
	}
	for _, speed := range []float64{0, -1, 0.49, 2.01, math.NaN(), math.Inf(1)} {
		p.SetSpeed(speed)
		if p.Speed() != 2 || out.speed != 2 {
			t.Fatalf("accepted invalid speed %v", speed)
		}
	}
	p.Cue([]music.Track{{ID: "remote", Source: "remote"}})
	p.Source = func(string) music.Source { return &remoteFake{} }
	if p.CanSetSpeed() || p.Speed() != 1 {
		t.Fatal("remote advertised local tempo control")
	}
	p.SetSpeed(1.5)
	if p.speed != 2 {
		t.Fatal("remote selection overwrote the local speed preference")
	}
}

func TestPlaybackSpeedLegacySession(t *testing.T) {
	for _, speed := range []float64{0, -1, 3, math.NaN(), math.Inf(1)} {
		p, out, ch := newNativeTest()
		p.Restore(Session{Queue: []music.Track{{ID: "one"}}, Order: []int{0}, Speed: speed})
		nativeUntil(t, ch, func() bool { return out.source != "" })
		if p.Speed() != 1 || out.speed != 1 || !out.paused {
			t.Fatalf("invalid session speed %v was not restored at normal speed", speed)
		}
		p.Close()
	}
}
