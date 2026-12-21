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
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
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

func waitSourceSettled(ui *nsgotest.App, a *app, src music.Source) {
	ui.WaitUntil(2*time.Second, func() bool {
		return a.source() == src && !a.homeBusy && !a.playlistsBusy && !a.likedBusy &&
			(!src.Can("account") || a.accountState(src).asked)
	})
}

func TestPhonePlayHistoryUpdatesAcrossSources(t *testing.T) {
	ui, a := startPhone(t)
	src := makeDiscoverHomeSource(t, a.local)
	src.browses["recent"] = &music.Browse{
		Title: "最近播放",
		Sections: []music.Section{{Tracks: []music.Track{
			{Source: src.Info().ID, ID: "same", Name: "Online play", Album: music.Album{ImageURL: src.art}},
			{Source: src.Info().ID, ID: "account-only", Name: "账号历史歌曲", Album: music.Album{ImageURL: src.art}},
		}}},
	}
	ui.Press("id:phone-tab-library")
	ui.Find("id:phone-recent-card >> text:暂无播放记录")
	if ui.Exists("id:phone-recent-play") {
		t.Fatal("the phone recent card should not show a play button")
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
	waitSourceSettled(ui, a, src)
	if a.route.GetUntracked().page != pageLibrary {
		ui.Press("id:phone-tab-library")
	}
	ui.Find("id:phone-recent-card >> text:Online play")
	if ui.Exists("id:phone-recent-play") {
		t.Fatal("the phone recent card should not show a play button when history is populated")
	}
	if ui.Exists("id:phone-account-history") {
		t.Fatal("account history should not appear as a separate library entry")
	}
	src.mu.Lock()
	recentCallsBeforeOpen := src.calls["recent"]
	src.mu.Unlock()
	if recentCallsBeforeOpen != 0 {
		t.Fatalf("account history loaded before opening Recently Played: %d", recentCallsBeforeOpen)
	}

	ui.Press("id:phone-recent")
	ui.WaitUntil(2*time.Second, func() bool {
		d := a.browses["recent"]
		return d != nil && !d.loading && d.browse != nil
	})
	ui.Settle()
	if ui.Exists("id:phone-account-history") || ui.Exists("text:酷狗概念版账号播放历史") {
		t.Fatal("account history should be merged into Recently Played instead of shown separately")
	}
	onlineBounds := reviewBounds(ui.Find("text:Online play"))
	localBounds := reviewBounds(ui.Find("text:Local play"))
	accountBounds := reviewBounds(ui.Find("text:账号历史歌曲"))
	if !(onlineBounds.Origin.Y < localBounds.Origin.Y && localBounds.Origin.Y < accountBounds.Origin.Y) {
		t.Fatalf("expected account history below device history: online=%+v local=%+v account=%+v", onlineBounds, localBounds, accountBounds)
	}
	merged := a.mergeRecentTracks(a.recentTracks(0, ""), a.browses["recent"])
	if len(merged) != 3 || merged[0].ID != "same" || merged[0].Source != src.Info().ID || merged[0].Album.ImageURL != src.art ||
		merged[1].ID != "same" || merged[1].Source != local.ID || merged[2].ID != "account-only" {
		t.Fatalf("unexpected merged recent tracks: %+v", merged)
	}
	ui.Press("text:账号历史歌曲")
	ui.Settle()
	if a.pl.Current() != nil {
		t.Fatalf("single press in Recently Played should not start playback: %+v", a.pl.Current())
	}
	ui.DoublePress("text:账号历史歌曲")
	ui.WaitUntil(2*time.Second, func() bool {
		current := a.pl.Current()
		return current != nil && current.ID == "account-only" && current.Source == src.Info().ID &&
			a.pl.Playing() && !a.pl.Loading()
	})
	if a.source() != src {
		t.Fatal("opening or playing merged recent history switched the music source")
	}
}

func TestPhoneRecentShowsAccountHistoryWhenDeviceHistoryEmpty(t *testing.T) {
	ui, a := startPhone(t)
	src := makeDiscoverHomeSource(t, a.local)
	src.browses["recent"] = &music.Browse{
		Title: "最近播放",
		Sections: []music.Section{{Tracks: []music.Track{
			{ID: "cloud-1", Name: "云端最近播放"},
		}}},
	}
	a.post(func() {
		a.sources.items[src.Info().ID] = src
		a.switchSource(src.Info().ID)
	})
	waitSourceSettled(ui, a, src)
	ui.Press("id:phone-tab-library")
	ui.Find("id:phone-recent-card >> text:暂无播放记录")
	ui.Press("id:phone-recent")
	ui.WaitUntil(2*time.Second, func() bool {
		d := a.browses["recent"]
		return d != nil && !d.loading && d.browse != nil
	})
	ui.Settle()
	if ui.Exists("id:phone-account-history") || ui.Exists("text:暂无播放记录") {
		t.Fatal("expected merged account history tracks without separate entry or empty note")
	}
	ui.Find("text:云端最近播放")
}

func TestPhoneRecentKeepsDeviceHistoryWhenAccountHistoryFails(t *testing.T) {
	ui, a := startPhone(t)
	src := makeDiscoverHomeSource(t, a.local)
	src.errs["recent"] = os.ErrPermission
	a.post(func() {
		a.sources.items[src.Info().ID] = src
		a.switchSource(src.Info().ID)
		a.recordPlay(music.Track{Source: local.ID, ID: "local-1", Name: "本机历史歌曲"})
	})
	waitSourceSettled(ui, a, src)
	ui.Press("id:phone-tab-library")
	ui.Press("id:phone-recent")
	ui.WaitUntil(2*time.Second, func() bool {
		d := a.browses["recent"]
		return d != nil && !d.loading && d.err != ""
	})
	ui.Settle()
	ui.Find("text:本机历史歌曲")
	if ui.Exists("id:phone-recent-retry-notice") || ui.Exists("id:phone-account-history") {
		t.Fatal("device recent history should stay clean when account history fails")
	}
}

func TestDesktopRecentlyPlayedMergesAccountHistory(t *testing.T) {
	t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
	var a *app
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a = newApp(cx)
		return a.view(cx)
	}, nsgotest.Size(1180, 780), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "en"}))
	src := makeDiscoverHomeSource(t, a.local)
	id := src.Info().ID
	src.errs["recent"] = os.ErrPermission
	src.browses["recent"] = &music.Browse{Sections: []music.Section{{Tracks: []music.Track{
		{ID: "shared", Name: "Account copy", Album: music.Album{ImageURL: src.art}},
		{ID: "account-only", Name: "Account track", Album: music.Album{ImageURL: src.art}},
	}}}}
	a.post(func() {
		a.sources.items[id] = src
		a.switchSource(id)
	})
	waitSourceSettled(ui, a, src)
	src.mu.Lock()
	recentCalls := src.calls["recent"]
	src.mu.Unlock()
	if recentCalls != 0 {
		t.Fatalf("account history fetched before opening Recently Played: %d calls", recentCalls)
	}

	ui.Press("id:nav-recent")
	ui.WaitFor("id:recent-retry", 2*time.Second)
	src.mu.Lock()
	delete(src.errs, "recent")
	src.mu.Unlock()
	ui.Press("id:recent-retry")
	ui.WaitFor("text:Account track", 2*time.Second)

	a.post(func() {
		a.recordPlay(music.Track{ID: "shared", Source: local.ID, Name: "Local track"})
		a.recordPlay(music.Track{ID: "shared", Source: id, Name: "Played on this device"})
	})
	ui.Settle()
	if ui.Exists("text:Account copy") {
		t.Fatal("account history duplicated a track already in device history")
	}
	online := reviewBounds(ui.Find("text:Played on this device"))
	device := reviewBounds(ui.Find("text:Local track"))
	account := reviewBounds(ui.Find("text:Account track"))
	if !(online.Origin.Y < device.Origin.Y && device.Origin.Y < account.Origin.Y) {
		t.Fatalf("expected account history after device history: online=%+v local=%+v account=%+v", online, device, account)
	}

	ui.DoublePress("text:Account track")
	ui.WaitUntil(2*time.Second, func() bool {
		current := a.pl.Current()
		return current != nil && current.ID == "account-only" && current.Source == id &&
			a.pl.Playing() && !a.pl.Loading()
	})
}

type recentCoverLookupSource struct {
	*discoverHomeSource
	albumCovers  map[string]string
	searchTracks []music.Track
}

func (s *recentCoverLookupSource) Can(cap string) bool {
	if cap == "album" || cap == "search" {
		return true
	}
	return s.discoverHomeSource.Can(cap)
}

func (s *recentCoverLookupSource) Album(id string) (*music.AlbumPage, error) {
	if url := s.albumCovers[id]; url != "" {
		return &music.AlbumPage{Album: music.Album{ID: id, ImageURL: url}}, nil
	}
	return &music.AlbumPage{Album: music.Album{ID: id}}, nil
}

func (s *recentCoverLookupSource) Search(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
	return &music.SearchResult{Tracks: s.searchTracks}, nil
}

func TestPhoneRecentAutoFetchesMissingCovers(t *testing.T) {
	ui, a := startPhone(t)
	base := makeDiscoverHomeSource(t, a.local)
	base.browses["recent"] = &music.Browse{Title: "最近播放"}
	src := &recentCoverLookupSource{
		discoverHomeSource: base,
		albumCovers:        map[string]string{"alb-1": base.art},
		searchTracks: []music.Track{{
			Source:  base.Info().ID,
			ID:      "search-1",
			Name:    "无专辑编号歌曲",
			Artists: []music.Artist{{Name: "木听风"}},
			Album:   music.Album{ImageURL: base.art},
		}},
	}
	a.post(func() {
		a.sources.items[src.Info().ID] = src
		a.switchSource(src.Info().ID)
		a.recordPlay(music.Track{
			Source:  src.Info().ID,
			ID:      "album-track-1",
			Name:    "带专辑编号歌曲",
			Artists: []music.Artist{{Name: "木听风"}},
			Album:   music.Album{ID: "alb-1", Name: "专辑一"},
		})
		a.recordPlay(music.Track{
			Source:  src.Info().ID,
			ID:      "search-1",
			Name:    "无专辑编号歌曲",
			Artists: []music.Artist{{Name: "木听风"}},
		})
	})
	waitSourceSettled(ui, a, src)
	ui.Press("id:phone-tab-library")
	ui.Press("id:phone-recent")
	ui.WaitUntil(2*time.Second, func() bool {
		return a.resolvedTrackCover(music.Track{Source: src.Info().ID, ID: "album-track-1", Album: music.Album{ID: "alb-1"}}) == base.art &&
			a.resolvedTrackCover(music.Track{Source: src.Info().ID, ID: "search-1"}) == base.art
	})
	ui.Settle()
	ui.Find("text:带专辑编号歌曲")
	ui.Find("text:无专辑编号歌曲")
}
