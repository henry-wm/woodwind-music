package app

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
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
	icon      *core.SVG
}

// Gains are ordered from 31 Hz to 16 kHz across the ten octave bands.
var equalizerPresets = [...]equalizerPreset{
	{"flat", i18n.N("Flat"), eqGains{}, lucide.Minus()},
	{"bass", i18n.N("Bass Boost"), eqGains{7, 6, 4, 2}, lucide.TrendingUp()},
	{"vocal", i18n.N("Vocal"), eqGains{-3, -2, -1, 0, 2, 4, 4, 2, 0, -1}, lucide.MicVocal()},
	{"treble", i18n.N("Treble Boost"), eqGains{0, 0, 0, 0, 0, 0, 1, 3, 5, 6}, lucide.ChevronsUp()},
	{"bass-reducer", i18n.N("Bass Reducer"), eqGains{-6, -5, -4, -2, -1}, lucide.TrendingDown()},
	{"treble-reducer", i18n.N("Treble Reducer"), eqGains{0, 0, 0, 0, 0, 0, -1, -2, -4, -6}, lucide.ChevronsDown()},
	{"acoustic", i18n.N("Acoustic"), eqGains{3, 3, 2, 1, 0, 1, 2, 3, 3, 2}, lucide.Guitar()},
	{"classical", i18n.N("Classical"), eqGains{3, 2, 1, 0, -1, -1, 0, 1, 2, 3}, lucide.Piano()},
	{"dance", i18n.N("Dance"), eqGains{4, 5, 3, 0, -2, -1, 1, 2, 1, 0}, lucideDisc},
	{"electronic", i18n.N("Electronic"), eqGains{4, 3, 1, 0, -2, -1, 1, 2, 4, 3}, lucide.Zap()},
	{"hip-hop", i18n.N("Hip-Hop"), eqGains{5, 4, 2, -1, -1, 0, 2, 0, 1, 2}, lucide.BoomBox()},
	{"jazz", i18n.N("Jazz"), eqGains{2, 2, 1, 1, -1, 0, 1, 2, 3, 2}, lucide.Music2()},
	{"latin", i18n.N("Latin"), eqGains{3, 2, 1, 0, -1, 0, 1, 2, 3, 4}, lucide.PartyPopper()},
	{"pop", i18n.N("Pop"), eqGains{-1, 0, 1, 2, 3, 2, 1, 0, -1, -1}, lucide.Sparkles()},
	{"r-and-b", i18n.N("R&B"), eqGains{4, 3, 2, 0, -1, 1, 2, 1, 0, 0}, lucide.HeartPulse()},
	{"rock", i18n.N("Rock"), eqGains{4, 3, 2, 0, -2, -1, 1, 3, 4, 3}, lucide.Flame()},
	{"soft-rock", i18n.N("Soft Rock"), eqGains{2, 2, 1, 0, -1, 0, 1, 2, 1, -1}, lucide.Feather()},
	{"spoken-word", i18n.N("Spoken Word"), eqGains{-6, -5, -3, -1, 1, 2, 4, 3, 0, -2}, lucideMessageCircle},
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
	return settingsGroupDef{title: i18n.T("Equalizer"), blocks: []settingsBlockDef{{
		searchText: i18n.T("Equalizer Preset"),
		render: func(p palette) core.Node {
			return core.View{Style: core.Style{Padding: core.All(12)}, Children: []core.Node{a.equalizerPresetPicker(p, "settings")}}
		},
	}}}
}

func (a *app) equalizerPresetPicker(p palette, idPrefix string) core.Node {
	const radioGroup = "equalizer-preset-option"
	id := idPrefix + "-equalizer-preset"
	choices := make([]core.Node, 0, len(equalizerPresets))
	for _, preset := range equalizerPresets {
		label := i18n.T(preset.label)
		glyph := core.Icon{SVG: preset.icon, Style: core.Style{
			Width: core.Pt(17), Height: core.Pt(17), Color: p.muted,
			GroupStyle: &core.GroupStyle{Name: radioGroup, Checked: &core.Style{Color: p.accent}},
		}}
		ring := core.View{Style: core.Style{
			Width: core.Pt(14), Height: core.Pt(14), CornerRadius: 7, BorderWidth: 1, BorderColor: p.muted,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			GroupStyle: &core.GroupStyle{Name: radioGroup, Checked: &core.Style{BorderColor: p.accent}},
		}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(6), Height: core.Pt(6), CornerRadius: 3, Background: p.accent,
				Display: core.DisplayNone, GroupStyle: &core.GroupStyle{Name: radioGroup, Checked: &core.Style{Display: core.DisplayFlex}}}},
		}}
		choices = append(choices, base.Radio{
			TestID: id + "-" + preset.id,
			Label:  label,
			Checked: func() bool {
				a.rev.Get()
				return a.currentEqualizerPreset().id == preset.id
			},
			OnChange: func(bool) { a.setEqualizerPreset(preset.id) },
			Style: core.Style{
				Group: radioGroup, Direction: core.Column, Gap: 4, MinHeight: core.Pt(52), Padding: core.Symmetric(7, 8),
				CornerRadius: 10, BorderWidth: 1, BorderColor: p.hairline,
				Hover:        &core.Style{Background: p.hover},
				Active:       &core.Style{Background: p.press},
				Selected:     &core.Style{Background: ui.Alpha(p.accent, .12), BorderColor: p.accent},
				FocusVisible: &core.Style{OutlineWidth: 2, OutlineColor: p.accent},
			},
			Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween},
					Children: []core.Node{glyph, ring}},
				text(label, 12, core.FontWeightMedium, p.text),
			},
		})
	}
	return base.RadioGroup{TestID: id, Label: i18n.T("Equalizer Preset"), Children: choices,
		Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: "repeat(3, minmax(0, 1fr))", Width: core.Pct(100), Gap: 8}}
}
