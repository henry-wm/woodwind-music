package app

import (
	"testing"
	"time"

	"github.com/HengWh/woodwind-music/internal/i18n"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func pressPlaybackOption(ui *nsgotest.App, trigger, option string) {
	ui.Press("id:" + trigger)
	ui.Press("id:playback-option-" + option)
}

func TestPlaybackOptionsAudioAdjustmentsAcrossLayouts(t *testing.T) {
	for _, tc := range []struct {
		name, trigger string
		width         core.Points
		os            core.OS
	}{
		{"desktop", "bar-playback-options", 880, core.OSMacOS},
		{"Android", "np-playback-options", 320, core.OSAndroid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
			var a *app
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a = newApp(cx)
				reviewTrack(a)
				if tc.os != core.OSAndroid {
					a.closeNowPlaying()
				}
				return a.view(cx)
			}, nsgotest.Size(tc.width, 568), nsgotest.Environment(core.Environment{OS: tc.os, Locale: "zh-CN", FontScale: 1.5, ReduceMotion: true,
				SafeArea: core.Edges{Top: 24, Bottom: 24}}))
			ui.WaitUntil(2*time.Second, func() bool { return !a.homeBusy })

			pressPlaybackOption(ui, tc.trigger, "crossfade")
			ui.Press("id:playback-crossfade")
			ui.Press("id:playback-crossfade-4")
			if a.set.Crossfade != 4 {
				t.Fatalf("crossfade is %d seconds, want 4", a.set.Crossfade)
			}
			ui.Press("id:playback-adjustment-close")

			ui.Press("id:" + tc.trigger)
			if got := ui.Find("id:playback-option-crossfade-value").Text; got != crossfadeLabel(4) {
				t.Fatalf("crossfade summary is %q", got)
			}
			ui.Press("id:playback-option-equalizer")
			ui.Press("id:playback-equalizer-preset")
			ui.Press("id:playback-equalizer-preset-1")
			if profile := a.equalizerProfile(); profile.Preset != "bass" || profile.Gains[0] != 7 {
				t.Fatalf("preset did not apply: %+v", profile)
			}
			ui.Find("id:playback-eq-0")
			ui.Scroll("id:playback-adjustment-scroll", 1000)
			if tc.os == core.OSAndroid {
				phoneWithin(t, ui, "playback-eq-9", tc.width, 568)
			} else {
				ui.Find("id:playback-eq-9")
			}
			thumb := "id:playback-eq-9 >> role:adjustable"
			if tc.os == core.OSAndroid {
				ui.Drag(thumb, core.Point{X: 30})
			} else {
				ui.Focus(thumb)
				ui.Key("right")
			}
			gain := a.equalizerProfile().Gains[9]
			if gain <= 0 {
				t.Fatalf("last equalizer band did not respond: %d dB", gain)
			}
			ui.Press("id:playback-adjustment-close")

			ui.Press("id:" + tc.trigger)
			if got := ui.Find("id:playback-option-equalizer-value").Text; got != i18n.T("Custom") {
				t.Fatalf("equalizer summary is %q", got)
			}
			saved := loadSettings(a.dir)
			profile := saved.Equalizer[a.audioRoute]
			if saved.Crossfade != 4 || profile.Preset != "custom" || profile.Gains[0] != 7 || profile.Gains[9] != gain {
				t.Fatalf("audio options were not applied and saved: crossfade=%d, equalizer=%+v", saved.Crossfade, a.equalizerProfile())
			}
		})
	}
}
