package app

import (
	"fmt"
	"slices"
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
					content = a.pageScroll(p, a.browseSection(p, music.Section{Tracks: tracks}, "songs", 0, true)...)
				case "playlist":
					a.playlists["test"] = &playlistData{playlist: &music.Playlist{ID: "test", Name: "Test playlist", Tracks: tracks}}
					content = a.playlistPage(cx, p, "test")
				case "queue":
					scrollSel = "id:desktop-queue-list"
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
			ui.Find(`text:"Source Order"`)
			ui.Scroll(scrollSel, 220)
			if ui.Exists("id:song-index") {
				t.Fatal("source order showed the letter index")
			}
			ui.Press("id:song-list-sort")
			ui.Press("id:song-list-sort-pinyin")
			ui.Find(`text:"A Song 00"`)
			if ui.Exists("id:song-index") {
				t.Fatal("the index appeared before scrolling in pinyin mode")
			}
			ui.Advance(150 * time.Millisecond)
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
			ui.Press("id:song-list-sort")
			ui.Press("id:song-list-sort-pinyin-desc")
			ui.Find("text:夜曲")
			ui.Advance(150 * time.Millisecond)
			ui.Scroll(scrollSel, 220)
			descY := reviewBounds(ui.Find("id:song-index-Y"))
			descQ := reviewBounds(ui.Find("id:song-index-Q"))
			descA := reviewBounds(ui.Find("id:song-index-A"))
			if descY.Origin.X != descQ.Origin.X || descY.Origin.Y >= descQ.Origin.Y || descQ.Origin.Y >= descA.Origin.Y {
				t.Fatalf("reverse alphabetical index is not ordered Z-A: Y=%+v Q=%+v A=%+v", descY, descQ, descA)
			}
			ui.Press("id:song-index-A")
			ui.Find(`text:"A Song 29"`)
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
			ui.Press("id:song-list-sort")
			ui.Press("id:song-list-sort-original")
			ui.Find("text:晴天")
			if ui.Exists(`text:"A Song 00"`) || ui.Exists("id:song-index") {
				t.Fatal("switching to source order lost the filter or retained the index")
			}
			if tracks[0].ID != "night" || tracks[2].ID != "sunny" {
				t.Fatal("changing the view reordered the stored playlist")
			}
		})
	}
}

func TestShortSongListsOfferSortingAndFeaturedListsOmitControls(t *testing.T) {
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
						return a.pageScroll(p, a.browseSection(p, music.Section{Tracks: tracks}, "", 1, false)...)
					}
				})
			}, nsgotest.Size(layout.width, 780), nsgotest.Environment(core.Environment{Locale: "en", OS: layout.os}))
			checkFeatured := func() {
				ui.Find(fmt.Sprintf("label:%q", tracks[0].Name))
				if ui.Exists("id:song-list-search") || ui.Exists("id:song-list-sort") || ui.Exists("id:song-index") {
					t.Fatal("featured list showed song browsing controls")
				}
			}
			ui.WaitUntil(time.Second, func() bool { return !a.homeBusy })
			checkFeatured()
			a.post(func() {
				a.playlists["short"] = &playlistData{playlist: &music.Playlist{ID: "short", Name: "Short playlist", Tracks: tracks[:minSongBrowseCount-1]}}
				a.route.Set(route{page: pagePlaylist, id: "short"})
			})
			ui.Settle()
			ui.Find("id:song-list-sort")
			ui.Press("id:song-list-sort")
			ui.Press("id:song-list-sort-pinyin")
			scroll := "id:song-page-scroll"
			if layout.os == core.OSAndroid {
				scroll = "id:phone-page-scroll"
			}
			ui.Advance(150 * time.Millisecond)
			ui.Scroll(scroll, 220)
			if ui.Exists("id:song-index") {
				t.Fatal("short pinyin list showed the letter index")
			}
			a.post(func() {
				a.home = &music.Browse{Sections: []music.Section{{Title: "Daily", MorePage: "daily", Tracks: tracks}}}
				a.route.Set(r)
			})
			ui.Settle()
			checkFeatured()
		})
	}
}

func TestLikedSongSortAndPlaybackAcrossLayouts(t *testing.T) {
	for _, platform := range []core.OS{core.OSMacOS, core.OSAndroid} {
		t.Run(string(platform), func(t *testing.T) {
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
			tracks := append([]music.Track{{ID: "night", Name: "夜曲"}}, favoriteTracks(30)...)
			r := route{page: pageLiked}
			var a *app
			width, scroll := core.Points(1180), "id:song-page-scroll"
			if platform == core.OSAndroid {
				width, scroll = 390, "id:phone-page-scroll"
			}
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a = newApp(cx)
				a.route.Set(r)
				return core.Dynamic(func(cx *core.Scope) core.Node {
					a.rev.Get()
					return a.likedPage(cx, a.palette(cx))
				})
			}, nsgotest.Size(width, 780), nsgotest.Environment(core.Environment{Locale: "en", OS: platform}))
			ui.WaitUntil(time.Second, func() bool { return !a.homeBusy })
			ui.Post(func() { a.liked = tracks; a.bump() })
			ui.Settle()
			ui.Find(`text:"Recently Added"`)
			ui.Find("text:夜曲")
			ui.Scroll(scroll, 220)
			if ui.Exists("id:song-index") {
				t.Fatal("recently added sort showed the letter index")
			}
			ui.Press("id:song-list-sort")
			ui.Press("id:song-list-sort-pinyin")
			ui.Find(`text:"Favorite 001"`)
			ui.Advance(150 * time.Millisecond)
			ui.Scroll(scroll, 220)
			ui.Press("id:song-index-Y")
			ui.Find("text:夜曲")
			ui.ScrollTo(scroll, core.Point{})
			ui.Press("label:Play")
			queue := a.pl.Queue()
			if len(queue) != len(tracks) || queue[0].ID != tracks[1].ID || queue[len(queue)-1].ID != tracks[0].ID {
				t.Fatalf("page play used wrong song order: %v", queue)
			}
			key := a.songKey(r, songListOptions{})
			fromDisk := &app{set: loadSettings(a.dir)}
			opts := songListOptions{defaultSort: songSortAdded}
			if got := fromDisk.chosenSongSort(key.preferenceKey(), opts); got != songSortPinyin {
				t.Fatalf("saved sort is %q", got)
			}
			key.src = "other-source"
			if got := fromDisk.chosenSongSort(key.preferenceKey(), opts); got != songSortAdded {
				t.Fatalf("sort preference leaked across sources: %q", got)
			}
			ui.Scroll(scroll, 220)
			ui.Find("id:song-index")
			ui.Press("id:song-list-sort")
			ui.Press("id:song-list-sort-added")
			ui.Find("text:夜曲")
			if ui.Exists("id:song-index") || !slices.EqualFunc(a.pl.Queue(), queue, func(a, b music.Track) bool { return a.ID == b.ID }) {
				t.Fatal("switching to recent songs kept the index visible or changed the playing queue")
			}
		})
	}
}

func TestSongListAdditionTimesKeepLegacyOrderAndOriginalIndices(t *testing.T) {
	data := songListData{tracks: []music.Track{
		{ID: "original-first", Name: "B"},
		{ID: "known-first", Name: "C", AddedAt: 1},
		{ID: "original-last", Name: "A"},
		{ID: "known-newest", Name: "D", AddedAt: 2},
		{ID: "number", Name: "1号"},
	}}
	added := data.project("", songSortAdded, false)
	if !slices.Equal(added.original, []int{3, 1, 0, 2, 4}) || len(added.jumps) != 0 {
		t.Fatalf("recently added projection lost stable order or original indices: %+v", added)
	}
	manual := data.project("", songSortManual, false)
	if manual.originalIndex(3) != 3 || manual.tracks[0].ID != "original-first" {
		t.Fatalf("legacy manual order changed after a sorted projection: %+v", manual)
	}
	preordered := data.project("", songSortAdded, true)
	if preordered.tracks[0].ID != "original-first" {
		t.Fatal("a source that explicitly provides newest-first order was reordered")
	}
	asc := data.project("", songSortPinyin, false)
	if !slices.Equal(asc.original, []int{2, 0, 1, 3, 4}) {
		t.Fatalf("pinyin A-Z order = %v, want [2 0 1 3 4]", asc.original)
	}
	desc := data.project("", songSortPinyinDesc, false)
	if !slices.Equal(desc.original, []int{3, 1, 0, 2, 4}) {
		t.Fatalf("pinyin Z-A order = %v, want [3 1 0 2 4]", desc.original)
	}
	fromLegacy := &app{set: settings{SongSorts: map[string]songSort{"k": songSortManual}}}
	if got := fromLegacy.chosenSongSort("k", songListOptions{}); got != songSortOriginal {
		t.Fatalf("legacy manual preference resolved to %q, want %q", got, songSortOriginal)
	}
}

func TestSongSortPopupClearsTriggerInSeasonalTheme(t *testing.T) {
	for _, platform := range []core.OS{core.OSMacOS, core.OSAndroid} {
		t.Run(string(platform), func(t *testing.T) {
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
			width := core.Points(1180)
			if platform == core.OSAndroid {
				width = 390
			}
			tracks := favoriteTracks(30)
			var p palette
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a := newApp(cx)
				a.set.Theme = string(themeAutumn)
				cx.SetAppearance(core.AppearanceDark)
				p = a.palette(cx)
				return a.songPageScroll(p, a.trackList(p, tracks, songListOptions{}))
			}, nsgotest.Size(width, 600), nsgotest.Environment(core.Environment{Locale: "zh-CN", OS: platform}))
			choices := []string{"original", "pinyin", "pinyin-desc"}
			for i, current := range choices {
				ui.Press("id:song-list-sort")
				trigger := reviewBounds(ui.Find("id:song-list-sort"))
				first := reviewBounds(ui.Find("id:song-list-sort-original"))
				if first.Origin.Y < trigger.Origin.Y+trigger.Size.Height+4 {
					t.Fatalf("sort options overlap the trigger: first=%+v trigger=%+v", first, trigger)
				}
				panel := ui.Find("role:listbox").Parent
				if popup := reviewBounds(panel); popup.Origin.Y < trigger.Origin.Y+trigger.Size.Height+4 {
					t.Fatalf("sort popup overlaps the trigger: popup=%+v trigger=%+v", popup, trigger)
				}
				if _, _, _, alpha := panel.Style.Background.Components(); alpha != 1 {
					t.Fatalf("sort menu background opacity = %v, want 1", alpha)
				}
				for _, choice := range choices {
					opt := ui.Find("id:song-list-sort-" + choice).Parent
					want := choice == current
					if opt.Props.Selected != want {
						t.Fatalf("after selecting %q, option %q selected = %v, want %v", current, choice, opt.Props.Selected, want)
					}
					if want && opt.Style.Background != p.accent {
						t.Fatalf("after selecting %q, option %q background = %v, want accent %v", current, choice, opt.Style.Background, p.accent)
					}
					if !want && opt.Style.Background != 0 {
						t.Fatalf("after selecting %q, unselected option %q background = %v, want transparent", current, choice, opt.Style.Background)
					}
				}
				if i+1 < len(choices) {
					ui.Press("id:song-list-sort-" + choices[i+1])
					if ui.Exists("role:listbox") {
						t.Fatal("sort popup stayed open after selection")
					}
				}
			}
		})
	}
}

func TestSearchResultsOmitListControlsAcrossLayouts(t *testing.T) {
	for _, platform := range []core.OS{core.OSMacOS, core.OSAndroid} {
		t.Run(string(platform), func(t *testing.T) {
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
			width := core.Points(1180)
			if platform == core.OSAndroid {
				width = 390
			}
			tracks := favoriteTracks(minSongBrowseCount + 5)
			r := route{page: pageSearch, query: "Favorite", kind: music.SearchTracks}
			var a *app
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a = newApp(cx)
				a.route.Set(r)
				a.searches[r] = &searchData{loaded: true, res: music.SearchResult{Tracks: tracks}}
				return a.searchPage(cx, a.palette(cx), r)
			}, nsgotest.Size(width, 780), nsgotest.Environment(core.Environment{Locale: "zh-CN", OS: platform}))
			ui.Find(`text:"Favorite 001"`)
			if ui.Exists("id:song-list-controls") || ui.Exists("id:song-list-search") || ui.Exists("id:song-list-sort") || ui.Exists("id:song-index") {
				t.Fatal("search results showed song list filter, sort controls, or letter index")
			}
		})
	}
}
