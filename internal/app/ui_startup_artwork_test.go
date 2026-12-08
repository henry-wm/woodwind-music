package app

import (
	"image/color"
	"sync"
	"testing"
	"time"

	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/HengWh/woodwind-music/internal/player"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type startupArtworkOutput struct {
	events player.NativeEvents
}

func (o *startupArtworkOutput) Open(_ string, _ bool, events player.NativeEvents) {
	o.events = events
}

func (*startupArtworkOutput) SetPaused(bool)     {}
func (*startupArtworkOutput) SetVolume(float64)  {}
func (*startupArtworkOutput) SetSpeed(float64)   {}
func (*startupArtworkOutput) Seek(time.Duration) {}
func (*startupArtworkOutput) Close()             {}

type startupLyricsSource struct {
	music.Source
	ready <-chan struct{}
}

func (s startupLyricsSource) Lyrics(string) (*music.Lyrics, error) {
	<-s.ready
	return &music.Lyrics{LRC: "[00:00.00]First lyric"}, nil
}

func TestStartupBufferingKeepsArtworkMounted(t *testing.T) {
	for _, layout := range []struct {
		name  string
		width core.Points
		os    core.OS
	}{
		{"phone", 390, core.OSAndroid},
		{"macos", 1500, core.OSMacOS},
		{"windows", 1500, core.OSWindows},
	} {
		t.Run(layout.name, func(t *testing.T) {
			a, ui, tracks := dailyReviewLayout(t, layout.width, layout.os)
			out := new(startupArtworkOutput)
			lyricsReady := make(chan struct{})
			releaseLyrics := sync.OnceFunc(func() { close(lyricsReady) })
			defer releaseLyrics()
			cover := music.FileURL(writeTestPNG(t, t.TempDir(), "cover.png", color.RGBA{R: 230, A: 255}))
			first := tracks[0]
			first.Album.ImageURL = cover
			a.post(func() {
				a.pl.Native = out
				a.pl.Source = func(string) music.Source {
					return startupLyricsSource{Source: a.local, ready: lyricsReady}
				}
				a.pl.CompleteLocal = nil
				a.playTracks([]music.Track{first}, 0)
			})
			ui.WaitUntil(3*time.Second, func() bool {
				return out.events.Loaded != nil && a.pl.Loading()
			})
			ui.Press("id:bar-open")
			ui.Advance(300 * time.Millisecond)
			if got := ui.Find("id:np-status").Text; got != "Buffering…" {
				t.Fatalf("startup status = %q, want Buffering…", got)
			}
			mini := artworkViews(ui.Find("id:bar-open"))
			full := artworkViews(ui.Find("id:np-cover"))
			if len(mini) != 1 || len(full) != 1 {
				t.Fatalf("expected one image in each player, got %d and %d", len(mini), len(full))
			}
			checkCovers := func(phase string) {
				t.Helper()
				for selector, want := range map[string]*nsgotest.View{
					"id:bar-open": mini[0],
					"id:np-cover": full[0],
				} {
					images := artworkViews(ui.Find(selector))
					if len(images) != 1 || images[0].ID != want.ID || images[0].Image.Source.URI != imageSource(cover).URI {
						t.Errorf("%s: %s replaced its artwork", phase, selector)
					}
				}
			}

			a.post(func() { out.events.Buffer(true) })
			ui.Advance(800 * time.Millisecond)
			checkCovers("during buffering")

			a.post(func() {
				station := music.Station{ID: "test", Name: "Test Radio"}
				a.pl.AttachRadio(radioName("local", station), func(got func([]music.Track)) {
					got(tracks[1:])
					a.playRev.Update(func(n int) int { return n + 1 })
				})
			})
			ui.WaitUntil(time.Second, func() bool {
				return len(a.pl.Queue()) == len(tracks) && ui.Exists("id:radio-leave")
			})
			checkCovers("when radio adds tracks")

			releaseLyrics()
			ui.WaitUntil(3*time.Second, func() bool {
				lines, loaded := a.pl.Lyrics()
				return loaded && len(lines) == 1
			})
			if !a.pl.Loading() {
				t.Fatal("audio finished buffering before lyrics loaded")
			}
			checkCovers("when lyrics finish loading")
			if layout.os != core.OSAndroid {
				ui.Find(`text:"First lyric"`)
			}

			a.post(func() { out.events.Loaded(time.Minute) })
			ui.WaitUntil(3*time.Second, func() bool { return !a.pl.Loading() })
			checkCovers("when audio finishes buffering")
			if ui.Exists("id:np-status") && ui.Find("id:np-status").Text == "Buffering…" {
				t.Fatal("player still shows buffering after audio loads")
			}
			if layout.os == core.OSAndroid {
				ui.Press("id:phone-toggle-lyrics")
				ui.Find(`text:"First lyric"`)
			}
		})
	}
}
