package app

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/lyrics"
	"github.com/HengWh/woodwind-music/internal/music"
)

func startPhone(t *testing.T) (*nsgotest.App, *app) {
	t.Helper()
	t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
	var a *app
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a = newApp(cx)
		return a.view(cx)
	}, nsgotest.Size(390, 844), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Locale: "zh-CN", SafeArea: core.Edges{Top: 24, Bottom: 24}}))
	ui.WaitUntil(2*time.Second, func() bool { return !a.homeBusy })
	return ui, a
}

func phoneWithin(t *testing.T, ui *nsgotest.App, id string, width, height core.Points) {
	t.Helper()
	b := reviewBounds(ui.Find("id:" + id))
	if b.Size.Width <= 0 || b.Size.Height <= 0 || b.Origin.X < -1 || b.Origin.Y < 23 || b.Origin.X+b.Size.Width > width+1 || b.Origin.Y+b.Size.Height > height-23 {
		t.Fatalf("%s escapes the phone's safe area (%v x %v): %+v", id, width, height, b)
	}
}

func TestPhoneNavigationAndSearch(t *testing.T) {
	ui, a := startPhone(t)
	ui.Press("id:phone-tab-library")
	ui.Press("id:phone-songs")
	ui.WaitUntil(time.Second, func() bool { d := a.browses["songs"]; return d != nil && d.browse != nil })
	libraryRoute := a.route.GetUntracked()
	ui.Press("id:phone-tab-home")
	ui.Press("id:phone-search")
	ui.Find("id:phone-search-back")
	ui.Focus("id:search-input")
	input := ui.Find("id:search-input").ID
	ui.Type("id:search-input", "春日影")
	a.bump()
	ui.Settle()
	if v := ui.Find("id:search-input"); v.ID != input || v.Text != "春日影" || !v.Focused {
		t.Fatal("library refresh replaced the active phone search")
	}
	ui.Submit("id:search-input")
	ui.WaitUntil(time.Second, func() bool { d := a.searches[a.route.GetUntracked()]; return d != nil && d.loaded })
	searchRoute := a.route.GetUntracked()
	ui.Press("id:phone-tab-library")
	if a.route.GetUntracked() != libraryRoute || len(a.history) != 1 {
		t.Fatal("library tab did not retain its detail stack")
	}
	ui.Back()
	if a.route.GetUntracked().page != pageLibrary {
		t.Fatal("Back did not return to the library root")
	}
	ui.Press("id:open-settings")
	ui.Find("id:phone-settings")
	ui.Back()
	if a.settingsInMain {
		t.Fatal("Back did not close phone settings")
	}
	ui.Press("id:phone-search")
	ui.Focus("id:search-input")
	ui.Type("id:search-input", "晚风")
	ui.Submit("id:search-input")
	ui.Find("id:phone-search-back")
	ui.Press("id:phone-search-back")
	if a.route.GetUntracked().page != pageLibrary {
		t.Fatal("search did not return to the library after submitting a query")
	}
	ui.Press("id:phone-tab-home")
	if a.route.GetUntracked() != searchRoute || ui.Find("id:search-input").Text != "春日影" {
		t.Fatal("discovery stack did not restore its search query and result")
	}
	ui.Press("id:clear-search")
	if a.route.GetUntracked().page != pageSearch || a.query.GetUntracked() != "" {
		t.Fatal("clear left the Search destination")
	}
	ui.SetEnvironment(core.Environment{OS: core.OSAndroid, Locale: "zh-CN", SafeArea: core.Edges{Top: 24, Bottom: 24}, KeyboardHeight: 300})
	if ui.Exists("id:phone-navigation") || ui.Exists("id:bar-open") {
		t.Fatal("bottom chrome covers the keyboard")
	}
	ui.SetEnvironment(core.Environment{OS: core.OSAndroid, Locale: "zh-CN", SafeArea: core.Edges{Top: 24, Bottom: 24}})
	ui.Find("id:phone-navigation")
	if ui.Exists("id:phone-search-suggestions") {
		ui.Back()
		if a.route.GetUntracked().page != pageSearch {
			t.Fatal("system Back left search while dismissing suggestions")
		}
	}
	ui.Back()
	if a.route.GetUntracked().page != pageHome {
		t.Fatal("system Back did not return to discovery from search")
	}
	ui.Key("mod+f")
	if !ui.Find("id:search-input").Focused {
		t.Fatal("search shortcut did not focus the phone field")
	}
}

func TestPhoneNavigationPressFeedback(t *testing.T) {
	for _, theme := range []themeID{themeDefault, themeSpring} {
		t.Run(string(theme), func(t *testing.T) {
			ui, a := startPhone(t)
			a.post(func() { a.selectTheme(theme) })
			ui.Settle()

			for _, item := range []struct{ id, label string }{
				{"phone-tab-library", "Music Library"},
				{"phone-tab-home", "Discover"},
			} {
				id := "id:" + item.id
				tab := ui.Find(id)
				label := i18n.T(item.label)
				if tab.Props.Label != label || ui.Exists(id+" >> text:"+label) {
					t.Fatalf("%s should keep its accessible name with an icon-only display", id)
				}
				indicator := "id:" + item.id + "-icon"
				glyph := "id:" + item.id + "-glyph"
				unselectedOps := append([]core.DrawOp(nil), ui.Find(glyph).Ops...)
				if ui.Find(indicator).Style.Background != 0 {
					t.Fatalf("%s highlighted an unselected tab", id)
				}
				if tab.Props.Selected || tab.Style.Opacity != 1 {
					t.Fatalf("%s did not start unselected at full opacity", id)
				}
				touch := ui.Touch(id, core.Point{X: tab.Frame.Size.Width / 2, Y: tab.Frame.Size.Height / 2})
				if pressed := ui.Find(id); pressed.Style.Opacity >= 1 || pressed.Props.Selected {
					t.Fatalf("%s did not show press feedback before selection", id)
				}
				touch.Lift()

				tab = ui.Find(id)
				if !tab.Props.Selected || tab.Style.Opacity != 1 {
					t.Fatalf("%s did not switch to the selected state at full opacity after release", id)
				}
				if tab.Style.Background != 0 || ui.Find(indicator).Style.Background != 0 {
					t.Fatalf("%s should not render a selected background behind the icon", id)
				}
				if reflect.DeepEqual(ui.Find(glyph).Ops, unselectedOps) {
					t.Fatalf("%s should change icon color when selected", id)
				}
			}
		})
	}
}

func TestPhonePlayerAndSheets(t *testing.T) {
	ui, a := startPhone(t)
	ui.Find("id:phone-disc-cover")
	if ui.Exists("id:phone-disc-progress") || ui.Exists("id:player-bar") || ui.Exists("id:phone-tab-search") {
		t.Fatal("an empty player should show only its placeholder in the bottom navigation")
	}
	a.post(func() { reviewTrack(a); a.closeNowPlaying() })
	ui.Settle()
	for _, size := range []core.Size{{Width: 320, Height: 568}, {Width: 390, Height: 844}, {Width: 430, Height: 932}} {
		ui.Resize(size.Width, size.Height)
		for _, id := range []string{"phone-header", "phone-navigation", "phone-tab-home", "bar-open", "phone-disc-progress", "phone-tab-library"} {
			phoneWithin(t, ui, id, size.Width, size.Height)
		}
		left, disc, right := reviewBounds(ui.Find("id:phone-tab-home")), reviewBounds(ui.Find("id:bar-open")), reviewBounds(ui.Find("id:phone-tab-library"))
		nav, content := reviewBounds(ui.Find("id:phone-navigation")), reviewBounds(ui.Find("id:app-content"))
		if disc.Origin.X+disc.Size.Width/2 != size.Width/2 || left.Origin.X+left.Size.Width > disc.Origin.X || disc.Origin.X+disc.Size.Width > right.Origin.X {
			t.Fatalf("bottom navigation did not center the player between the tabs: %v %v %v", left, disc, right)
		}
		if nav.Size.Height != phoneBottomBarHeight || content.Origin.Y+content.Size.Height != nav.Origin.Y || disc.Origin.Y >= left.Origin.Y {
			t.Fatalf("bottom navigation did not reserve a single row for the raised disc: %v %v %v", nav, content, disc)
		}
		ui.Press("id:bar-open")
		for _, id := range []string{"np-close", "np-cover", "np-title", "np-play-pause", "np-playback-options", "progress"} {
			phoneWithin(t, ui, id, size.Width, size.Height)
		}
		for _, id := range []string{"phone-player-utility-bar", "np-more", "phone-toggle-lyrics", "np-queue", "np-comments", "np-info"} {
			if ui.Exists("id:" + id) {
				t.Fatalf("%s should be folded into the unified playback menu", id)
			}
		}
		ui.Press("id:np-cover")
		phoneWithin(t, ui, "lyrics-list", size.Width, size.Height)
		ui.Advance(time.Second)
		ui.Press("id:lyric-line-3")
		ui.Find("id:np-cover")
		ui.Press("id:np-cover")
		phoneWithin(t, ui, "lyrics-list", size.Width, size.Height)
		pressPlaybackOption(ui, "np-playback-options", "queue")
		ui.Find("id:phone-queue")
		ui.Key("escape")
		if a.phoneSheet.GetUntracked() != "" || !a.nowPlaying {
			t.Fatal("Escape did not dismiss only the queue")
		}
		pressPlaybackOption(ui, "np-playback-options", "queue")
		ui.Back()
		if a.phoneSheet.GetUntracked() != "" || !a.nowPlaying {
			t.Fatal("Back closed the player along with the queue")
		}
		ui.Press("id:np-playback-options")
		ui.Press("id:phone-toggle-lyrics")
		ui.Find("id:np-cover")
		ui.Pan("id:phone-player-header", core.Point{Y: 15}, core.Point{Y: 100})
		if a.nowPlaying {
			t.Fatal("downward header swipe did not dismiss Now Playing")
		}
	}
	// Wide windows use the desktop shell with the same player and route.
	ui.Resize(1000, 780)
	ui.Find("id:nav-home")
	if ui.Exists("id:phone-navigation") {
		t.Fatal("phone navigation remained on a wide window")
	}
	ui.Resize(390, 844)
	ui.Find("id:phone-navigation")
}

func TestPhoneSettingsFollowSystemAfterLanguageOverride(t *testing.T) {
	ui, a := startPhone(t)
	ui.Press("id:phone-tab-library")
	ui.Press("id:open-settings")
	ui.Press("id:phone-settings-general")
	ui.Press("id:settings-language")
	ui.Press("id:settings-language-1")
	if a.set.Language != i18n.English || i18n.Language() != i18n.English {
		t.Fatal("English selection did not apply")
	}
	ui.Find("text:Language")
	ui.Press("id:settings-language")
	ui.Press("id:settings-language-0")
	if a.set.Language != i18n.System || i18n.Language() != i18n.Chinese {
		t.Fatalf("system selection kept the previous override: setting=%q, shown=%q, locale=%q", a.set.Language, i18n.Language(), a.cx.Env().Locale())
	}
	ui.Find("text:语言")
	ui.Find("text:外观")
	ui.Press("id:settings-back")
	ui.Find("id:phone-settings-general")
	ui.Press("id:settings-back")
	ui.Find("id:phone-header >> text:音乐库")
}

func TestPhoneTrackActionsAndPlaylist(t *testing.T) {
	ui, a := startPhone(t)
	dir := t.TempDir()
	writeToneWAV(t, filepath.Join(dir, "song.wav"))
	a.local.AddFolders(dir)
	ui.WaitUntil(2*time.Second, func() bool { return a.local.TrackCount() == 1 && !a.local.Scanning() && !a.homeBusy })
	tracks, err := a.local.Search("", music.SearchTracks, 0)
	if err != nil {
		t.Fatal(err)
	}
	track := tracks.Tracks[0]
	pl, err := a.local.CreatePlaylist("随身听")
	if err != nil {
		t.Fatal(err)
	}
	ui.WaitUntil(time.Second, func() bool { return len(a.mine) == 1 && !a.homeBusy })
	ui.Press("id:track-more-" + track.ID)
	ui.Press("id:phone-track-like")
	ui.WaitUntil(time.Second, func() bool { return a.likedSet[track.ID] })
	ui.Press("id:track-more-" + track.ID)
	ui.Press("id:phone-track-add")
	ui.Press("id:phone-add-to-" + pl.ID)
	ui.WaitUntil(time.Second, func() bool { p, _ := a.local.Playlist(pl.ID); return p != nil && len(p.Tracks) == 1 })
	ui.Press("id:phone-tab-library")
	ui.Press("id:playlist-" + pl.ID)
	ui.WaitUntil(time.Second, func() bool { d := a.playlists[pl.ID]; return d != nil && d.playlist != nil })
	ui.Press(fmt.Sprintf("label:%q", i18n.Tf("More: %s", track.Name)))
	ui.Press("id:phone-track-remove")
	ui.WaitUntil(time.Second, func() bool { p, _ := a.local.Playlist(pl.ID); return p != nil && len(p.Tracks) == 0 })
	ui.Press("id:phone-back")
	ui.Press("id:playlist-more-" + pl.ID)
	ui.Press("id:phone-playlist-rename")
	ui.Clear("id:playlist-name")
	ui.Type("id:playlist-name", "夜晚的风")
	ui.Press("id:name-save")
	ui.WaitUntil(time.Second, func() bool { return len(a.mine) == 1 && a.mine[0].Name == "夜晚的风" })
}

// Run on a native surface for visual review; the same test remains optional headless.
func TestPhoneShots(t *testing.T) {
	if os.Getenv("WOOD_WIND_PHONE_SHOTS") == "" {
		t.Skip("set WOOD_WIND_PHONE_SHOTS=1 for phone screenshots")
	}
	ui, a := startPhone(t)
	_, source, _, _ := runtime.Caller(0)
	art := music.FileURL(filepath.Join(filepath.Dir(source), "..", "..", "assets", "woodwind-icon-anime", "woodwind-icon-anime-512.png"))
	a.post(func() {
		reviewTrack(a)
		a.closeNowPlaying()
		a.set.Language = "zh-CN"
		a.applyLanguage()
		tracks := make([]music.Track, 8)
		for i := range tracks {
			tracks[i] = music.Track{ID: fmt.Sprintf("phone-demo-%d", i), Name: []string{"风吹过的地方", "春日影", "漫步森林", "夜空中的星"}[i%4], Artists: []music.Artist{{Name: "木听风"}}, Album: music.Album{ID: "demo", Name: "风与木的诗", ImageURL: art}, Duration: 180000}
		}
		a.pl.Cue(tracks)
		a.pl.Hold(42 * time.Second)
		a.playRev.Update(func(n int) int { return n + 1 })
		var albums []music.Album
		for i := range 8 {
			albums = append(albums, music.Album{ID: fmt.Sprint(i), Name: []string{"风与木的诗", "午后随想", "雨后的森林", "静静聆听"}[i%4], ImageURL: art, Artists: []music.Artist{{Name: "木听风"}}})
		}
		a.home = &music.Browse{Sections: []music.Section{{Title: "最近播放", Tracks: tracks}, {Title: "专辑", Albums: albums, MorePage: "albums"}}}
		a.homeChanged()
	})
	ui.Settle()
	ui.Advance(time.Second)
	ui.Screenshot("phone-home")
	ui.Press("id:phone-tab-library")
	ui.Screenshot("phone-library")
	ui.Press("id:bar-open")
	ui.Screenshot("phone-player")
	ui.Press("id:np-cover")
	ui.Screenshot("phone-lyrics")
	pressPlaybackOption(ui, "np-playback-options", "queue")
	ui.Screenshot("phone-queue")
	ui.Back()
	ui.Advance(300 * time.Millisecond)
	ui.Back()
	ui.Advance(300 * time.Millisecond)
	ui.Press("id:open-settings")
	ui.WaitUntil(time.Second, func() bool { return a.settingsInMain })
	ui.Screenshot("phone-settings")
}

func TestPhoneTabsRestoreScroll(t *testing.T) {
	ui, a := startPhone(t)
	a.post(func() {
		for i := range 30 {
			a.mine = append(a.mine, music.Playlist{ID: fmt.Sprint(i), Name: fmt.Sprintf("Playlist %d", i)})
		}
		a.bump()
	})
	ui.Settle()
	ui.Press("id:phone-tab-library")
	ui.Scroll("id:phone-page-scroll", 400)
	offset := ui.Find("id:phone-page-scroll").Offset.Y
	if offset < 300 {
		t.Fatal("library did not scroll")
	}
	ui.Press("id:phone-tab-home")
	ui.Press("id:phone-tab-library")
	if restored := ui.Find("id:phone-page-scroll").Offset.Y; restored != offset {
		t.Fatalf("library scroll reset: %v, want %v", restored, offset)
	}
}

func TestPhoneLargeLibrary(t *testing.T) {
	ui, a := startPhone(t)
	tracks := make([]music.Track, 100)
	for i := range tracks {
		tracks[i] = music.Track{ID: fmt.Sprintf("large-%d", i), Name: fmt.Sprintf("Song %d", i)}
	}
	a.post(func() {
		a.phoneTab = phoneTabLibrary
		a.route.Set(route{page: pageBrowse, id: "songs"})
		a.browses["songs"] = &browseData{browse: &music.Browse{Title: "Songs", Sections: []music.Section{{Tracks: tracks}}}}
		a.bump()
	})
	ui.Settle()
	scroll := ui.Find("id:phone-page-scroll")
	ui.ScrollTo("id:phone-page-scroll", core.Point{Y: scroll.Content.Height - scroll.Frame.Size.Height})
	ui.Find(`label:"Song 99"`)
	more := ui.Find(fmt.Sprintf("label:%q", i18n.Tf("More: %s", "Song 99")))
	b := reviewBounds(more)
	if b.Origin.X+b.Size.Width > 390 || b.Size.Height < 48 {
		t.Fatalf("recycled row has invalid action bounds: %+v", b)
	}
	ui.Press(fmt.Sprintf("label:%q", i18n.Tf("More: %s", "Song 99")))
	if a.phoneTrack.ID != "large-99" {
		t.Fatal("virtualized row menu retained another song")
	}
}

func TestPhoneSystemBarsAndSheetGrip(t *testing.T) {
	ui, a := startPhone(t)
	if ui.StatusBar.Style != core.StatusBarDark {
		t.Fatal("light page needs dark system icons")
	}
	a.post(func() { reviewTrack(a) })
	ui.Settle()
	if ui.StatusBar.Style != core.StatusBarLight {
		t.Fatal("Now Playing needs light system icons")
	}
	pressPlaybackOption(ui, "np-playback-options", "queue")
	ui.Pan("id:phone-sheet-grip", core.Point{Y: 15}, core.Point{Y: 100})
	if a.phoneSheet.GetUntracked() != "" || !a.nowPlaying {
		t.Fatal("sheet grip did not close only the sheet")
	}
	ui.Press("id:np-close")
	if ui.StatusBar.Style != core.StatusBarDark {
		t.Fatal("closing Now Playing did not restore the system icons")
	}
}

func TestPhoneDiscProgressAndPausedIndicator(t *testing.T) {
	ui, a := startPhone(t)
	a.post(func() {
		reviewTrack(a)
		a.closeNowPlaying()
		a.pl.Hold(20 * time.Second)
		a.playRev.Update(func(n int) int { return n + 1 })
		a.tick.Update(func(n int) int { return n + 1 })
	})
	ui.Settle()

	ring := ui.Find("id:phone-disc-progress")
	strokes := 0
	for _, op := range ring.Drawing.Ops {
		if op.Kind == core.DrawStroke {
			strokes++
		}
	}
	if strokes != 2 {
		t.Fatalf("progress ring has %d strokes after playback progress, want 2", strokes)
	}
	if ui.Exists("id:phone-disc-paused") {
		t.Fatal("paused indicator shown while held playing")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "tone.wav")
	writeToneWAV(t, path)
	a.local.AddFolders(dir)
	ui.WaitUntil(2*time.Second, func() bool { return a.local.TrackCount() == 1 && !a.local.Scanning() && !a.homeBusy })
	res, err := a.local.Search("", music.SearchTracks, 0)
	if err != nil || len(res.Tracks) != 1 {
		t.Fatalf("imported tracks: %v, %v", res, err)
	}
	a.post(func() { a.playTracks(res.Tracks, 0) })
	ui.WaitUntil(2*time.Second, func() bool { return a.pl.Playing() && !a.pl.Loading() })
	ui.Settle()
	if ui.Exists("id:phone-disc-paused") {
		t.Fatal("paused indicator shown while playing")
	}
	ui.LongPress("id:bar-open")
	ui.WaitUntil(time.Second, func() bool { return !a.pl.Playing() })
	ui.Find("id:phone-disc-paused")
	ui.LongPress("id:bar-open")
	ui.WaitUntil(time.Second, func() bool { return a.pl.Playing() })
	if ui.Exists("id:phone-disc-paused") {
		t.Fatal("paused indicator remained after resuming playback")
	}
}

func TestPhoneLocalMusicEntriesVisibleOnDiscoverAndLibrary(t *testing.T) {
	ui, a := startPhone(t)
	dir := t.TempDir()
	writeToneWAV(t, filepath.Join(dir, "morning.wav"))
	writeToneWAV(t, filepath.Join(dir, "evening.wav"))
	a.local.AddFolders(dir)
	ui.WaitUntil(2*time.Second, func() bool { return a.local.TrackCount() == 2 && !a.local.Scanning() && !a.homeBusy })
	ui.Settle()

	for _, id := range []string{"phone-home-songs", "phone-home-albums", "phone-home-artists"} {
		phoneWithin(t, ui, id, 390, 844)
	}
	res, err := a.local.Search("", music.SearchTracks, 0)
	if err != nil || len(res.Tracks) != 2 {
		t.Fatalf("expected 2 local tracks, got %v, %v", res, err)
	}
	// Even after playing a song (when local.Home switches to Recently Played),
	// Discover must keep a direct entry to the local Songs list.
	a.local.Played(res.Tracks[0])
	a.post(a.reloadHome)
	ui.WaitUntil(2*time.Second, func() bool { return !a.homeBusy })
	ui.Settle()
	ui.Press("id:phone-home-songs")
	ui.WaitUntil(2*time.Second, func() bool { d := a.browses["songs"]; return d != nil && d.browse != nil })
	if r := a.route.GetUntracked(); r.page != pageBrowse || r.id != "songs" {
		t.Fatalf("expected local songs page from Discover, got %+v", r)
	}

	ui.Press("id:phone-tab-library")
	ui.Settle()
	for _, id := range []string{"phone-songs", "phone-albums", "phone-artists"} {
		phoneWithin(t, ui, id, 390, 844)
	}
	ui.Press("id:phone-songs")
	ui.WaitUntil(2*time.Second, func() bool { d := a.browses["songs"]; return d != nil && d.browse != nil })
	if r := a.route.GetUntracked(); r.page != pageBrowse || r.id != "songs" {
		t.Fatalf("expected local songs page from Library, got %+v", r)
	}
}

func TestPhonePlayerUnifiedMenuAndLyricsTapToggle(t *testing.T) {
	ui, a := startPhone(t)
	src := &phonePolishSource{Source: a.local, caps: map[string]bool{
		"comments": true, "addToPlaylist": true, "album": true, "artist": true,
	}}
	track := music.Track{
		ID: "menu-track", Source: src.Info().ID, Name: "风吹过的地方",
		Artists: []music.Artist{{ID: "ar-1", Name: "木听风"}},
		Album:   music.Album{ID: "al-1", Name: "风与木的诗"}, Duration: 180000,
	}
	a.post(func() {
		a.sources.items[src.Info().ID] = src
		a.active = src
		a.pl.Cue([]music.Track{track})
		a.pl.SetLyrics([]lyrics.Line{
			{At: 0, Text: "第一句歌词"},
			{At: 10 * time.Second, Text: "第二句歌词"},
		})
		a.pl.Hold(0)
		a.openNowPlaying()
		a.playRev.Update(func(n int) int { return n + 1 })
	})
	ui.Settle()

	// Cover <-> Lyrics toggle via tapping cover and tapping lyrics (line, header, empty).
	cover := reviewBounds(ui.Find("id:np-cover"))
	coverLyric := reviewBounds(ui.Find("id:np-cover-lyric"))
	if coverLyric.Origin.Y < cover.Origin.Y+cover.Size.Height {
		t.Fatalf("cover lyric should appear below the cover: cover=%+v lyric=%+v", cover, coverLyric)
	}
	if got := ui.Find("id:np-cover-lyric-text").Text; got != "第一句歌词" {
		t.Fatalf("cover lyric text = %q, want %q", got, "第一句歌词")
	}
	a.post(func() {
		a.pl.Hold(12 * time.Second)
		a.tick.Update(func(n int) int { return n + 1 })
	})
	ui.Settle()
	if got := ui.Find("id:np-cover-lyric-text").Text; got != "第二句歌词" {
		t.Fatalf("cover lyric text after seek = %q, want %q", got, "第二句歌词")
	}
	ui.Press("id:np-cover")
	ui.Find("id:lyrics-list")
	ui.Advance(time.Second)
	posBefore := a.pl.Position()
	ui.Press("id:lyric-line-1")
	ui.Find("id:np-cover")
	if a.pl.Position() != posBefore {
		t.Fatalf("tapping mobile lyric line sought playback from %v to %v", posBefore, a.pl.Position())
	}

	// Tapping blank header area above the first lyric line also switches back to cover.
	ui.Press("id:np-cover")
	ui.Find("id:lyrics-list")
	ui.Advance(time.Second)
	ui.Press("id:lyrics-header")
	ui.Find("id:np-cover")

	// Tapping empty lyrics area also switches back to cover.
	a.post(func() { a.pl.SetLyrics(nil); a.playRev.Update(func(n int) int { return n + 1 }) })
	ui.Settle()
	ui.Press("id:np-cover")
	ui.Find("id:lyrics-empty")
	ui.Press("id:lyrics-empty")
	ui.Find("id:np-cover")

	// Unified menu folds Lyrics, Comments, Up Next, Song Info, playback options, and track actions.
	ui.Press("id:np-playback-options")
	for _, id := range []string{
		"phone-toggle-lyrics", "np-comments", "playback-option-queue", "np-info",
		"playback-option-speed", "playback-option-timer", "playback-option-equalizer", "playback-option-crossfade",
		"phone-track-add", "phone-track-album", "phone-track-artist-ar-1",
	} {
		ui.Find("id:" + id)
	}
	ui.Press("id:phone-toggle-lyrics")
	ui.Find("id:lyrics-empty")

	ui.Press("id:np-playback-options")
	ui.Press("id:np-info")
	ui.Find("id:phone-copy-title")
	ui.Press("id:phone-sheet-close")

	ui.Press("id:np-playback-options")
	ui.Press("id:np-comments")
	ui.Settle()
	if a.nowPlaying {
		t.Fatal("opening comments from unified menu did not dismiss Now Playing")
	}
	if r := a.route.GetUntracked(); r.page != pageComments || r.id != track.ID {
		t.Fatalf("comments route = %+v, want pageComments for %q", r, track.ID)
	}
}

func TestPhonePlaylistAndLikedActionsEmphasizePlay(t *testing.T) {
	ui, a := startPhone(t)
	src := &phonePolishSource{Source: a.local, caps: map[string]bool{
		"liked": true, "playlists": true, "savePlaylist": true,
	}}
	track := music.Track{ID: "pl-1", Source: src.Info().ID, Name: "山风", Duration: 180000}
	pl := &music.Playlist{ID: "remote-1", Name: "秋日歌单", Tracks: []music.Track{track}, TrackCount: 1}
	a.post(func() {
		a.sources.items[src.Info().ID] = src
		a.active = src
		a.playlists[pl.ID] = &playlistData{playlist: pl}
		a.liked = []music.Track{track}
		a.route.Set(route{page: pagePlaylist, id: pl.ID, src: src.Info().ID})
		a.bump()
	})
	ui.Settle()

	play := ui.Find("id:phone-action-play")
	if play.Style.Background == 0 {
		t.Fatal("mobile playlist Play button should keep a prominent background")
	}
	if play.Frame.Size.Height != 38 {
		t.Fatalf("mobile playlist Play height = %g, want 38", play.Frame.Size.Height)
	}
	for _, id := range []string{"phone-action-shuffle", "playlist-keep-offline", "playlist-save"} {
		btn := ui.Find("id:" + id)
		if btn.Style.Background != 0 {
			t.Fatalf("secondary playlist action %s should not have a prominent background", id)
		}
		if btn.Frame.Size.Height != 38 || btn.Frame.Size.Width != 38 {
			t.Fatalf("secondary playlist action %s size = %+v, want 38x38", id, btn.Frame.Size)
		}
		if reviewBounds(btn).Origin.X <= reviewBounds(play).Origin.X {
			t.Fatalf("secondary playlist action %s should follow Play: play=%+v btn=%+v", id, reviewBounds(play), reviewBounds(btn))
		}
	}

	a.post(func() {
		a.route.Set(route{page: pageLiked, src: src.Info().ID})
		a.bump()
	})
	ui.Settle()

	likedPlay := ui.Find("id:phone-action-play")
	likedShuffle := ui.Find("id:phone-action-shuffle")
	if likedPlay.Style.Background == 0 || likedPlay.Frame.Size.Height != 38 {
		t.Fatalf("Liked Songs Play button style/height = bg:%v h:%g, want prominent 38pt", likedPlay.Style.Background, likedPlay.Frame.Size.Height)
	}
	if likedShuffle.Style.Background != 0 || likedShuffle.Frame.Size.Height != 38 {
		t.Fatalf("Liked Songs Shuffle button style/height = bg:%v h:%g, want unemphasized 38pt", likedShuffle.Style.Background, likedShuffle.Frame.Size.Height)
	}
}
