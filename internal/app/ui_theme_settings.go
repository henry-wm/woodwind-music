package app

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/i18n"
)

func (a *app) themeSettingsGroup() settingsGroupDef {
	return settingsGroupDef{
		title: i18n.T("Theme & Skin"),
		blocks: []settingsBlockDef{{
			searchText: strings.Join([]string{
				i18n.T("Theme & Skin"),
				i18n.T("Skins"),
				i18n.T("Classic Default"),
				i18n.T("Spring · Sprout"),
				i18n.T("Summer · Breeze"),
				i18n.T("Autumn · Red Leaf"),
				i18n.T("Winter · Frost"),
				i18n.T("Frosted Glass"),
				i18n.T("Custom Background"),
				i18n.T("Upload Background…"),
				i18n.T("Replace Background…"),
			}, " "),
			render: a.themeSettingsBlock,
		}},
	}
}

func (a *app) themeSettingsBlock(p palette) core.Node {
	current := normalizeThemeID(a.set.Theme)
	customURL, _ := a.customThemeInfo()
	customActive := a.set.UseCustomBackdrop && customURL != ""
	backdropActive := customActive || current != themeDefault

	phone := a.settingsInMain && a.phoneLayout(a.cx)
	pad := core.Symmetric(14, 16)
	if phone {
		pad = core.All(12)
	}

	classic := defaultPalette(p.dark)
	classicPreview := core.View{
		Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Background: classic.bg, Direction: core.Row},
		Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pct(28), Height: core.Pct(100), Background: classic.sidebar, Borders: core.Edges{Right: 0.5}, BorderColor: classic.hairline}},
			core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
				Children: []core.Node{core.View{Style: core.Style{Width: core.Pct(64), Height: core.Pt(4), CornerRadius: 2, Background: classic.accent}}}},
		},
	}
	options := []core.Node{
		themeOptionRow(p, "settings-theme-default", i18n.T(classicThemePreset.name), i18n.T(classicThemePreset.desc),
			classicPreview, !customActive && current == themeDefault, func() { a.selectTheme(themeDefault) }),
	}
	for _, preset := range seasonPresets {
		source := core.ImageSource{Data: themeBackdropBytes(preset.season, p.dark, phone)}
		options = append(options, themeOptionRow(p, "settings-theme-"+string(preset.id), i18n.T(preset.name), i18n.T(preset.desc),
			themeOptionImage(source), !customActive && current == preset.id, func() { a.selectTheme(preset.id) }))
	}

	customLabel := i18n.T("Custom Background")
	if customURL == "" {
		options = append(options, themeOptionRow(p, "settings-theme-custom-upload", customLabel, i18n.T("Upload Background…"),
			icon(lucidePlus, 20, p.muted), false, a.pickCustomThemeBackground))
	} else {
		options = append(options, core.View{
			Style: core.Style{Direction: core.Column, Gap: 6},
			Children: []core.Node{
				themeOptionRow(p, "settings-theme-custom-apply", customLabel, "",
					themeOptionImage(imageSource(customURL)), customActive, a.activateCustomThemeBackground),
				core.View{
					Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd, Gap: 8, Wrap: core.Wrap},
					Children: []core.Node{
						a.settingsAction(p, i18n.T("Replace Background…"), "settings-theme-custom-upload", false, a.pickCustomThemeBackground),
						a.settingsAction(p, i18n.T("Remove"), "settings-theme-custom-clear", false, a.clearCustomThemeBackground),
					},
				},
			},
		})
	}

	return core.View{
		TestID: "settings-theme-picker",
		Style:  core.Style{Direction: core.Column, Gap: 14, Padding: pad},
		Children: []core.Node{
			core.View{
				TestID:   "settings-theme-options",
				Style:    core.Style{Direction: core.Column, Gap: 6},
				Children: options,
			},
			core.View{Style: core.Style{Height: core.Pt(1), Background: p.hairline}},
			core.Dynamic(func(cx *core.Scope) core.Node {
				return a.themeFrostControl(cx, p, backdropActive, phone)
			}),
		},
	}
}

func themeOptionImage(source core.ImageSource) core.Node {
	return core.Image{Source: source, ResizeMode: core.Cover, Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}}
}

func themeOptionRow(p palette, testID, title, subtitle string, preview core.Node, selected bool, onPress func()) core.Node {
	background, border := p.bg, p.hairline
	if selected {
		background, border = p.hover, p.accent
	}
	labels := []core.Node{core.Text{Content: title, MaxLines: 1, Style: core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, Color: p.text}}}
	if subtitle != "" {
		labels = append(labels, core.Text{Content: subtitle, MaxLines: 1, Style: core.Style{FontSize: 11, Color: p.muted}})
	}
	children := []core.Node{
		core.View{
			Style: core.Style{
				Width: core.Pt(72), Height: core.Pt(42), FlexShrink: 0, CornerRadius: 6, Overflow: core.Hidden,
				Background: p.hover, BorderWidth: 0.5, BorderColor: p.hairline,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			},
			Children: []core.Node{preview},
		},
		core.View{Style: core.Style{Direction: core.Column, Gap: 2, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: labels},
	}
	if selected {
		children = append(children, icon(lucideCheck, 16, p.accent))
	}
	return base.Button{
		TestID:   testID,
		Label:    title,
		Selected: func() bool { return selected },
		OnPress:  func(core.PressEvent) { onPress() },
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Padding: core.Symmetric(5, 8),
			CornerRadius: 9, Background: background, BorderWidth: 1, BorderColor: border,
			Hover: &core.Style{Background: p.hover}, Active: &core.Style{Background: p.press},
		},
		Children: children,
	}
}

func (a *app) themeFrostControl(cx *core.Scope, p palette, backdropActive, phone bool) core.Node {
	level := core.NewSignal(cx, a.set.frostLevel())
	formatLevel := func(level int) string {
		if level == 0 {
			return i18n.T("Off")
		}
		return fmt.Sprintf("%d%%", level)
	}
	roundLevel := func(v float64) int {
		return clampThemeFrost(int(math.Round(v)))
	}
	sub := i18n.T("Adjust blur and translucency over seasonal or custom backgrounds; drag to 0 to turn off")
	if !backdropActive {
		sub = i18n.T("Applies to seasonal skins and custom backgrounds")
	}

	trackH := core.Points(24)
	thumbSize := core.Points(14)
	barH := core.Points(5)
	if phone {
		trackH = 40
		thumbSize = 20
		barH = 6
	}
	barTop := (trackH - barH) / 2

	fillColor := p.accent
	var fillGrads []core.Gradient
	if backdropActive {
		fillGrads = p.accentGradient(90)
	} else {
		fillColor = p.muted
	}

	slider := base.Slider{
		TestID:      "settings-theme-frost",
		ThumbTestID: "settings-theme-frost-thumb",
		Label:       i18n.T("Frosted Glass"),
		Disabled:    func() bool { return !backdropActive },
		Value:       func() base.SliderValue { return base.SingleValue(float64(level.Get())) },
		Min:         func() float64 { return 0 },
		Max:         func() float64 { return 100 },
		Step:        func() float64 { return 1 },
		ValueText:   func(v float64) string { return formatLevel(roundLevel(v)) },
		OnChange: func(v base.SliderValue) {
			level.Set(roundLevel(v.End))
		},
		OnChangeEnd: func(v base.SliderValue) {
			// Applying the theme rebuilds settings, so wait for the gesture to end.
			a.setThemeFrost(roundLevel(v.End))
		},
		Style:      core.Style{Width: core.Pct(100), Height: core.Pt(trackH)},
		TrackStyle: core.Style{Height: core.Pt(trackH)},
		IndicatorStyle: core.Style{
			Height:       core.Pt(barH),
			CornerRadius: barH / 2,
			// Keep the thumb inside the track's hit area at both ends.
			Margin:     core.Edges{Top: barTop, Left: thumbSize / 2, Right: thumbSize / 2},
			Background: p.press,
		},
		RangeStyle: core.Style{
			Height:       core.Pt(barH),
			CornerRadius: barH / 2,
			Background:   fillColor,
			Gradients:    fillGrads,
		},
		ThumbStyle: core.Style{
			Width:        core.Pt(thumbSize),
			Height:       core.Pt(thumbSize),
			CornerRadius: thumbSize / 2,
			Background:   p.white,
			BorderWidth:  2,
			BorderColor:  fillColor,
			ShadowColor:  p.cardShade,
			ShadowRadius: 4,
		},
	}

	sectionOpacity := core.Alpha(1)
	if !backdropActive {
		sectionOpacity = core.Alpha(0.68)
	}

	return core.View{
		TestID: "settings-theme-frost-section",
		Style:  core.Style{Direction: core.Column, Gap: 8, Opacity: sectionOpacity},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 10},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Column, Gap: 2, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)},
						Children: []core.Node{
							text(i18n.T("Frosted Glass"), 12.5, core.FontWeightSemibold, p.text),
							core.Text{Content: sub, Style: core.Style{FontSize: 11.5, Color: p.muted}},
						},
					},
					core.View{
						Style: core.Style{
							Padding:      core.Symmetric(3, 8),
							CornerRadius: 999,
							Background:   p.hover,
							BorderWidth:  0.5,
							BorderColor:  p.hairline,
							FlexShrink:   0,
						},
						Children: []core.Node{core.Text{
							TestID:      "settings-theme-frost-value",
							ContentFunc: func() string { return formatLevel(level.Get()) },
							Style:       core.Style{FontSize: 11.5, FontWeight: core.FontWeightSemibold, Color: p.text},
						}},
					},
				},
			},
			slider,
			core.View{
				Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween},
				Children: []core.Node{
					text(i18n.T("Off"), 10.5, core.FontWeightNormal, p.faint),
					text("50%", 10.5, core.FontWeightNormal, p.faint),
					text("100%", 10.5, core.FontWeightNormal, p.faint),
				},
			},
		},
	}
}
