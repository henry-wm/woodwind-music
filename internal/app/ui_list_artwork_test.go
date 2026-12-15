package app

import (
	"image/color"
	"slices"
	"testing"
	"time"

	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/HengWh/woodwind-music/internal/offline"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestListArtworkStaysMountedOnResume(t *testing.T) {
	for _, platform := range []core.OS{core.OSMacOS, core.OSWindows, core.OSAndroid} {
		t.Run(string(platform), func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", dir)
			tracks := seedStoredTracks(t, dir, []music.Track{
				{ID: "alpha", Source: "test", Name: "Alpha", Album: music.Album{ID: "a", Name: "A"}, Artists: []music.Artist{{ID: "a", Name: "Artist A"}}},
				{ID: "beta", Source: "test", Name: "Beta", Album: music.Album{ID: "b", Name: "B"}, Artists: []music.Artist{{ID: "b", Name: "Artist B"}}},
			})
			phone := platform == core.OSAndroid
			width := core.Points(1180)
			if phone {
				width = 390
			}
			var a *app
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a = newApp(cx)
				return a.view(cx)
			}, nsgotest.Size(width, 820), nsgotest.Environment(core.Environment{OS: platform, Locale: "en"}))
			ui.WaitUntil(time.Second, func() bool { return !a.homeBusy })

			artDir := t.TempDir()
			saveArtwork := func(track music.Track, shade color.RGBA) {
				t.Helper()
				track.Album.ImageURL = music.FileURL(writeTestPNG(t, artDir, track.ID+".png", shade))
				revision := a.diskRev.GetUntracked()
				a.disk.Fill(track, a.local, true)
				ui.WaitUntil(2*time.Second, func() bool {
					return a.diskRev.GetUntracked() > revision && a.disk.Cover(track) != ""
				})
			}
			saveArtwork(tracks[0], color.RGBA{R: 220, A: 255})
			a.post(a.openStored)
			ui.Settle()
			ui.Press("id:stored-play-" + offline.Key(tracks[0].Source, tracks[0].ID))
			ui.WaitUntil(2*time.Second, func() bool {
				return a.pl.Ready() && a.pl.Playing() && a.pl.Current().ID == tracks[0].ID
			})

			checkToggle := func(selector string, wantImages int) {
				t.Helper()
				before := artworkViews(ui.Find(selector))
				if len(before) != wantImages {
					t.Fatalf("%s has %d images, want %d", selector, len(before), wantImages)
				}
				for _, playing := range []bool{false, true} {
					revision := a.diskRev.GetUntracked()
					a.post(a.toggle)
					ui.WaitUntil(time.Second, func() bool {
						return a.pl.Playing() == playing && (!playing || a.diskRev.GetUntracked() > revision)
					})
					ui.Settle()
					if !slices.Equal(artworkViews(ui.Find(selector)), before) {
						t.Errorf("%s remounted artwork with playing=%v", selector, playing)
					}
				}
			}
			checkToggle("id:stored-scroll", 1)
			for _, view := range []string{"albums", "artists"} {
				a.post(func() {
					a.diskUI.view = view
					a.diskUI.sort = "played"
					a.bump()
				})
				ui.Settle()
				checkToggle("id:stored-scroll", 1)
			}

			a.post(func() {
				a.recordPlay(tracks[0])
				a.recordPlay(tracks[1])
				a.openRecent()
			})
			ui.Settle()
			recentSelector, newArtSelector, imageCount := "id:track-alpha", "id:track-beta", 1
			if phone {
				recentSelector, newArtSelector, imageCount = "id:phone-page-scroll", "id:phone-page-scroll", 2
			}
			checkToggle(recentSelector, 1)
			saveArtwork(tracks[1], color.RGBA{B: 220, A: 255})
			ui.WaitUntil(time.Second, func() bool {
				return len(artworkViews(ui.Find(newArtSelector))) == imageCount
			})
			if phone {
				return
			}

			a.post(func() {
				a.liked = tracks
				a.open(route{page: pageLiked})
			})
			ui.Settle()
			checkToggle("id:track-alpha", 1)
			checkToggle("id:track-beta", 1)
		})
	}
}

func TestRadioArtworkStaysMountedOnPlayPause(t *testing.T) {
	for _, layout := range []struct {
		name   string
		phone  bool
		images int
	}{{"desktop", false, 3}, {"phone", true, 1}} {
		t.Run(layout.name, func(t *testing.T) {
			ui, a, src := startRadioTest(t, layout.phone)
			dir := t.TempDir()
			first := music.FileURL(writeTestPNG(t, dir, "current.png", color.RGBA{R: 220, A: 255}))
			second := music.FileURL(writeTestPNG(t, dir, "next.png", color.RGBA{B: 220, A: 255}))
			a.post(func() {
				src.next = func(id string) ([]music.Track, error) {
					tracks := radioTestTracks(id)
					for i := range tracks {
						tracks[i].Album.ImageURL = second
					}
					tracks[0].Album.ImageURL = first
					return tracks, nil
				}
			})
			ui.Settle()
			ui.Press("id:radio-start")
			ui.WaitUntil(2*time.Second, func() bool {
				tr := a.pl.Current()
				if tr == nil || !a.pl.Playing() || !a.pl.Ready() {
					return false
				}
				cached := a.disk.Cover(*tr)
				images := artworkViews(ui.Find("id:radio-cover"))
				return cached != "" && len(images) == 1 && images[0].Image.Source.URI == imageSource(cached).URI
			})
			ui.Settle()
			before := artworkViews(ui.Find("id:radio-card"))
			if len(before) != layout.images {
				t.Fatalf("radio has %d images, want %d", len(before), layout.images)
			}
			firstURI := artworkViews(ui.Find("id:radio-cover"))[0].Image.Source.URI
			for _, playing := range []bool{false, true} {
				ui.Press("id:radio-play")
				if a.pl.Playing() != playing {
					t.Fatalf("radio did not change playback to %v", playing)
				}
				if !slices.Equal(artworkViews(ui.Find("id:radio-card")), before) {
					t.Errorf("radio remounted artwork with playing=%v", playing)
				}
			}
			ui.Press("id:radio-next")
			ui.WaitUntil(time.Second, func() bool {
				tr := a.pl.Current()
				if tr == nil || tr.ID != "a2" {
					return false
				}
				images := artworkViews(ui.Find("id:radio-cover"))
				return len(images) == 1 && images[0].Image.Source.URI != firstURI &&
					images[0].Image.Source.URI == imageSource(tr.Album.ImageURL).URI
			})
		})
	}
}

func TestListArtworkStaysMountedWhenLoadingStoredAndLocalSongs(t *testing.T) {
	for _, platform := range []core.OS{core.OSMacOS, core.OSAndroid} {
		t.Run(string(platform), func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", dir)
			tracks := seedStoredTracks(t, dir, []music.Track{
				{ID: "alpha", Source: "test", Name: "Alpha", Album: music.Album{ID: "a", Name: "A"}, Artists: []music.Artist{{ID: "a", Name: "Artist A"}}},
				{ID: "beta", Source: "test", Name: "Beta", Album: music.Album{ID: "b", Name: "B"}, Artists: []music.Artist{{ID: "b", Name: "Artist B"}}},
			})
			width := core.Points(1180)
			if platform == core.OSAndroid {
				width = 390
			}
			var a *app
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a = newApp(cx)
				return a.view(cx)
			}, nsgotest.Size(width, 820), nsgotest.Environment(core.Environment{OS: platform, Locale: "en"}))
			ui.WaitUntil(time.Second, func() bool { return !a.homeBusy })

			artDir := t.TempDir()
			for i, shade := range []color.RGBA{{R: 220, A: 255}, {B: 220, A: 255}} {
				tr := tracks[i]
				tr.Album.ImageURL = music.FileURL(writeTestPNG(t, artDir, tr.ID+".png", shade))
				revision := a.diskRev.GetUntracked()
				a.disk.Fill(tr, a.local, true)
				ui.WaitUntil(2*time.Second, func() bool {
					return a.diskRev.GetUntracked() > revision && a.disk.Cover(tr) != ""
				})
			}

			a.post(func() {
				a.diskUI.sort = "played"
				a.openStored()
			})
			ui.Settle()

			scrollBefore := ui.Find("id:stored-scroll").ID
			alphaID := offline.Key(tracks[0].Source, tracks[0].ID)
			betaID := offline.Key(tracks[1].Source, tracks[1].ID)
			alphaArtBefore := artworkViews(ui.Find("id:stored-row-" + alphaID))
			betaArtBefore := artworkViews(ui.Find("id:stored-row-" + betaID))
			if len(alphaArtBefore) != 1 || len(betaArtBefore) != 1 {
				t.Fatalf("expected 1 artwork per stored row, got %d and %d", len(alphaArtBefore), len(betaArtBefore))
			}

			// Starting playback on Downloaded Music (even with Recently Played sort
			// reordering the list) must keep the scroll view and row artwork mounted.
			ui.Press("id:stored-play-" + betaID)
			ui.WaitUntil(2*time.Second, func() bool {
				return a.pl.Ready() && a.pl.Playing() && a.pl.Current() != nil && a.pl.Current().ID == tracks[1].ID
			})
			ui.Settle()
			if got := ui.Find("id:stored-scroll").ID; got != scrollBefore {
				t.Fatal("loading a downloaded song remounted the Downloaded Music scroll container")
			}
			if !slices.Equal(artworkViews(ui.Find("id:stored-row-"+alphaID)), alphaArtBefore) {
				t.Error("loading a downloaded song remounted another row's artwork")
			}
			if !slices.Equal(artworkViews(ui.Find("id:stored-row-"+betaID)), betaArtBefore) {
				t.Error("loading a downloaded song remounted the played row's artwork")
			}

			// Playing a local song on the local Songs page must not reload the page
			// or remount its covers when local.Played records history.
			localDir := t.TempDir()
			writeToneWAV(t, localDir+"/one.wav")
			writeToneWAV(t, localDir+"/two.wav")
			writeTestPNG(t, localDir, "cover.png", color.RGBA{G: 200, A: 255})
			a.local.AddFolders(localDir)
			ui.WaitUntil(2*time.Second, func() bool { return a.local.TrackCount() == 2 && !a.local.Scanning() && !a.homeBusy })
			a.post(func() { a.open(route{page: pageBrowse, id: "songs"}) })
			ui.WaitUntil(2*time.Second, func() bool { d := a.browses["songs"]; return d != nil && d.browse != nil })
			ui.Settle()
			localTracks := a.browses["songs"].browse.Sections[0].Tracks
			localArtwork := func() []*nsgotest.View {
				if platform == core.OSAndroid {
					return artworkViews(ui.Find("id:phone-page-scroll"))
				}
				var out []*nsgotest.View
				for _, tr := range localTracks {
					out = append(out, artworkViews(ui.Find("id:track-"+tr.ID))...)
				}
				return out
			}
			beforeLocal := localArtwork()
			if len(beforeLocal) != 2 {
				t.Fatalf("expected 2 local song covers, got %d", len(beforeLocal))
			}
			a.post(func() { a.playTracks(localTracks, 0) })
			ui.WaitUntil(2*time.Second, func() bool {
				return a.pl.Ready() && a.pl.Playing() && a.pl.Current() != nil && a.pl.Current().ID == localTracks[0].ID
			})
			ui.Advance(200 * time.Millisecond)
			ui.Settle()
			if !slices.Equal(localArtwork(), beforeLocal) {
				t.Error("loading a local song remounted the local song list artwork")
			}
		})
	}
}
