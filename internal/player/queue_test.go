package player

import (
	"slices"
	"testing"
	"time"

	"github.com/HengWh/woodwind-music/internal/music"
)

func TestEditQueuePreservesCurrentAndResolvesNextInBothOrders(t *testing.T) {
	for _, mode := range []PlaybackMode{ModeListLoop, ModeShuffle} {
		p := New(func(func()) {})
		p.Cue([]music.Track{{ID: "before"}, {ID: "current"}, {ID: "after"}})
		p.at = 1
		p.track = &music.Track{ID: "current"}
		p.Hold(time.Second)
		p.SetPlaybackMode(mode)
		p.PlayNext([]music.Track{{ID: "first"}, {ID: "second"}})
		next, ok := p.upNext()
		if !ok || next.ID != "first" || p.Current().ID != "current" {
			t.Fatalf("mode %d: current=%v next=%v", mode, p.Current(), next)
		}
		p.MoveQueueTrack(p.at+2, p.at+1)
		p.RemoveQueueTrack(p.at + 2)
		next, ok = p.upNext()
		if !ok || next.ID != "second" || p.Current().ID != "current" || p.Position() != time.Second || !p.Playing() {
			t.Fatalf("mode %d: current=%v next=%v position=%v", mode, p.Current(), next, p.Position())
		}
		ordered := p.OrderedQueue()
		p.MoveQueueTrack(p.at, len(ordered)-1)
		if p.Current().ID != "current" || p.OrderedQueue()[len(ordered)-1].ID != "current" {
			t.Fatal("moving the playing entry changed the current track")
		}
		p.RemoveQueueTrack(0)
		if p.order[p.at] < 0 || p.queue[p.order[p.at]].ID != "current" {
			t.Fatal("removing before the current entry lost the playhead")
		}
	}
}

func TestRemoveCurrentQueueTrackKeepsPausedAndClearsLast(t *testing.T) {
	p, out, ch := newNativeTest()
	p.Restore(Session{Queue: []music.Track{{ID: "one"}, {ID: "two"}}, Order: []int{0, 1}, Position: 8000})
	nativeUntil(t, ch, func() bool { return out.source != "" })
	p.RemoveQueueTrack(0)
	if p.Current().ID != "two" || p.Playing() || p.Position() != 0 {
		t.Fatalf("next song after removing paused entry: %v at %v", p.Current(), p.Position())
	}
	p.RemoveQueueTrack(0)
	if p.Current() != nil || len(p.Queue()) != 0 || p.Playing() || p.Loading() {
		t.Fatal("removing the last entry did not clear playback")
	}
}

func TestSmartShuffleSpreadsSharedArtistAndAlbum(t *testing.T) {
	track := func(id, artist, album string) music.Track {
		return music.Track{ID: id, Source: "local", Artists: []music.Artist{{Name: artist}}, Album: music.Album{ID: album}}
	}
	p := New(func(func()) {})
	p.Cue([]music.Track{
		track("a1", "Artist A", "album-a"), track("a2", "artist  a", "album-a"),
		track("b1", "Artist B", "album-b"), track("b2", "Artist C", "album-b"),
	})
	p.SetPlaybackMode(ModeShuffle)
	for range 20 {
		p.shuffleOrder(0)
		order := slices.Clone(p.order)
		slices.Sort(order)
		if p.order[0] != 0 || !slices.Equal(order, []int{0, 1, 2, 3}) {
			t.Fatalf("shuffle did not cover the queue once: %v", p.order)
		}
		for i, index := range p.order {
			from := p.queue[index]
			to := p.queue[p.order[(i+1)%len(p.order)]]
			if n := shuffleConflicts(trackShuffleCredit(from), trackShuffleCredit(to), sameShuffleAlbum(from, to)); n != 0 {
				t.Fatalf("shuffle needlessly put %s before %s: %v", from.ID, to.ID, p.order)
			}
		}
	}
}

func TestSmartShuffleVisitsEverySongBeforeARepeatedEntry(t *testing.T) {
	p := New(func(func()) {})
	p.Cue([]music.Track{{ID: "one"}, {ID: "one"}, {ID: "two"}, {ID: "two"}, {ID: "three"}})
	for range 20 {
		p.shuffleOrder(0)
		first := map[string]bool{}
		for _, index := range p.order[:3] {
			first[p.queue[index].ID] = true
		}
		if len(first) != 3 {
			t.Fatalf("shuffle repeated a song before visiting every song: %v", p.order)
		}
	}
}

func TestPlayNextReplacesPreparedTransition(t *testing.T) {
	p, _, ch := newNativeTest()
	out := &sequenceFixture{}
	p.Native = out
	p.PlayQueue([]music.Track{{ID: "a"}, {ID: "b"}}, 0)
	nativeUntil(t, ch, func() bool { return out.opens == 1 })
	out.events.Loaded(time.Minute)
	nativeUntil(t, ch, func() bool { return out.preloaded == "file:///music/b.mp3" })
	stale := out.entered
	p.PlayNext([]music.Track{{ID: "c"}})
	stale(4 * time.Second)
	nativeUntil(t, ch, func() bool { return out.preloaded == "file:///music/c.mp3" })
	if p.Current().ID != "a" || out.opens != 1 {
		t.Fatal("editing up next interrupted the current song")
	}
	out.entered(0)
	nativeUntil(t, ch, func() bool { return p.Current().ID == "c" })
	if out.opens != 1 {
		t.Fatal("transition to the inserted song reopened audio")
	}
}
