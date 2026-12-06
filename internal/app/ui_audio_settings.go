package app

import (
	"fmt"
	"strconv"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/HengWh/woodwind-music/internal/i18n"
)

const eqBands = 10

var eqFrequencies = [eqBands]int{31, 62, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}

type eqGains [eqBands]int8

type equalizerProfile struct {
	Preset string  `json:"preset"`
	Gains  eqGains `json:"gains"`
}

var equalizerPresets = []struct {
	id, label string
	gains     eqGains
}{
	{"flat", "Flat", eqGains{}},
	{"bass", "Bass Boost", eqGains{7, 6, 4, 2}},
	{"vocal", "Vocal", eqGains{-3, -2, -1, 0, 2, 4, 4, 2, 0, -1}},
	{"treble", "Treble Boost", eqGains{0, 0, 0, 0, 0, 0, 1, 3, 5, 6}},
	{"custom", "Custom", eqGains{}},
}

// migrateEqualizer keeps the old default, or a profile shared by all saved
// devices. Conflicting device profiles have no single default.
func migrateEqualizer(profiles map[string]equalizerProfile) equalizerProfile {
	if profile := profiles[""]; profile.Preset != "" {
		return profile
	}
	var selected equalizerProfile
	for _, profile := range profiles {
		if profile.Preset == "" {
			continue
		}
		if selected.Preset != "" && selected != profile {
			return equalizerProfile{}
		}
		selected = profile
	}
	return selected
}

func (a *app) equalizerProfile() equalizerProfile {
	if profile := a.set.Equalizer; profile.Preset != "" {
		return profile
	}
	return equalizerProfile{Preset: "flat"}
}

func (a *app) setEqualizerProfile(profile equalizerProfile) {
	a.set.Equalizer = profile
	a.applyEqualizer(profile.Gains)
	a.set.save()
	a.bump()
}

func (a *app) applyEqualizer(gains eqGains) {
	if a.sequence != nil {
		a.sequence.setEqualizer(gains)
	}
}

func crossfadeLabel(seconds int) string {
	if seconds == 0 {
		return i18n.T("Off")
	}
	return i18n.Tf("%d s", seconds)
}

func (a *app) crossfadeControl(p palette) core.Node {
	return a.crossfadeChoice(p, a.settingsInMain && a.phoneLayout(a.cx), "settings-crossfade")
}

func (a *app) crossfadeChoice(p palette, touch bool, id string) core.Node {
	var options []ui.Option[int]
	for sec := 0; sec <= 12; sec++ {
		options = append(options, ui.Option[int]{Value: sec, Label: crossfadeLabel(sec)})
	}
	return settingsChoice[int]{palette: p, Touch: touch,
		Options: options, Value: func() int { return a.set.Crossfade }, OnChange: func(seconds int) {
			a.set.Crossfade = seconds
			a.pl.RefreshTransitions()
			a.set.save()
			a.bump()
		}, Label: i18n.T("Crossfade"), TestID: id, Style: core.Style{Width: core.Pt(140)}}
}

func (a *app) equalizerSettings() settingsGroupDef {
	touch := a.settingsInMain && a.phoneLayout(a.cx)
	width := core.Pt(200)
	if touch {
		width = core.Pct(100)
	}
	return settingsGroupDef{title: i18n.T("Equalizer"), rows: a.equalizerRows(touch, width, "settings")}
}

func (a *app) equalizerRows(touch bool, width core.Length, idPrefix string) []settingsRowDef {
	rows := []settingsRowDef{{
		label: i18n.T("Equalizer Preset"), sub: i18n.T("Use a 10-band equalizer profile for playback"),
		control: func(p palette) core.Node { return a.equalizerPresetChoice(p, touch, idPrefix+"-equalizer-preset") },
	}}
	for band, hz := range eqFrequencies {
		label := fmt.Sprintf("%d Hz", hz)
		rows = append(rows, settingsRowDef{label: label, small: true,
			control: func(p palette) core.Node { return a.equalizerBandControl(p, band, label, width, idPrefix) }})
	}
	return rows
}

func (a *app) equalizerPresetChoice(p palette, touch bool, id string) core.Node {
	var options []ui.Option[string]
	for _, preset := range equalizerPresets {
		options = append(options, ui.Option[string]{Value: preset.id, Label: i18n.T(preset.label)})
	}
	return settingsChoice[string]{palette: p, Touch: touch,
		Options: options, Value: func() string { return a.equalizerProfile().Preset }, OnChange: func(id string) {
			for _, preset := range equalizerPresets {
				if id == preset.id {
					profile := equalizerProfile{Preset: id, Gains: preset.gains}
					if id == "custom" {
						profile.Gains = a.equalizerProfile().Gains
					}
					a.setEqualizerProfile(profile)
					break
				}
			}
		}, Label: i18n.T("Equalizer Preset"), TestID: id, Style: core.Style{Width: core.Pt(160)}}
}

func (a *app) equalizerBandControl(p palette, band int, label string, width core.Length, idPrefix string) core.Node {
	val := core.NewSignal(a.cx, int(a.equalizerProfile().Gains[band]))
	update := func(v float64) equalizerProfile {
		gain := min(12, max(-12, int(v)))
		val.Set(gain)
		profile := a.equalizerProfile()
		profile.Preset = "custom"
		profile.Gains[band] = int8(gain)
		return profile
	}
	return core.View{Style: core.Style{Width: width, Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12},
		Children: []core.Node{base.Slider{
			TestID: idPrefix + "-eq-" + strconv.Itoa(band), Label: label,
			Value: func() base.SliderValue { return base.SingleValue(float64(val.Get())) },
			Min:   func() float64 { return -12 }, Max: func() float64 { return 12 }, Step: func() float64 { return 1 },
			ValueText:      func(v float64) string { return fmt.Sprintf("%+d dB", int(v)) },
			OnChange:       func(v base.SliderValue) { a.applyEqualizer(update(v.End).Gains) },
			OnChangeEnd:    func(v base.SliderValue) { a.setEqualizerProfile(update(v.End)) },
			Style:          core.Style{FlexGrow: 1, MinWidth: core.Pt(48), Height: core.Pt(32)},
			TrackStyle:     core.Style{Height: core.Pt(32)},
			IndicatorStyle: core.Style{Height: core.Pt(4), Margin: core.Edges{Top: 14, Left: 6, Right: 6}, CornerRadius: 2, Background: p.press},
			RangeStyle:     core.Style{Height: core.Pt(4), CornerRadius: 2, Background: p.accent},
			ThumbStyle: core.Style{Width: core.Pt(12), Height: core.Pt(12), CornerRadius: 6, Background: p.text,
				FocusVisible: &core.Style{OutlineColor: p.accent, OutlineWidth: 2}},
		}, core.Dynamic(func(*core.Scope) core.Node {
			return core.Text{Content: fmt.Sprintf("%+d dB", val.Get()), MaxLines: 1,
				Style: core.Style{FontSize: 11, Width: core.Pt(56), Color: p.muted, TextAlign: core.TextAlignEnd}}
		})}}
}
