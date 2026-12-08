package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HengWh/woodwind-music/internal/local"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/HengWh/woodwind-music/internal/offline"
)

func TestPlayHistoryMigratesAndSurvivesCacheCleanup(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "library.json"), []byte(`{"recent":["local-new","local-old"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	recordDir := filepath.Join(dir, "media", "records")
	if err := os.MkdirAll(recordDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for i, play := range []int64{10, 20, 0} {
		track := music.Track{ID: []string{"first", "winter", "prefetch"}[i], Source: "kugou", Name: "Song"}
		id := offline.Key(track.Source, track.ID)
		data, err := json.Marshal(offline.Record{Version: 1, ID: id, Track: track, Played: play})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(recordDir, id+".json"), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	disk, err := offline.Open(dir, 1024, true)
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	library := local.New(dir)
	defer library.Close()

	a := &app{dir: dir, local: library}
	a.loadPlayHistory() // the saved music store might be temporarily unavailable
	if len(a.playHistory.Entries) != 2 || a.playHistory.ImportedSaved {
		t.Fatalf("unexpected partial migration: %+v", a.playHistory)
	}
	a.savePlayHistory()
	a = &app{dir: dir, local: library, disk: disk}
	a.loadPlayHistory()
	got := a.playHistory.Entries
	if len(got) != 4 || got[0].Track.ID != "winter" || got[0].PlayedAt != 20 ||
		got[1].Track.ID != "first" || got[1].PlayedAt != 10 ||
		got[2].Track.ID != "local-new" || got[2].PlayedAt != 0 ||
		got[3].Track.ID != "local-old" || got[3].PlayedAt != 0 || !a.playHistory.ImportedSaved {
		t.Fatalf("unexpected migrated history: %+v", a.playHistory)
	}
	if err := disk.ClearAutomatic(); err != nil {
		t.Fatal(err)
	}
	reopened := &app{dir: dir, local: library, disk: disk}
	reopened.loadPlayHistory()
	if got := reopened.playHistory.Entries; len(got) != 4 || got[0].Track.ID != "winter" {
		t.Fatalf("clearing the cache removed the history: %+v", got)
	}
}

func TestPhonePlayHistoryUpdatesAcrossSources(t *testing.T) {
	ui, a := startPhone(t)
	src := makeDiscoverHomeSource(t, a.local)
	ui.Press("id:phone-tab-library")
	ui.Find("id:phone-recent-card >> text:暂无播放记录")
	if ui.Exists("id:phone-recent-play") {
		t.Fatal("an empty history should have no play button")
	}
	ui.Press("id:phone-recent")
	ui.Find("text:暂无播放记录")

	a.post(func() {
		track := music.Track{Source: src.Info().ID, ID: "same", Name: "Online play"}
		a.recordPlay(track)
		a.recordPlay(music.Track{Source: local.ID, ID: "same", Name: "Local play"})
		a.recordPlay(track)
		a.sources.items[src.Info().ID] = src
	})
	ui.Settle()
	ui.Find("text:Online play")
	ui.Find("text:Local play")
	entries := a.playHistory.Entries
	if len(entries) != 2 || entries[0].Track.Source != src.Info().ID || entries[1].Track.Source != local.ID {
		t.Fatalf("history lost source identity or recency: %+v", entries)
	}

	a.post(func() { a.switchSource(src.Info().ID) })
	ui.WaitUntil(time.Second, func() bool { return a.source() == src })
	if a.route.GetUntracked().page != pageLibrary {
		ui.Press("id:phone-tab-library")
	}
	ui.Find("id:phone-recent-card >> text:Online play")
	if ui.Exists("id:phone-account-history") {
		t.Fatal("account history should be inside the device history page")
	}
	ui.Press("id:phone-recent-play")
	ui.WaitUntil(2*time.Second, func() bool {
		current := a.pl.Current()
		return current != nil && current.ID == "same" && current.Source == src.Info().ID &&
			a.pl.Playing() && !a.pl.Loading()
	})
	if a.route.GetUntracked().page != pageLibrary {
		t.Fatal("playing a recent song left the library")
	}
	ui.Press("id:phone-recent-play")
	ui.WaitUntil(time.Second, func() bool { return !a.pl.Playing() })

	ui.Press("id:phone-recent")
	ui.Find("id:phone-account-history >> text:酷狗概念版账号播放历史")
	ui.Find("text:Online play")
	ui.Find("text:Local play")
	if a.source() != src {
		t.Fatal("opening the device history switched the music source")
	}
}
