package app

import (
	"strconv"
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
			ui.Find("id:playback-equalizer-preset")
			if ui.Exists("id:playback-adjustment-scroll >> role:adjustable") {
				t.Fatal("playback equalizer still shows band sliders")
			}
			ui.Press("id:playback-equalizer-preset")
			ui.Press("id:playback-equalizer-preset-1")
			if profile := a.set.Equalizer; profile.Preset != "bass" || profile.Gains[0] != 7 {
				t.Fatalf("existing preset did not apply: %+v", profile)
			}

			ui.Press("id:playback-equalizer-preset")
			ui.Scroll("role:listbox", 1000)
			lastOption := "playback-equalizer-preset-17"
			spokenWord := i18n.T("Spoken Word")
			ui.Find("id:" + lastOption + " >> text:" + strconv.Quote(spokenWord))
			if tc.os == core.OSAndroid {
				phoneWithin(t, ui, lastOption, tc.width, 568)
			}
			ui.Press("id:" + lastOption)
			ui.Press("id:playback-adjustment-close")

			ui.Press("id:" + tc.trigger)
			if got := ui.Find("id:playback-option-equalizer-value").Text; got != spokenWord {
				t.Fatalf("equalizer summary = %q, want %q", got, spokenWord)
			}
			saved := loadSettings(a.dir)
			want := equalizerProfile{Preset: "spoken-word", Gains: eqGains{-6, -5, -3, -1, 1, 2, 4, 3, 0, -2}}
			if saved.Crossfade != 4 || a.set.Equalizer != want || saved.Equalizer != want {
				t.Fatalf("audio options were not applied and saved: crossfade=%d, equalizer=%+v, saved=%+v", saved.Crossfade, a.set.Equalizer, saved.Equalizer)
			}

			ui.Back()
			if tc.os == core.OSAndroid {
				ui.Back()
				ui.Press("id:phone-tab-library")
			}
			ui.Press("id:open-settings")
			category := "settings-nav-playback"
			if tc.os == core.OSAndroid {
				category = "phone-settings-playback"
			}
			ui.Press("id:" + category)
			ui.Find("id:settings-equalizer-preset >> text:" + strconv.Quote(spokenWord))
			if ui.Exists("id:settings-content >> role:adjustable") {
				t.Fatal("playback settings still show equalizer band sliders")
			}
			ui.Press("id:settings-equalizer-preset")
			ui.Scroll("role:listbox", -1000)
			ui.Press("id:settings-equalizer-preset-0")
			if got := loadSettings(a.dir).Equalizer; got != (equalizerProfile{Preset: "flat"}) {
				t.Fatalf("settings did not save the flat preset: %+v", got)
			}
		})
	}
}
