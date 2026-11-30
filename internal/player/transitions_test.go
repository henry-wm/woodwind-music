package player

import (
	"testing"
	"time"

	"github.com/HengWh/woodwind-music/internal/music"
)

type sequenceFixture struct {
	nativeOutput
	preloaded  string
	overlap    time.Duration
	entered    func(time.Duration)
	nextEvents NativeEvents
	opens      int
}

func (s *sequenceFixture) OpenStream(st music.Stream, _, at time.Duration, paused bool, e NativeEvents) {
	s.opens++
	s.seek = at
	s.Open(st.URL, paused, e)
}

func (s *sequenceFixture) CanQueue() bool            { return true }
func (s *sequenceFixture) SetLevels(_, _, _ float64) {}

func (s *sequenceFixture) QueueStream(st music.Stream, _, fade time.Duration, e NativeEvents, entered func(time.Duration)) bool {
	s.preloaded, s.overlap, s.entered, s.nextEvents = st.URL, fade, entered, e
	return true
}

func (s *sequenceFixture) CancelQueued() { s.preloaded, s.entered = "", nil }

func TestSequencePromotesWithoutReopeningAndDiscardsObsoleteCallbacks(t *testing.T) {
	p, _, ch := newNativeTest()
	out := &sequenceFixture{}
	p.Native = out
	p.Crossfade = func() time.Duration { return 4 * time.Second }
	p.PlayQueue([]music.Track{{ID: "a"}, {ID: "b"}, {ID: "c"}}, 0)
	nativeUntil(t, ch, func() bool { return out.opens == 1 })
	first := out.events
	first.Loaded(time.Minute)
	nativeUntil(t, ch, func() bool { return out.entered != nil })
	if p.Current().ID != "a" || out.overlap != 4*time.Second || out.preloaded != "file:///music/b.mp3" {
		t.Fatalf("prepared track changed current playback: %v, %v, %q", p.Current(), out.overlap, out.preloaded)
	}
	stale := out.entered
	p.SetPlaybackMode(ModeSingleLoop)
	stale(4 * time.Second)
	(<-ch)()
	if p.Current().ID != "a" || out.preloaded != "" {
		t.Fatalf("obsolete callback changed track: %v", p.Current())
	}
	p.SetPlaybackMode(ModeListLoop)
	nativeUntil(t, ch, func() bool { return out.entered != nil })
	out.entered(4 * time.Second)
	nativeUntil(t, ch, func() bool { return p.Current().ID == "b" })
	if p.Position() != 4*time.Second || out.opens != 1 || p.Loading() {
		t.Fatalf("transition reopened or lost its position: opens %d, position %v, loading %v", out.opens, p.Position(), p.Loading())
	}
	first.Ended()
	nativeUntil(t, ch, func() bool { return out.preloaded == "file:///music/c.mp3" })
	if p.Current().ID != "b" {
		t.Fatal("old end event skipped the promoted track")
	}
}

func TestAlbumSegueKeepsNumberedAlbumCutsGapless(t *testing.T) {
	album := music.Album{ID: "album"}
	a := music.Track{ID: "a", Album: album, DiscNumber: 1, TrackNumber: 3}
	b := music.Track{ID: "b", Album: album, DiscNumber: 1, TrackNumber: 4}
	if !albumSegue(a, b) {
		t.Fatal("adjacent album tracks should retain their original transition")
	}
	b.TrackNumber = 7
	if albumSegue(a, b) {
		t.Fatal("tracks separated on an album should allow crossfade")
	}
	b.DiscNumber, b.TrackNumber = 2, 1
	if !albumSegue(a, b) {
		t.Fatal("consecutive discs can retain their original transition")
	}
}
