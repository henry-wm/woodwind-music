package app

import (
	"fmt"
	"testing"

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
			scroll := ui.Find("id:song-scroll")
			end := scroll.Content.Height - scroll.Frame.Size.Height
			for y := core.Points(400); y < end; y += 400 {
				ui.ScrollTo("id:song-scroll", core.Point{Y: y})
			}
			scroll = ui.Find("id:song-scroll")
			ui.ScrollTo("id:song-scroll", core.Point{Y: scroll.Content.Height - scroll.Frame.Size.Height})
			ui.Find(`text:"Song 119"`)
			ui.Find(`text:"Artist 119"`)
			if kind != "browse" {
				ui.RightClick(`label:Song 119`)
				ui.Press(`text:"Copy Title"`)
				if ui.Clipboard != "Song 119" {
					t.Fatalf("recycled row menu copied %q, want Song 119", ui.Clipboard)
				}
			}
			ui.ScrollTo("id:song-scroll", core.Point{})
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
			if platform == core.OSAndroid {
				width = 390
			}
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a = newApp(cx)
				a.playlists["test"] = &playlistData{playlist: &music.Playlist{ID: "test", Name: "Test playlist", Tracks: tracks}}
				scroll := a.playlistPage(cx, a.palette(cx), "test").(core.Scroll)
				scroll.TestID = "pinyin-test-scroll"
				return scroll
			}, nsgotest.Size(width, 780), nsgotest.Environment(core.Environment{Locale: "en", OS: platform}))

			ui.Find("text:夜曲")
			if ui.Exists("id:song-index") {
				t.Fatal("alphabetical index shown in original playlist order")
			}
			ui.Press("id:song-list-pinyin")
			ui.Find(`text:"A Song 00"`)
			ui.Press("id:song-index-Q")
			ui.Find("text:晴天")
			if ui.Find("id:pinyin-test-scroll").Offset.Y < 1000 {
				t.Fatal("Q did not jump past the A songs")
			}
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
