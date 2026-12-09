package player

import (
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/HengWh/woodwind-music/internal/music"
)

type shuffleCredit struct {
	artists []string
	album   string
}

func trackShuffleCredit(t music.Track) shuffleCredit {
	credit := shuffleCredit{}
	for _, a := range t.Artists {
		name := shuffleName(a.Name)
		if name == "" && a.ID != "" {
			name = t.Source + "\x00" + a.ID
		}
		if name != "" && !slices.Contains(credit.artists, name) {
			credit.artists = append(credit.artists, name)
		}
	}
	if name := shuffleName(t.Album.Name); name != "" {
		artists := t.Album.Artists
		if len(artists) == 0 {
			artists = t.Artists
		}
		albumArtist := ""
		if len(artists) > 0 {
			albumArtist = shuffleName(artists[0].Name)
		}
		credit.album = name + "\x00" + albumArtist
	}
	return credit
}

func shuffleName(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func shuffleConflicts(a, b shuffleCredit, sameAlbum bool) int {
	score := 0
	if sameAlbum || a.album != "" && a.album == b.album {
		score++
	}
	for _, artist := range a.artists {
		if slices.Contains(b.artists, artist) {
			return score + 1
		}
	}
	return score
}

type shuffleAlbumID struct{ source, id string }

func trackShuffleAlbumID(t music.Track) shuffleAlbumID {
	return shuffleAlbumID{t.Source, t.Album.ID}
}

func sameShuffleAlbum(a, b music.Track) bool {
	return a.Album.ID != "" && trackShuffleAlbumID(a) == trackShuffleAlbumID(b)
}

type shuffleTrackID struct {
	source, id string
	index      int
}

func trackShuffleID(t music.Track, index int) shuffleTrackID {
	if t.ID != "" {
		return shuffleTrackID{source: t.Source, id: t.ID}
	}
	if t.StoredID != "" {
		return shuffleTrackID{source: t.Source, id: t.StoredID, index: -1}
	}
	return shuffleTrackID{index: index}
}

// shuffleOrder builds a randomized permutation, preferring a different artist
// and album at every step. At the end it also considers the loop boundary.
func (p *Player) shuffleOrder(first int) {
	if len(p.order) < 2 {
		return
	}
	pool := slices.Clone(p.order)
	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	if i := slices.Index(pool, first); i > 0 {
		pool[0], pool[i] = pool[i], pool[0]
	}
	credits := make([]shuffleCredit, len(p.queue))
	artistCounts := make(map[string]int)
	albumCounts := make(map[string]int)
	albumIDs := make(map[shuffleAlbumID]int)
	trackIDs := make([]shuffleTrackID, len(p.queue))
	unplayed := make(map[shuffleTrackID]int)
	for i, track := range p.queue {
		credit := trackShuffleCredit(track)
		credits[i] = credit
		for _, artist := range credit.artists {
			artistCounts[artist]++
		}
		albumCounts[credit.album]++
		albumIDs[trackShuffleAlbumID(track)]++
		trackIDs[i] = trackShuffleID(track, i)
		unplayed[trackIDs[i]]++
	}
	heard := make(map[shuffleTrackID]bool)
	remaining := len(unplayed)
	head := pool[0]
	p.order[0] = head
	pool = pool[1:]
	for at := 1; at < len(p.order); at++ {
		prev := p.order[at-1]
		for _, artist := range credits[prev].artists {
			artistCounts[artist]--
		}
		albumCounts[credits[prev].album]--
		albumID := trackShuffleAlbumID(p.queue[prev])
		albumIDs[albumID]--
		// An intentionally repeated queue entry can play again once the
		// other songs in this round have had their turn.
		key := trackIDs[prev]
		unplayed[key]--
		if !heard[key] {
			heard[key] = true
			remaining--
		}
		if unplayed[key] == 0 {
			delete(unplayed, key)
		}
		if remaining == 0 {
			clear(heard)
			remaining = len(unplayed)
		}
		floor := 0
		for _, artist := range credits[prev].artists {
			if artistCounts[artist] == len(pool) {
				floor++
				break
			}
		}
		album := credits[prev].album
		if album != "" && albumCounts[album] == len(pool) || albumID.id != "" && albumIDs[albumID] == len(pool) {
			floor++
		}
		best, bestScore := 0, 15
		for i, candidate := range pool {
			score := shuffleConflicts(credits[prev], credits[candidate], sameShuffleAlbum(p.queue[prev], p.queue[candidate]))
			if heard[trackIDs[candidate]] {
				score += 8
			}
			if len(pool) == 2 {
				other := pool[1-i]
				score += shuffleConflicts(credits[candidate], credits[other], sameShuffleAlbum(p.queue[candidate], p.queue[other]))
				score += shuffleConflicts(credits[other], credits[head], sameShuffleAlbum(p.queue[other], p.queue[head]))
			}
			if score < bestScore {
				best, bestScore = i, score
			}
			if score == floor {
				break
			}
		}
		p.order[at] = pool[best]
		pool[best] = pool[len(pool)-1]
		pool = pool[:len(pool)-1]
	}
}

// Keep the prepared first track when a round loops, then randomize the rest.
func (p *Player) restartShuffleRound() {
	if p.shuffle && len(p.order) > 2 {
		p.shuffleOrder(p.order[0])
		p.queueRev++
	}
}
