package app

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/HengWh/woodwind-music/internal/music"
)

func TestQueueEditingAcrossLayouts(t *testing.T) {
	for _, platform := range []core.OS{core.OSMacOS, core.OSAndroid} {
		t.Run(string(platform), func(t *testing.T) {
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
			width, pane := core.Points(1180), "desktop-queue"
			if platform == core.OSAndroid {
				width, pane = 390, "phone-queue"
			}
			var a *app
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a = newApp(cx)
				tracks := []music.Track{
					{ID: "one", Name: "First", Source: "plugin"},
					{ID: "two", Name: "Second", Source: "other-plugin"},
					{ID: "three", Name: "Third", Source: "plugin"},
				}
				a.pl.Cue(tracks)
				p := a.palette(cx)
				if platform == core.OSAndroid {
					a.openPhoneSheet("queue")
					return core.Group{a.phoneSheets(cx, p), a.nameDialog(cx, p)}
				}
				return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}, Children: []core.Node{
					a.queuePane(cx, p.text), a.nameDialog(cx, p),
				}}
			}, nsgotest.Size(width, 780), nsgotest.Environment(core.Environment{OS: platform, Locale: "en"}))
			id := func(suffix string) string { return "id:" + pane + "-" + suffix }
			order := func(want ...string) {
				t.Helper()
				var got []string
				for _, tr := range a.pl.OrderedQueue() {
					got = append(got, tr.ID)
				}
				if !slices.Equal(got, want) {
					t.Fatalf("queue order %v, want %v", got, want)
				}
			}

			step := core.Points(56)
			if platform == core.OSAndroid {
				step = reviewBounds(ui.Find(id("1"))).Size.Height
			}
			ui.Drag(id("2-drag"), core.Point{Y: -step})
			order("one", "three", "two")
			ui.Press(id("2-actions"))
			ui.Press(id("2-remove"))
			order("one", "three")
			if a.pl.Current().ID != "one" {
				t.Fatal("editing another entry replaced the current track")
			}

			ui.Press(id("save"))
			ui.Type("id:playlist-name", "Saved queue")
			ui.Press("id:name-save")
			ui.WaitUntil(2*time.Second, func() bool {
				lists, _ := a.local.Playlists()
				return len(lists) == 1
			})
			lists, _ := a.local.Playlists()
			list, err := a.local.Playlist(lists[0].ID)
			if err != nil || list.Name != "Saved queue" || list.TrackCount != 2 || list.Tracks[0].ID != "one" || list.Tracks[1].ID != "three" {
				t.Fatalf("saved queue: %+v, %v", list, err)
			}
			if platform == core.OSAndroid {
				a.post(func() { a.openPhoneSheet("queue") })
				ui.Settle()
			}
			ui.Press(id("clear"))
			order()
			if _, err := os.Stat(a.sessionPath()); !os.IsNotExist(err) {
				t.Fatalf("cleared queue left a restorable session: %v", err)
			}
		})
	}
}
