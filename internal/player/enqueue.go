package player

import (
	"slices"

	"github.com/HengWh/woodwind-music/internal/music"
)

// QueueRevision changes when queue membership or playback order changes.
func (p *Player) QueueRevision() int { return p.queueRev }

// Enqueue appends without replacing or seeking the active queue.
func (p *Player) Enqueue(tracks []music.Track) {
	if p.closed || len(tracks) == 0 {
		return
	}
	if len(p.queue) == 0 {
		p.PlayTrack(tracks, 0)
		return
	}
	for _, t := range tracks {
		p.order = append(p.order, len(p.queue))
		p.queue = append(p.queue, t)
	}
	p.queueEdited()
}

// PlayNext inserts tracks immediately after the current entry in playback order.
func (p *Player) PlayNext(tracks []music.Track) {
	if p.closed || len(tracks) == 0 {
		return
	}
	if len(p.queue) == 0 {
		p.PlayTrack(tracks, 0)
		return
	}
	start := p.at + 1
	index := p.order[p.at] + 1
	inserted := make([]int, len(tracks))
	for i := range inserted {
		inserted[i] = index + i
	}
	for i, entry := range p.order {
		if entry >= index {
			p.order[i] += len(tracks)
		}
	}
	p.queue = slices.Insert(p.queue, index, tracks...)
	p.order = slices.Insert(p.order, start, inserted...)
	if p.awaiting {
		p.queueRev++
		p.load(start)
		return
	}
	p.queueEdited()
}

// MoveQueueTrack moves the entry at from to to, both in playback order.
func (p *Player) MoveQueueTrack(from, to int) {
	if p.closed || from == to || !p.validQueuePosition(from) || !p.validQueuePosition(to) {
		return
	}
	current := p.order[p.at]
	moved := p.order[from]
	p.order = slices.Insert(slices.Delete(p.order, from, from+1), to, moved)
	p.at = slices.Index(p.order, current)
	if !p.shuffle {
		queue := p.OrderedQueue()
		for i := range p.order {
			p.order[i] = i
		}
		p.queue = queue
	}
	p.queueEdited()
}

// RemoveQueueTrack removes the entry at a position in playback order. Removing
// the current entry takes the next one's place, preserving play or pause.
func (p *Player) RemoveQueueTrack(at int) {
	if p.closed || !p.validQueuePosition(at) {
		return
	}
	if len(p.order) == 1 {
		p.Clear()
		return
	}
	index := p.order[at]
	p.order = slices.Delete(p.order, at, at+1)
	p.queue = slices.Delete(p.queue, index, index+1)
	for i, entry := range p.order {
		if entry > index {
			p.order[i]--
		}
	}
	if at == p.at {
		p.queueRev++
		if at == len(p.order) {
			at = 0
		}
		p.loadSkipping(at, 0, stay, p.playing, 0, false)
		return
	}
	if at < p.at {
		p.at--
	}
	p.queueEdited()
}

func (p *Player) validQueuePosition(at int) bool { return at >= 0 && at < len(p.order) }

// OrderedQueue snapshots the entries in their displayed playback order.
func (p *Player) OrderedQueue() []music.Track {
	tracks := make([]music.Track, len(p.order))
	for at, index := range p.order {
		tracks[at] = p.queue[index]
	}
	return tracks
}

func (p *Player) queueEdited() {
	p.queueRev++
	p.updateRemoteQueue()
	if p.Ready() {
		p.getAhead(p.quality())
	}
	p.sync()
}
