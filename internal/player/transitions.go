package player

import (
	"context"
	"time"

	"github.com/HengWh/woodwind-music/internal/music"
)

// SequenceOutput keeps a continuous output across prepared tracks. It calls
// entered once the boundary has reached the audio device.
type SequenceOutput interface {
	NativeOutput
	OpenStream(music.Stream, time.Duration, time.Duration, bool, NativeEvents)
	CanQueue() bool
	QueueStream(music.Stream, time.Duration, time.Duration, NativeEvents, func(time.Duration)) bool
	CancelQueued()
	SetLevels(volume, current, next float64)
}

type preparedNative struct {
	track   music.Track
	index   int
	quality string
	native  *nativePlayback
	info    *music.Stream
}

func (p *Player) quality() string {
	if p.Quality != nil {
		return p.Quality()
	}
	return music.Qualities[len(music.Qualities)/2]
}

func (p *Player) normalization(info *music.Stream) float64 {
	if p.ReplayGain == nil {
		return 1
	}
	return replayGain(info, p.ReplayGain())
}

func (p *Player) RefreshTransitions() {
	p.cancelPrepared()
	p.prepareNext()
}

func (p *Player) cancelPrepared() {
	if p.prepared == nil {
		return
	}
	n := p.prepared.native
	p.prepared = nil
	if output, ok := p.Native.(SequenceOutput); ok {
		output.CancelQueued()
	}
	n.release()
}

func (p *Player) nextIndex() (int, bool) {
	if p.at < 0 || p.at >= len(p.order) || p.repeat == RepeatOne {
		return 0, false
	}
	at := p.at + 1
	if at >= len(p.order) {
		if p.repeat != RepeatAll || p.feed != nil {
			return 0, false
		}
		at = 0
	}
	return at, at != p.at
}

func (p *Player) prepareNext() {
	output, supported := p.Native.(SequenceOutput)
	at, ok := p.nextIndex()
	if !supported || !ok || p.native == nil || !p.native.ready || p.native.ended || !output.CanQueue() {
		p.cancelPrepared()
		return
	}
	index := p.order[at]
	t := p.queue[index]
	src := p.sourceOf(&t)
	quality := p.quality()
	if a := p.prepared; a != nil && a.index == index && a.track.ID == t.ID && a.track.Source == t.Source &&
		a.track.StoredID == t.StoredID && a.track.LocalOnly == t.LocalOnly && a.quality == quality {
		return
	}
	p.cancelPrepared()
	if !p.playing || p.isRemote(t, src) {
		return
	}
	n := &nativePlayback{handle: p.takeAhead(t, quality)}
	n.ctx, n.cancel = context.WithCancel(context.Background())
	next := &preparedNative{track: t, index: index, quality: quality, native: n}
	p.prepared = next
	pre, store := n.handle, p.Library
	go func() {
		info, err := n.resolve(store, src, t, quality, pre)
		p.post(func() {
			if p.prepared != next {
				n.release()
				return
			}
			if err != nil {
				n.release()
				return
			}
			next.info = info
			p.applyGain()
			if !output.QueueStream(*info, t.Length(), p.overlap(t, index),
				p.nativeEvents(n, t, 0, forward, quality),
				func(pos time.Duration) { p.post(func() { p.promote(next, pos) }) }) {
				n.release()
			}
		})
	}()
}

func (p *Player) overlap(next music.Track, index int) time.Duration {
	if p.Crossfade == nil {
		return 0
	}
	if !p.shuffle && p.track != nil && p.order[p.at]+1 == index && albumSegue(*p.track, next) {
		return 0
	}
	return min(12*time.Second, max(0, p.Crossfade()))
}

func albumSegue(a, b music.Track) bool {
	if a.ID == b.ID || a.Source != b.Source || a.Album.ID == "" || a.Album.ID != b.Album.ID {
		return false
	}
	if a.TrackNumber <= 0 || b.TrackNumber <= 0 {
		// Some plugin album queues lack numbered tracks.
		return true
	}
	ad, bd := max(a.DiscNumber, 1), max(b.DiscNumber, 1)
	return ad == bd && b.TrackNumber == a.TrackNumber+1 || bd == ad+1 && b.TrackNumber == 1
}

func (p *Player) promote(next *preparedNative, pos time.Duration) {
	if p.closed || p.prepared != next {
		return
	}
	at, ok := p.nextIndex()
	if !ok || p.order[at] != next.index {
		p.cancelPrepared()
		return
	}
	if at == 0 && p.at == len(p.order)-1 {
		p.restartShuffleRound()
	}
	previous := p.native
	p.prepared = nil
	p.native, p.info = next.native, next.info
	p.native.position, p.native.duration, p.native.ready = pos, next.track.Length(), true
	previous.release()
	t := next.track
	if p.Library != nil {
		if r, ok := p.Library.Get(t); ok && len(r.Variants) > 0 {
			local := p.Library.Track(r)
			local.LocalOnly = t.LocalOnly
			t = local
			p.queue[next.index] = t
		}
	}
	p.beginTrack(t, p.sourceOf(&t), at, p.playing, 0, false)
	p.loading = false
	p.recordPlaybackStart()
	p.record()
	p.getAhead(next.quality)
	p.applyGain()
	p.sync()
}
