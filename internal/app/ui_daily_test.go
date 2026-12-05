package app

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func dailyReview(t *testing.T) (*app, *nsgotest.App, []music.Track) {
	t.Helper()
	return dailyReviewLayout(t, 1500, core.OSMacOS)
}

func dailyReviewLayout(t *testing.T, width core.Points, osType core.OS) (*app, *nsgotest.App, []music.Track) {
	t.Helper()
	t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "First Light.wav")
	writeToneWAV(t, path)
	wav, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	wav = append(wav[:44:44], bytes.Repeat(wav[44:], 60)...)
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	binary.LittleEndian.PutUint32(wav[40:], uint32(len(wav)-44))
	for _, name := range []string{"First Light", "Ocean Drive", "Evening Breeze"} {
		if err := os.WriteFile(filepath.Join(dir, name+".wav"), wav, 0600); err != nil {
			t.Fatal(err)
		}
	}
	idiom := core.IdiomDesktop
	if osType == core.OSAndroid {
		idiom = core.IdiomPhone
	}
	var a *app
	view := nsgotest.Start(t, func(cx *core.Scope) core.Node { a = newApp(cx); return a.view(cx) },
		nsgotest.Size(width, 820), nsgotest.Environment(core.Environment{OS: osType, Locale: "en", Idiom: idiom}))
	a.local.AddFolders(dir)
	view.WaitUntil(5*time.Second, func() bool { return a.local.TrackCount() == 3 && !a.local.Scanning() && !a.homeBusy })
	page, err := a.local.Browse("songs")
	if err != nil {
		t.Fatal(err)
	}
	tracks := page.Sections[0].Tracks
	a.post(func() {
		a.local.OnChange(nil)
		a.home = &music.Browse{Sections: []music.Section{{Title: "Recently Played", Tracks: tracks}}}
		a.homeChanged()
	})
	view.Settle()
	t.Cleanup(func() { a.post(a.pl.Clear); view.Settle() })
	return a, view, tracks
}

// Playback changes must refresh the card's button; it previously kept the initial Play action after starting.
func TestDailyPlaybackControls(t *testing.T) {
	a, view, tracks := dailyReview(t)
	view.Press("id:daily-play")
	view.WaitUntil(3*time.Second, func() bool { return a.pl.Playing() })
	view.Hover("id:daily-play")
	if view.Find("id:daily-play").Props.Label != "Pause" {
		t.Fatalf("the card did not follow playback: %q, current %v, queue %d, home %d", view.Find("id:daily-play").Props.Label, a.pl.Current(), len(a.pl.Queue()), len(a.home.Sections[0].Tracks))
	}
	if a.route.GetUntracked().page != pageHome || len(a.pl.Queue()) != len(tracks) {
		t.Fatal("the play button opened the card or lost its queue")
	}
	view.Press("id:daily-play")
	if a.pl.Playing() {
		t.Fatal("the card restarted the queue instead of pausing it")
	}
	if view.Find("id:daily-play").Props.Label != "Resume" {
		t.Fatal("paused playback was not reflected in the card")
	}
	view.Press("id:daily-play")
	view.WaitUntil(3*time.Second, func() bool { return a.pl.Playing() })
	view.Press("id:daily-pick-" + tracks[1].ID)
	view.WaitUntil(3*time.Second, func() bool { return a.currentID() == tracks[1].ID })
	if a.route.GetUntracked().page != pageHome {
		t.Fatal("a song pick opened the card")
	}
}

func TestPlayPauseKeepsArtworkMounted(t *testing.T) {
	for _, layout := range []struct {
		name, fullButton, dailyPaused, dailyPlaying string
		width                                       core.Points
		os                                          core.OS
	}{
		{"phone", "id:np-play-pause", "Play", "Pause", 390, core.OSAndroid},
		{"desktop", "id:np-controls >> id:play-pause", "Resume", "Playing", 1500, core.OSMacOS},
	} {
		t.Run(layout.name, func(t *testing.T) {
			a, ui, tracks := dailyReviewLayout(t, layout.width, layout.os)
			dir := t.TempDir()
			first := music.FileURL(writeTestPNG(t, dir, "first.png", color.RGBA{R: 230, A: 255}))
			second := music.FileURL(writeTestPNG(t, dir, "second.png", color.RGBA{B: 230, A: 255}))
			a.post(func() {
				tracks = slices.Clone(tracks)
				tracks[0].Album.ImageURL, tracks[1].Album.ImageURL = first, second
				section := a.home.Sections[0]
				section.MorePage, section.Tracks = "daily", tracks
				a.home = &music.Browse{Sections: []music.Section{section}}
				a.homeChanged()
				a.playTracks(tracks, 0)
			})
			if layout.os == core.OSAndroid {
				ui.WaitUntil(3*time.Second, func() bool { return a.video.request.GetUntracked() != nil })
				video := ui.FindMounted("id:android-audio")
				ui.Report(nsgotest.Event{Kind: nsgotest.EventLoad, ID: video.ID, Duration: time.Minute})
			}
			ui.WaitUntil(3*time.Second, func() bool {
				_, lyricsLoaded := a.pl.Lyrics()
				return a.pl.Playing() && !a.pl.Loading() && lyricsLoaded && a.tintDone[first]
			})

			checkToggle := func(button string, press func(string), daily bool, covers ...string) {
				t.Helper()
				before := make([][]*nsgotest.View, len(covers))
				for i, selector := range covers {
					before[i] = artworkViews(ui.Find(selector))
					if len(before[i]) == 0 {
						t.Fatalf("%s has no artwork", selector)
					}
				}
				for _, playing := range []bool{false, true} {
					press(button)
					if a.pl.Playing() != playing {
						t.Fatalf("%s did not change playback to %v", button, playing)
					}
					if daily {
						want := layout.dailyPaused
						if playing {
							want = layout.dailyPlaying
						}
						if got := ui.Find("id:daily-play").Props.Label; got != want {
							t.Errorf("daily play label = %q, want %q", got, want)
						}
					}
					for i, selector := range covers {
						if !slices.Equal(artworkViews(ui.Find(selector)), before[i]) {
							t.Errorf("%s remounted artwork with playing=%v", selector, playing)
						}
					}
				}
			}
			if layout.os == core.OSAndroid {
				checkToggle("id:bar-open", ui.LongPress, true, "id:bar-open", "id:daily")
			} else {
				checkToggle("id:play-pause", ui.Press, true, "id:bar-open", "id:daily")
			}
			ui.Press("id:bar-open")
			ui.Advance(time.Second)
			checkToggle(layout.fullButton, ui.Press, false, "id:np-cover")
			a.post(a.pl.Next)
			ui.WaitUntil(3*time.Second, func() bool {
				images := artworkViews(ui.Find("id:np-cover"))
				return len(images) == 1 && images[0].Image.Source.URI == imageSource(second).URI
			})
		})
	}
}

func artworkViews(view *nsgotest.View) []*nsgotest.View {
	if view.Kind == nsgotest.KindImage {
		return []*nsgotest.View{view}
	}
	var images []*nsgotest.View
	for _, child := range view.Children {
		images = append(images, artworkViews(child)...)
	}
	return images
}

// A card opens its full section, and a source-provided destination takes precedence.
func TestDailyNavigation(t *testing.T) {
	a, view, _ := dailyReview(t)
	view.Press("id:daily")
	if r := a.route.GetUntracked(); r.page != pageSection || r.query != "0" {
		t.Fatalf("opened %+v", r)
	}
	a.post(func() { a.home.Sections[0].MorePage = "songs"; a.open(route{page: pageHome}) })
	view.Settle()
	view.Press("id:daily")
	if r := a.route.GetUntracked(); r.page != pageBrowse || r.id != "songs" {
		t.Fatalf("opened %+v", r)
	}
}

// Only this card's queue drives its record; leaving Home and reduced motion stop its timer.
func TestDailyMotionFollowsItsQueue(t *testing.T) {
	a, view, tracks := dailyReview(t)
	a.post(func() { a.playTracks(tracks[:1], 0) })
	view.WaitUntil(3*time.Second, func() bool { return a.pl.Playing() })
	if playing, _ := a.dailyMotion(a.cx.Env()); playing {
		t.Fatal("a different queue animated this card")
	}
	view.Press("id:daily-play")
	view.WaitUntil(3*time.Second, func() bool { return a.pl.Playing() && len(a.pl.Queue()) == 3 })
	if playing, _ := a.dailyMotion(a.cx.Env()); !playing {
		t.Fatal("the card's queue did not drive its record")
	}
	view.Press("id:nav-liked")
	view.Advance(50 * time.Millisecond)
	if a.dailyTicking {
		t.Fatal("the hidden card kept its timer alive")
	}
	view.Press("id:nav-home")
	view.WaitUntil(time.Second, func() bool { return a.dailyTicking })
	view.SetEnvironment(core.Environment{OS: core.OSMacOS, Locale: "en", Idiom: core.IdiomDesktop, ReduceMotion: true})
	view.Advance(50 * time.Millisecond)
	view.Hover("id:daily")
	if a.dailyTicking {
		t.Fatal("reduced motion kept the record spinning")
	}
}

// Optional real-window captures cover the original card's responsive layout and both appearances.
func TestDailyUIShots(t *testing.T) {
	if os.Getenv("WOOD_WIND_DAILY_SHOTS") == "" {
		t.Skip("set WOOD_WIND_DAILY_SHOTS=1 to review the home card")
	}
	a, view, tracks := dailyReview(t)
	_, source, _, _ := runtime.Caller(0)
	art := filepath.Join(filepath.Dir(source), "..", "..", "assets", "woodwind-icon-anime", "woodwind-icon-anime-512.png")
	if _, err := os.Stat(art); err != nil {
		t.Fatal(err)
	}
	a.post(func() {
		for i := range tracks {
			tracks[i].Album.ImageURL = music.FileURL(art)
			tracks[i].Artists = []music.Artist{{Name: "Wood & Wind"}}
		}
		a.bump()
	})
	view.WaitUntil(3*time.Second, func() bool { return a.tintDone[music.FileURL(art)] && a.tints[music.FileURL(art)] != 0 })
	for _, dark := range []bool{false, true} {
		a.post(func() {
			appearance := core.AppearanceLight
			if dark {
				appearance = core.AppearanceDark
			}
			a.cx.SetAppearance(appearance)
		})
		view.Settle()
		for _, width := range []core.Points{1500, 1180, 880} {
			view.Resize(width, 820)
			view.HoverOut()
			view.Advance(time.Second)
			view.Screenshot(fmt.Sprintf("daily-%v-dark-%t", width, dark))
		}
	}
	view.Resize(1500, 820)
	view.Hover("id:daily")
	view.Advance(1200 * time.Millisecond)
	view.Screenshot("daily-hover")
	view.Press("id:daily-play")
	view.WaitUntil(3*time.Second, func() bool { return a.pl.Playing() })
	view.Advance(time.Second)
	view.Screenshot("daily-playing")
}

// Run creates the app outside its main window; using that app scope's zero width hid the cover stack.
func TestDailyUsesMainWindowSize(t *testing.T) {
	t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
	ui := nsgotest.StartApp(t, func(cx *core.Scope) {
		a := newApp(cx)
		sec := music.Section{Title: "Recently Played", Tracks: []music.Track{{ID: "one"}, {ID: "two"}, {ID: "three"}}}
		a.home = &music.Browse{Sections: []music.Section{sec}}
		cx.SetMainView(func(cx *core.Scope) core.Node { return a.featureCard(a.palette(cx), sec, "", 0, time.Unix(0, 0)) })
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Locale: "en", Idiom: core.IdiomDesktop}), nsgotest.Size(1180, 780))
	ui.Find("id:daily-stack")
	ui.Resize(880, 780)
	ui.Resize(1180, 780)
	ui.Find("id:daily-stack")
}
