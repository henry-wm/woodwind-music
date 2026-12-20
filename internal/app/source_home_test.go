package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type slowHomeSource struct {
	music.Source
	allowHome <-chan struct{}
}

func (s *slowHomeSource) Info() music.Info { return music.Info{ID: "slow-home", Name: "Slow Home"} }
func (s *slowHomeSource) Home() (*music.Browse, error) {
	<-s.allowHome
	return &music.Browse{Title: "Ready", Sections: []music.Section{{Title: "Collection", Tracks: []music.Track{{ID: "saved", Source: "slow-home", Name: "Saved song"}}}}}, nil
}
func (s *slowHomeSource) Playlists() ([]music.Playlist, error) {
	return []music.Playlist{{ID: "saved-list", Name: "Saved playlist", Mine: true}}, nil
}
func (s *slowHomeSource) Liked(int) (*music.Page, error) {
	return &music.Page{Tracks: []music.Track{{ID: "saved", Source: "slow-home", Name: "Saved song"}}}, nil
}
func TestHomeRequestsDoNotBlockLibraryAndWarmSourceSwitch(t *testing.T) {
	ui, a := startPhone(t)
	permits := make(chan struct{}, 1)
	defer close(permits)
	src := &slowHomeSource{Source: a.local, allowHome: permits}
	a.post(func() { a.sources.items[src.Info().ID] = src; a.switchSource(src.Info().ID) })
	ui.WaitUntil(time.Second, func() bool { return !a.playlistsBusy && !a.likedBusy })
	if !a.homeBusy || a.home != nil || len(a.mine) != 1 || len(a.liked) != 1 {
		t.Fatal("a pending home request blocked independent collection data")
	}
	ui.Press("id:phone-tab-library")
	ui.Find("id:playlist-saved-list")
	permits <- struct{}{}
	ui.WaitUntil(time.Second, func() bool { return !a.homeBusy && a.home != nil })
	a.post(func() { a.switchSource("local"); a.switchSource(src.Info().ID) })
	ui.Settle()
	if !a.homeBusy || a.home == nil || a.home.Title != "Ready" || len(a.mine) != 1 {
		t.Fatal("returning to a source discarded its warm content")
	}
	ui.Press("id:phone-tab-library")
	ui.Find("id:playlist-saved-list")
	a.post(func() { a.switchSource("local") })
	ui.WaitUntil(time.Second, func() bool { return !a.homeBusy && !a.playlistsBusy && !a.likedBusy })
	if a.home != nil && a.home.Title == "Ready" || len(a.mine) > 0 || len(a.liked) > 0 {
		t.Fatal("cached source content leaked into local music")
	}
}

func TestKugouHomeCacheSurvivesRestartAndOfflineRefresh(t *testing.T) {
	for _, layout := range []struct {
		name, scroll string
		os           core.OS
		width        core.Points
	}{
		{"desktop", "desktop-home-scroll", core.OSMacOS, 1050},
		{"phone", "phone-page-scroll", core.OSAndroid, 390},
	} {
		t.Run(layout.name, func(t *testing.T) {
			dir := t.TempDir()
			const id = "kugou-lite"
			write := func(name, contents string) {
				t.Helper()
				path := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			fixture, err := os.ReadFile("../plugin/testdata/kugou_home.js")
			if err != nil {
				t.Fatal(err)
			}
			write("plugins/"+id+"/plugin.json", `{"id":"kugou-lite","name":"Fixture"}`)
			write("plugins/"+id+"/index.js", string(fixture))
			write("settings.json", `{"source":"kugou-lite","language":"en"}`)
			const storage = "plugin-data/" + id + "/storage.json"
			write(storage, `{"auth":{"token":"test-only","userid":42}}`)

			var key string
			var cached *music.Browse
			start := func(t *testing.T, beforeView func(*app)) (*nsgotest.App, *app) {
				t.Helper()
				t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", dir)
				var a *app
				ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
					a = newApp(cx)
					beforeView(a)
					return a.view(cx)
				}, nsgotest.Size(layout.width, 760), nsgotest.Environment(core.Environment{OS: layout.os, Locale: "en", ReduceMotion: true}))
				return ui, a
			}
			if !t.Run("save", func(t *testing.T) {
				ui, a := start(t, func(a *app) { key = a.homeIdentity })
				ui.WaitUntil(3*time.Second, func() bool {
					if a.homeBusy {
						return false
					}
					cached = readHomeCache(dir, id, key, time.Now())
					return cached != nil
				})
				if key == "" || a.home == nil || len(a.home.Sections) < 2 ||
					a.home.Sections[0].MorePage != "recent" || a.home.Sections[1].Tracks[0].Name != "Fresh daily" {
					t.Fatalf("the app did not save its complete homepage: %+v", a.home)
				}
			}) {
				return
			}

			now := time.Now()
			cached.Sections = cached.Sections[1:]
			data, err := json.Marshal(homeCacheEntry{Identity: key, Day: kugouHomeDay(now), Home: cached})
			if err != nil {
				t.Fatal(err)
			}
			write("home-cache/"+id+".json", string(data))
			write(storage, `{"auth":{"token":"test-only","userid":42},"offline":true}`)
			t.Run("restore", func(t *testing.T) {
				var initial *music.Browse
				ui, a := start(t, func(a *app) { initial = a.home })
				if initial == nil || len(initial.Sections) < 2 ||
					initial.Sections[0].MorePage != "recent" || initial.Sections[1].Tracks[0].Name != "Fresh daily" {
					t.Fatalf("the first render had no persisted homepage: %+v", initial)
				}
				scroll := ui.Find("id:" + layout.scroll).ID
				playlist := ui.Find("text:Fresh playlist").ID
				ui.WaitUntil(time.Second, func() bool { return !a.homeBusy && a.account != nil })
				a.post(a.bump)
				ui.Settle()
				if a.home != initial || a.homeErr == "" {
					t.Fatal("a partial network refresh replaced the successful snapshot")
				}
				if scroll != ui.Find("id:"+layout.scroll).ID || playlist != ui.Find("text:Fresh playlist").ID {
					t.Fatal("independent refresh remounted the scroll container or an unchanged card")
				}
				a.post(func() {
					updated := *a.home
					updated.Sections = append([]music.Section(nil), a.home.Sections...)
					updated.Sections[1].Title = "Updated recommendations"
					a.home = &updated
					a.homeChanged()
				})
				ui.Settle()
				if scroll != ui.Find("id:"+layout.scroll).ID || playlist != ui.Find("text:Fresh playlist").ID {
					t.Fatal("changing one section remounted the scroll container or an unchanged card")
				}

				a.post(func() { a.signOutSource(a.source()) })
				ui.WaitUntil(3*time.Second, func() bool { return a.account == nil && !a.homeBusy })
				if readHomeCache(dir, id, key, time.Now()) != nil {
					t.Fatal("a signed-out user retained personalized home data")
				}
			})
		})
	}
}

func TestHomeCacheChecksIdentityAndChinaDay(t *testing.T) {
	dir := t.TempDir()
	const id = "kugou-lite"
	path := homeCachePath(dir, id)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	entry := homeCacheEntry{
		Identity: "account-a",
		Day:      "2026-12-05",
		Home: &music.Browse{Subtitle: "Old VIP", Sections: []music.Section{
			{Title: "Old daily picks", MorePage: "daily"}, {Title: "Recent", MorePage: "recent"},
		}},
	}
	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	today := time.Date(2026, 12, 5, 15, 59, 0, 0, time.UTC)
	if got := readHomeCache(dir, id, "account-b", today); got != nil {
		t.Fatal("an unrelated account received the cached homepage")
	}
	if got := readHomeCache(dir, id, "account-a", today); got == nil || got.Subtitle == "" || len(got.Sections) != 2 {
		t.Fatalf("same day cache was discarded: %+v", got)
	}
	if got := readHomeCache(dir, id, "account-a", today.Add(time.Minute)); got == nil || got.Subtitle != "" ||
		len(got.Sections) != 1 || got.Sections[0].MorePage != "recent" {
		t.Fatalf("next day cache did not retain only the reusable content: %+v", got)
	}
	var cache homeDiskCache
	older := cache.sequence.Add(1)
	cache.forget(dir, id)
	cache.update(id, older, func() { t.Error("an older write could recreate the forgotten cache") })
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("forgotten cache file still exists: %v", err)
	}
}
