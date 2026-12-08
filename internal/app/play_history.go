package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/HengWh/woodwind-music/internal/local"
	"github.com/HengWh/woodwind-music/internal/music"
)

type playHistoryEntry struct {
	Track    music.Track `json:"track"`
	PlayedAt int64       `json:"playedAt,omitempty"` // Unix milliseconds, or unknown
}

type playHistory struct {
	Entries       []playHistoryEntry `json:"entries"`
	ImportedSaved bool               `json:"importedSaved"`
}

func (a *app) loadPlayHistory() {
	if a.dir == "" {
		return
	}
	data, err := os.ReadFile(filepath.Join(a.dir, "play-history.json"))
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &a.playHistory); err != nil {
			log.Printf("reading playback history: %v", err)
		}
	case errors.Is(err, os.ErrNotExist):
		for _, id := range a.local.RecentIDs() {
			track, ok := a.local.Track(id)
			if !ok {
				track = music.Track{ID: id, Source: local.ID}
			}
			a.playHistory.Entries = append(a.playHistory.Entries, playHistoryEntry{Track: historyTrack(track)})
		}
	default:
		log.Printf("reading playback history: %v", err)
		return
	}
	if !a.playHistory.ImportedSaved && a.disk != nil {
		for _, played := range a.disk.PlayedTracks() {
			entry := playHistoryEntry{Track: historyTrack(played.Track), PlayedAt: played.PlayedAt}
			a.playHistory.Entries = append(a.playHistory.Entries, entry)
		}
		// Keep the relative order of legacy library entries with unknown times.
		slices.SortStableFunc(a.playHistory.Entries, func(a, b playHistoryEntry) int {
			if order := cmp.Compare(b.PlayedAt, a.PlayedAt); order != 0 || a.PlayedAt == 0 {
				return order
			}
			if order := cmp.Compare(a.Track.Source, b.Track.Source); order != 0 {
				return order
			}
			return cmp.Compare(a.Track.ID, b.Track.ID)
		})
		seen := make(map[[2]string]bool)
		a.playHistory.Entries = slices.DeleteFunc(a.playHistory.Entries, func(entry playHistoryEntry) bool {
			key := historyKey(entry.Track)
			duplicate := seen[key]
			seen[key] = true
			return duplicate
		})
		a.playHistory.ImportedSaved = true
		a.savePlayHistory()
	}
}

func historyKey(track music.Track) [2]string {
	source := track.Source
	if source == "" && track.StoredID == "" {
		source = local.ID
	}
	return [2]string{source, track.ID}
}

// Keep display metadata and replay identifiers. URLs may expire or contain
// account-specific parameters, so playback resolves them through the source.
func historyTrack(track music.Track) music.Track {
	track.Source = historyKey(track)[0]
	track.URL, track.Album.ImageURL = "", ""
	track.LocalOnly, track.Unavailable = false, false
	track.Artists = slices.Clone(track.Artists)
	for i := range track.Artists {
		track.Artists[i].ImageURL = ""
	}
	track.Album.Artists = slices.Clone(track.Album.Artists)
	for i := range track.Album.Artists {
		track.Album.Artists[i].ImageURL = ""
	}
	return track
}

func (a *app) recordPlay(track music.Track) {
	if track.ID == "" {
		return
	}
	key := historyKey(track)
	a.playHistory.Entries = slices.DeleteFunc(a.playHistory.Entries, func(entry playHistoryEntry) bool {
		return historyKey(entry.Track) == key
	})
	entry := playHistoryEntry{Track: historyTrack(track), PlayedAt: time.Now().UnixMilli()}
	a.playHistory.Entries = slices.Insert(a.playHistory.Entries, 0, entry)
	a.playHistoryRev.Update(func(n int) int { return n + 1 })
	a.savePlayHistory()
}

func (a *app) savePlayHistory() {
	if a.dir == "" {
		return
	}
	data, err := json.Marshal(a.playHistory)
	if err == nil {
		err = os.MkdirAll(a.dir, 0o700)
	}
	if err == nil {
		err = writeAtomicFile(filepath.Join(a.dir, "play-history.json"), data, 0o600)
	}
	if err != nil {
		log.Printf("saving playback history: %v", err)
	}
}

func (a *app) recentTracks(limit int, source string) []music.Track {
	a.playHistoryRev.Get()
	var tracks []music.Track
	for _, entry := range a.playHistory.Entries {
		track := entry.Track
		if source != "" && track.Source != source {
			continue
		}
		if track.Source == local.ID {
			if current, ok := a.local.Track(track.ID); ok {
				track = current
			}
		}
		// A legacy ID without metadata can reappear when its folder is found.
		if track.Name == "" {
			continue
		}
		tracks = append(tracks, track)
		if len(tracks) == limit {
			break
		}
	}
	return tracks
}
