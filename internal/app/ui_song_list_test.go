package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/HengWh/woodwind-music/internal/music"
)

func TestDesktopSongListsRecycleRows(t *testing.T) {
	tracks := make([]music.Track, 120)
	for i := range tracks {
		tracks[i] = music.Track{ID: fmt.Sprintf("song-%03d", i), Name: fmt.Sprintf("Song %03d", i),
			Artists: []music.Artist{{Name: fmt.Sprintf("Artist %03d", i)}}, Duration: 180000}
	}
	for _, kind := range []string{"tracks", "browse", "playlist", "queue"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
			scrollSel := "id:song-scroll"
			if kind == "playlist" {
				scrollSel = "id:song-page-scroll"
			}
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a := newApp(cx)
				p := a.palette(cx)
				var content core.Node
				switch kind {
				case "tracks":
					content = a.pageScroll(p, a.trackList(p, tracks, songListOptions{covers: true, album: true}))
				case "browse":
					content = a.pageScroll(p, a.browseSection(p, music.Section{Tracks: tracks}, "songs", 0)...)
				case "playlist":
					a.playlists["test"] = &playlistData{playlist: &music.Playlist{ID: "test", Name: "Test playlist", Tracks: tracks}}
					content = a.playlistPage(cx, p, "test")
				case "queue":
					a.pl.Cue(tracks)
					content = a.queuePane(cx, p.text)
				}
				switch node := content.(type) {
				case core.Scroll:
					node.TestID = "song-scroll"
					content = node
				case core.List:
					node.TestID = "song-scroll"
					content = node
				}
				return core.View{Style: core.Style{Height: core.Pt(780), MinHeight: core.Pt(0)}, Children: []core.Node{content}}
			}, nsgotest.Size(1180, 780), nsgotest.Environment(core.Environment{Locale: "en", OS: core.OSMacOS, Idiom: core.IdiomDesktop}))

			// Gradual scrolling forces cells from the beginning to be reused.
			scroll := ui.Find(scrollSel)
			end := scroll.Content.Height - scroll.Frame.Size.Height
			for y := core.Points(400); y < end; y += 400 {
				ui.ScrollTo(scrollSel, core.Point{Y: y})
			}
			scroll = ui.Find(scrollSel)
			ui.ScrollTo(scrollSel, core.Point{Y: scroll.Content.Height - scroll.Frame.Size.Height})
			ui.Find(`text:"Song 119"`)
			ui.Find(`text:"Artist 119"`)
			if kind != "browse" {
				ui.RightClick(`label:Song 119`)
				ui.Press(`text:"Copy Title"`)
				if ui.Clipboard != "Song 119" {
					t.Fatalf("recycled row menu copied %q, want Song 119", ui.Clipboard)
				}
			}
			ui.ScrollTo(scrollSel, core.Point{})
			ui.Find(`text:"Song 000"`)
		})
	}
}

func TestSongListPinyinAcrossLayouts(t *testing.T) {
	for _, platform := range []core.OS{core.OSMacOS, core.OSAndroid} {
		t.Run(string(platform), func(t *testing.T) {
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
			tracks := []music.Track{
				{ID: "night", Name: "夜曲"},
				{ID: "number", Name: "3号"},
				{ID: "sunny", Name: "晴天", Artists: []music.Artist{{Name: "周杰伦"}}},
			}
			for i := range 30 {
				tracks = append(tracks, music.Track{ID: fmt.Sprint(i), Name: fmt.Sprintf("A Song %02d", i)})
			}
			var a *app
			width := core.Points(1180)
			scrollSel := "id:song-page-scroll"
			if platform == core.OSAndroid {
				width = 390
				scrollSel = "id:phone-page-scroll"
			}
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a = newApp(cx)
				a.playlists["test"] = &playlistData{playlist: &music.Playlist{ID: "test", Name: "Test playlist", Tracks: tracks}}
				return a.playlistPage(cx, a.palette(cx), "test")
			}, nsgotest.Size(width, 780), nsgotest.Environment(core.Environment{Locale: "en", OS: platform}))

			ui.Find("text:夜曲")
			if ui.Exists("id:song-index") {
				t.Fatal("alphabetical index shown in original playlist order")
			}
			ui.Press("id:song-list-pinyin")
			ui.Find(`text:"A Song 00"`)
			if ui.Exists("id:song-index") {
				t.Fatal("sorting showed the index before scrolling")
			}
			ui.Advance(200 * time.Millisecond)
			ui.Scroll(scrollSel, 220)
			first := reviewBounds(ui.Find("id:song-index-A"))
			next := reviewBounds(ui.Find("id:song-index-Q"))
			if first.Origin.X != next.Origin.X || first.Origin.Y >= next.Origin.Y {
				t.Fatalf("alphabetical index is not vertical: A=%+v Q=%+v", first, next)
			}
			ui.Press("id:song-index-Q")
			ui.Find("text:晴天")
			if ui.Find(scrollSel).Offset.Y < 1000 {
				t.Fatal("Q did not jump past the A songs")
			}
			ui.Advance(songIndexIdle + 100*time.Millisecond)
			if ui.Exists("id:song-index") {
				t.Fatal("index remained visible after scrolling settled")
			}
			ui.Scroll(scrollSel, -180)
			ui.Press("id:song-index-A")
			ui.Find(`text:"A Song 00"`)
			ui.Type("id:song-list-search", "zjl qingtian")
			ui.Find("text:晴天")
			if ui.Exists(`text:"A Song 00"`) || ui.Exists("id:song-index-A") {
				t.Fatal("filter left the nonmatching song or its index letter visible")
			}
			if platform == core.OSAndroid {
				ui.Press(`label:"More: 晴天"`)
				if a.phoneTrackIndex != 2 {
					t.Fatalf("playlist action targeted displayed index %d, want original index 2", a.phoneTrackIndex)
				}
			} else {
				ui.RightClick("label:晴天")
				ui.Press(`text:"Copy Title"`)
				if ui.Clipboard != "晴天" {
					t.Fatalf("filtered row copied %q", ui.Clipboard)
				}
			}
			if tracks[0].ID != "night" || tracks[2].ID != "sunny" {
				t.Fatal("changing the view reordered the stored playlist")
			}
		})
	}
}

func TestShortAndFeaturedSongListsOmitBrowseControls(t *testing.T) {
	for _, layout := range []struct {
		os    core.OS
		width core.Points
	}{{core.OSMacOS, 1180}, {core.OSAndroid, 390}} {
		t.Run(string(layout.os), func(t *testing.T) {
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
			tracks := favoriteTracks(minSongBrowseCount)
			r := route{page: pageSection, query: "0"}
			var a *app
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a = newApp(cx)
				return core.Dynamic(func(cx *core.Scope) core.Node {
					p := a.palette(cx)
					switch a.route.Get().page {
					case pageSection:
						return a.sectionPage(cx, p, r)
					case pagePlaylist:
						return a.playlistPage(cx, p, "short")
					default:
						return a.pageScroll(p, a.browseSection(p, music.Section{Tracks: tracks}, "", 1)...)
					}
				})
			}, nsgotest.Size(layout.width, 780), nsgotest.Environment(core.Environment{Locale: "en", OS: layout.os}))
			check := func() {
				ui.Find(fmt.Sprintf("label:%q", tracks[0].Name))
				if ui.Exists("id:song-list-search") || ui.Exists("id:song-list-pinyin") || ui.Exists("id:song-index") {
					t.Fatal("short or featured list showed song browsing controls")
				}
			}
			ui.WaitUntil(time.Second, func() bool { return !a.homeBusy })
			check()
			a.post(func() {
				a.playlists["short"] = &playlistData{playlist: &music.Playlist{ID: "short", Name: "Short playlist", Tracks: tracks[:minSongBrowseCount-1]}}
				a.route.Set(route{page: pagePlaylist, id: "short"})
			})
			ui.Settle()
			check()
			a.post(func() {
				a.home = &music.Browse{Sections: []music.Section{{Title: "Daily", MorePage: "daily", Tracks: tracks}}}
				a.route.Set(r)
			})
			ui.Settle()
			check()
		})
	}
}
