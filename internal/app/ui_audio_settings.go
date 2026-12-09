package app

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/HengWh/woodwind-music/internal/i18n"
)

const eqBands = 10

type eqGains [eqBands]int8

type equalizerProfile struct {
	Preset string  `json:"preset"`
	Gains  eqGains `json:"gains"`
}

type equalizerPreset struct {
	id, label string
	gains     eqGains
}

// Gains are ordered from 31 Hz to 16 kHz across the ten octave bands.
var equalizerPresets = [...]equalizerPreset{
	{"flat", i18n.N("Flat"), eqGains{}},
	{"bass", i18n.N("Bass Boost"), eqGains{7, 6, 4, 2}},
	{"vocal", i18n.N("Vocal"), eqGains{-3, -2, -1, 0, 2, 4, 4, 2, 0, -1}},
	{"treble", i18n.N("Treble Boost"), eqGains{0, 0, 0, 0, 0, 0, 1, 3, 5, 6}},
	{"bass-reducer", i18n.N("Bass Reducer"), eqGains{-6, -5, -4, -2, -1}},
	{"treble-reducer", i18n.N("Treble Reducer"), eqGains{0, 0, 0, 0, 0, 0, -1, -2, -4, -6}},
	{"acoustic", i18n.N("Acoustic"), eqGains{3, 3, 2, 1, 0, 1, 2, 3, 3, 2}},
	{"classical", i18n.N("Classical"), eqGains{3, 2, 1, 0, -1, -1, 0, 1, 2, 3}},
	{"dance", i18n.N("Dance"), eqGains{4, 5, 3, 0, -2, -1, 1, 2, 1, 0}},
	{"electronic", i18n.N("Electronic"), eqGains{4, 3, 1, 0, -2, -1, 1, 2, 4, 3}},
	{"hip-hop", i18n.N("Hip-Hop"), eqGains{5, 4, 2, -1, -1, 0, 2, 0, 1, 2}},
	{"jazz", i18n.N("Jazz"), eqGains{2, 2, 1, 1, -1, 0, 1, 2, 3, 2}},
	{"latin", i18n.N("Latin"), eqGains{3, 2, 1, 0, -1, 0, 1, 2, 3, 4}},
	{"pop", i18n.N("Pop"), eqGains{-1, 0, 1, 2, 3, 2, 1, 0, -1, -1}},
	{"r-and-b", i18n.N("R&B"), eqGains{4, 3, 2, 0, -1, 1, 2, 1, 0, 0}},
	{"rock", i18n.N("Rock"), eqGains{4, 3, 2, 0, -2, -1, 1, 3, 4, 3}},
	{"soft-rock", i18n.N("Soft Rock"), eqGains{2, 2, 1, 0, -1, 0, 1, 2, 1, -1}},
	{"spoken-word", i18n.N("Spoken Word"), eqGains{-6, -5, -3, -1, 1, 2, 4, 3, 0, -2}},
}

func equalizerPresetFor(id string) equalizerPreset {
	for _, preset := range equalizerPresets {
		if preset.id == id {
			return preset
		}
	}
	return equalizerPresets[0]
}

func (p equalizerPreset) profile() equalizerProfile {
	return equalizerProfile{Preset: p.id, Gains: p.gains}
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
		if selected.Preset != "" && selected.Preset != profile.Preset {
			return equalizerProfile{}
		}
		selected = profile
	}
	return selected
}

func (a *app) currentEqualizerPreset() equalizerPreset {
	return equalizerPresetFor(a.set.Equalizer.Preset)
}

func (a *app) setEqualizerPreset(id string) {
	preset := equalizerPresetFor(id)
	a.set.Equalizer = preset.profile()
	a.applyEqualizer(preset.gains)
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
	return settingsGroupDef{title: i18n.T("Equalizer"), rows: []settingsRowDef{a.equalizerRow(touch, "settings")}}
}

func (a *app) equalizerRow(touch bool, idPrefix string) settingsRowDef {
	label := i18n.T("Equalizer Preset")
	return settingsRowDef{
		label: label,
		control: func(p palette) core.Node {
			options := make([]ui.Option[string], 0, len(equalizerPresets))
			for _, preset := range equalizerPresets {
				options = append(options, ui.Option[string]{Value: preset.id, Label: i18n.T(preset.label)})
			}
			var presentation base.Presentation
			if touch {
				presentation = base.PresentSheet
			}
			return settingsChoice[string]{palette: p, Touch: touch, Presentation: presentation, Options: options,
				Value: func() string { return a.currentEqualizerPreset().id }, OnChange: a.setEqualizerPreset,
				Label: label, TestID: idPrefix + "-equalizer-preset", Style: core.Style{Width: core.Pt(160)}}
		},
	}
}
