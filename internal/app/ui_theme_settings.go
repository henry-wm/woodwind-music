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
			}, " "),
			render: a.themeSettingsBlock,
		}},
	}
}

func (a *app) themeSettingsBlock(p palette) core.Node {
	current := normalizeThemeID(a.set.Theme)
	customURL, customAccent := a.customThemeInfo()
	hasCustom := customURL != ""
	customActive := a.set.UseCustomBackdrop && hasCustom
	backdropActive := customActive || current != themeDefault

	phone := a.settingsInMain && a.phoneLayout(a.cx)
	cols := core.GridTracks("repeat(4, minmax(0, 1fr))")
	if phone {
		cols = core.GridTracks("repeat(2, minmax(0, 1fr))")
	}

	sectionHeading := func(title, sub string) core.Node {
		var children []core.Node
		children = append(children, text(title, 12.5, core.FontWeightSemibold, p.text))
		if sub != "" {
			children = append(children, core.Text{Content: sub, Style: core.Style{FontSize: 11.5, Color: p.muted}})
		}
		return core.View{Style: core.Style{Direction: core.Column, Gap: 2}, Children: children}
	}

	var seasonCards []core.Node
	for _, pr := range seasonPresets {
		selected := !customActive && current == pr.id
		seasonCards = append(seasonCards, a.themePresetCard(p, pr, selected, phone))
	}

	classicCard := a.classicThemeCard(p, !customActive && current == themeDefault, phone)

	skinsSection := core.View{
		Style: core.Style{Direction: core.Column, Gap: 10},
		Children: []core.Node{
			sectionHeading(i18n.T("Skins"), i18n.T("Classic solid canvas or four seasonal backdrops with themed accents")),
			classicCard,
			core.View{
				Style: core.Style{
					Display:             core.DisplayGrid,
					Width:               core.Pct(100),
					GridTemplateColumns: cols,
					Gap:                 10,
					RowGap:              10,
				},
				Children: seasonCards,
			},
		},
	}

	frostSection := a.themeFrostControl(p, backdropActive, phone)
	customSection := a.themeCustomBackgroundSection(p, customURL, customAccent, hasCustom, customActive, phone)

	pad := core.Symmetric(14, 16)
	if phone {
		pad = core.Symmetric(12, 12)
	}
	return core.View{
		TestID: "settings-theme-picker",
		Style:  core.Style{Direction: core.Column, Gap: 18, Padding: pad},
		Children: []core.Node{
			skinsSection,
			core.View{Style: core.Style{Height: core.Pt(1), Background: p.hairline}},
			frostSection,
			core.View{Style: core.Style{Height: core.Pt(1), Background: p.hairline}},
			customSection,
		},
	}
}

func (a *app) themeFrostControl(p palette, backdropActive, phone bool) core.Node {
	level := a.set.frostLevel()
	valText := fmt.Sprintf("%d%%", level)
	if level == 0 {
		valText = i18n.T("Off")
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
		TestID: "settings-theme-frost",
		Label:  i18n.T("Frosted Glass"),
		Value: func() base.SliderValue {
			if a.themeRev != nil {
				a.themeRev.Get()
			}
			return base.SingleValue(float64(a.set.frostLevel()))
		},
		Min: func() float64 { return 0 },
		Max: func() float64 { return 100 },
		ValueText: func(v float64) string {
			n := clampThemeFrost(int(math.Round(v)))
			if n == 0 {
				return i18n.T("Off")
			}
			return fmt.Sprintf("%d%%", n)
		},
		OnChange: func(v base.SliderValue) {
			a.setThemeFrost(int(math.Round(v.End)))
		},
		OnChangeEnd: func(v base.SliderValue) {
			a.setThemeFrost(int(math.Round(v.End)))
		},
		Style:      core.Style{Width: core.Pct(100), Height: core.Pt(trackH)},
		TrackStyle: core.Style{Height: core.Pt(trackH)},
		IndicatorStyle: core.Style{
			Height:       core.Pt(barH),
			CornerRadius: barH / 2,
			Margin:       core.Edges{Top: barTop},
			Background:   p.press,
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
						TestID: "settings-theme-frost-value",
						Style: core.Style{
							Padding:      core.Symmetric(3, 8),
							CornerRadius: 999,
							Background:   p.hover,
							BorderWidth:  0.5,
							BorderColor:  p.hairline,
							FlexShrink:   0,
						},
						Children: []core.Node{text(valText, 11.5, core.FontWeightSemibold, p.text)},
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

func (a *app) themeCustomBackgroundSection(p palette, customURL string, customAccent core.Color, hasCustom, customActive, phone bool) core.Node {
	uploadLabel := i18n.T("Upload Background…")
	if hasCustom {
		uploadLabel = i18n.T("Replace Background…")
	}
	var actions []core.Node
	actions = append(actions, a.themeActionButton(p, "settings-theme-custom-upload", lucideImage, uploadLabel, !hasCustom, a.pickCustomThemeBackground))
	if hasCustom {
		actions = append(actions, a.themeActionButton(p, "settings-theme-custom-clear", lucideTrash, i18n.T("Remove"), false, a.clearCustomThemeBackground))
	}

	children := []core.Node{
		core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 10, Wrap: core.Wrap},
			Children: []core.Node{
				core.View{
					Style: core.Style{Direction: core.Column, Gap: 2, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(180)},
					Children: []core.Node{
						text(i18n.T("Custom Background"), 12.5, core.FontWeightSemibold, p.text),
						core.Text{
							Content: i18n.T("Use your own PNG, JPEG, or WebP image as the background (auto-matched accent)"),
							Style:   core.Style{FontSize: 11.5, Color: p.muted},
						},
					},
				},
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Wrap: core.Wrap}, Children: actions},
			},
		},
	}

	if hasCustom {
		preview := resolveThemePalette(themeDefault, p.dark, false, true, customURL, customAccent, a.set.frostLevel())
		borderColor := p.hairline
		borderWidth := core.Points(1)
		if customActive {
			borderColor = preview.accent
			borderWidth = 2
		}
		statusLabel := i18n.T("Tap to Apply")
		statusBg := p.hover
		statusFg := p.text
		var statusGrads []core.Gradient
		if customActive {
			statusLabel = i18n.T("Active")
			statusBg = preview.accent
			statusFg = preview.onAccent
			statusGrads = preview.accentGradient(135)
		}
		thumbW, thumbH := core.Points(84), core.Points(50)
		if phone {
			thumbW, thumbH = 72, 48
		}
		children = append(children, base.Button{
			TestID:   "settings-theme-custom-apply",
			Label:    i18n.T("Custom Background"),
			Selected: func() bool { return customActive },
			OnPress:  func(core.PressEvent) { a.activateCustomThemeBackground() },
			Style: core.Style{
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          12,
				Padding:      core.All(8),
				CornerRadius: 12,
				Background:   p.bg,
				BorderWidth:  borderWidth,
				BorderColor:  borderColor,
				Active:       &core.Style{Opacity: core.Alpha(0.88)},
			},
			Children: []core.Node{
				core.View{
					Style: core.Style{
						Width:        core.Pt(thumbW),
						Height:       core.Pt(thumbH),
						CornerRadius: 8,
						Overflow:     core.Hidden,
						Background:   preview.bg,
						FlexShrink:   0,
					},
					Children: []core.Node{
						core.Image{
							Source:     imageSource(customURL),
							ResizeMode: core.Cover,
							Style:      core.Style{Width: core.Pct(100), Height: core.Pct(100)},
						},
						core.View{
							Style: core.Style{
								Position:  core.Absolute,
								Top:       core.Pt(0),
								Right:     core.Pt(0),
								Bottom:    core.Pt(0),
								Left:      core.Pt(0),
								Gradients: preview.scrimGradients,
							},
						},
					},
				},
				core.View{
					Style: core.Style{Direction: core.Column, Gap: 3, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)},
					Children: []core.Node{
						core.Text{Content: i18n.T("Custom Background"), MaxLines: 1, Style: core.Style{FontSize: 12.5, FontWeight: core.FontWeightSemibold, Color: p.text}},
						core.Text{Content: i18n.T("Auto-matched accent with adjustable frosted glass"), MaxLines: 1, Style: core.Style{FontSize: 11, Color: p.muted}},
					},
				},
				core.View{
					Style: core.Style{
						Padding:      core.Symmetric(4, 10),
						CornerRadius: 999,
						Background:   statusBg,
						Gradients:    statusGrads,
						FlexShrink:   0,
					},
					Children: []core.Node{text(statusLabel, 11, core.FontWeightSemibold, statusFg)},
				},
			},
		})
	}

	return core.View{
		Style:    core.Style{Direction: core.Column, Gap: 10},
		Children: children,
	}
}

func (a *app) classicThemeCard(p palette, selected, phone bool) core.Node {
	preview := defaultPalette(p.dark)
	borderColor := p.hairline
	borderWidth := core.Points(1)
	if selected {
		borderColor = p.accent
		borderWidth = 2
	}
	swatchW, swatchH := core.Points(72), core.Points(42)
	if phone {
		swatchW, swatchH = 64, 42
	}
	var badge core.Node = core.Group{}
	if selected {
		badge = core.View{
			Style: core.Style{
				Padding:      core.Symmetric(3, 9),
				CornerRadius: 999,
				Background:   preview.accent,
				FlexShrink:   0,
			},
			Children: []core.Node{text(i18n.T("Active"), 10.5, core.FontWeightSemibold, preview.onAccent)},
		}
	}
	return base.Button{
		TestID:   "settings-theme-default",
		Label:    i18n.T(classicThemePreset.name),
		Selected: func() bool { return selected },
		OnPress:  func(core.PressEvent) { a.selectTheme(themeDefault) },
		Style: core.Style{
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			Gap:          12,
			Padding:      core.All(8),
			CornerRadius: 12,
			Background:   p.bg,
			BorderWidth:  borderWidth,
			BorderColor:  borderColor,
			Active:       &core.Style{Opacity: core.Alpha(0.88)},
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:        core.Pt(swatchW),
					Height:       core.Pt(swatchH),
					CornerRadius: 8,
					Background:   preview.bg,
					BorderWidth:  0.75,
					BorderColor:  preview.hairline,
					Overflow:     core.Hidden,
					Direction:    core.Row,
					FlexShrink:   0,
				},
				Children: []core.Node{
					core.View{Style: core.Style{Width: core.Pt(20), Height: core.Pct(100), Background: preview.sidebar, Borders: core.Edges{Right: 0.5}, BorderColor: preview.hairline}},
					core.View{
						Style: core.Style{FlexGrow: 1, Height: core.Pct(100), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.Symmetric(0, 8)},
						Children: []core.Node{
							core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pt(4), CornerRadius: 2, Background: preview.accent}},
						},
					},
				},
			},
			core.View{
				Style: core.Style{Direction: core.Column, Gap: 2, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)},
				Children: []core.Node{
					core.Text{Content: i18n.T(classicThemePreset.name), MaxLines: 1, Style: core.Style{FontSize: 12.5, FontWeight: core.FontWeightSemibold, Color: p.text}},
					core.Text{Content: i18n.T(classicThemePreset.desc), MaxLines: 1, Style: core.Style{FontSize: 11, Color: p.muted}},
				},
			},
			badge,
		},
	}
}

func (a *app) themeActionButton(p palette, testID string, svg *core.SVG, label string, primary bool, onPress func()) core.Node {
	bg, fg := p.hover, p.text
	var grads []core.Gradient
	if primary {
		bg, fg = p.accent, p.onAccent
		grads = p.accentGradient(135)
	}
	height := core.Points(30)
	if a.settingsInMain && a.phoneLayout(a.cx) {
		height = 38
	}
	return base.Button{
		TestID:  testID,
		Label:   label,
		OnPress: func(core.PressEvent) { onPress() },
		Style: core.Style{
			Height:         core.Pt(height),
			Padding:        core.Symmetric(0, 12),
			Gap:            6,
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			CornerRadius:   9,
			Background:     bg,
			Gradients:      grads,
			BorderWidth:    0.75,
			BorderColor:    p.hairline,
			Active:         &core.Style{Opacity: core.Alpha(0.84)},
		},
		Children: []core.Node{
			icon(svg, 13, fg),
			text(label, 12, core.FontWeightMedium, fg),
		},
	}
}

func (a *app) themePresetCard(p palette, pr themePreset, selected, phone bool) core.Node {
	preview := resolveThemePalette(pr.id, p.dark, phone, false, "", 0, a.set.frostLevel())

	var previewLayers []core.Node
	if len(preview.backdropBytes) > 0 {
		previewLayers = append(previewLayers,
			core.Image{
				Source:     core.ImageSource{Data: preview.backdropBytes},
				ResizeMode: core.Cover,
				Style: core.Style{
					Position: core.Absolute,
					Top:      core.Pt(0),
					Right:    core.Pt(0),
					Bottom:   core.Pt(0),
					Left:     core.Pt(0),
				},
			},
			core.View{
				Style: core.Style{
					Position:  core.Absolute,
					Top:       core.Pt(0),
					Right:     core.Pt(0),
					Bottom:    core.Pt(0),
					Left:      core.Pt(0),
					Gradients: preview.scrimGradients,
				},
			},
		)
	}

	var miniBarChildren []core.Node
	miniBarChildren = append(miniBarChildren,
		core.View{
			Style: core.Style{
				Width:        core.Pt(12),
				Height:       core.Pt(12),
				CornerRadius: 6,
				Background:   preview.accent,
				Gradients:    preview.accentGradient(135),
				FlexShrink:   0,
			},
		},
		core.View{
			Style: core.Style{FlexGrow: 1, Height: core.Pt(4), CornerRadius: 2, Background: preview.hairline},
			Children: []core.Node{
				core.View{
					Style: core.Style{
						Width:        core.Pct(64),
						Height:       core.Pt(4),
						CornerRadius: 2,
						Background:   preview.accent,
						Gradients:    preview.accentGradient(90),
					},
				},
			},
		},
	)
	if preview.thumbSVG != nil {
		miniBarChildren = append(miniBarChildren, icon(preview.thumbSVG, 13, preview.accent))
	}

	var topBadges []core.Node
	if selected {
		topBadges = append(topBadges, core.View{
			Style: core.Style{
				Padding:      core.Symmetric(2, 7),
				CornerRadius: 999,
				Background:   preview.accent,
				Gradients:    preview.accentGradient(135),
			},
			Children: []core.Node{text(i18n.T("Active"), 10, core.FontWeightSemibold, preview.onAccent)},
		})
	}

	previewLayers = append(previewLayers, core.View{
		Style: core.Style{
			Position:       core.Absolute,
			Top:            core.Pt(6),
			Right:          core.Pt(6),
			Bottom:         core.Pt(6),
			Left:           core.Pt(6),
			Direction:      core.Column,
			JustifyContent: core.JustifySpaceBetween,
		},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd}, Children: topBadges},
			core.View{
				Style: core.Style{
					Direction:    core.Row,
					AlignItems:   core.AlignCenter,
					Gap:          6,
					Padding:      core.Symmetric(4, 6),
					CornerRadius: 8,
					Background:   preview.playerBar,
					BorderWidth:  0.5,
					BorderColor:  preview.hairline,
				},
				Children: miniBarChildren,
			},
		},
	})

	borderColor := p.hairline
	borderWidth := core.Points(1)
	if selected {
		borderColor = p.accent
		borderWidth = 2
	}
	id := pr.id
	swatchH := core.Points(84)
	if phone {
		swatchH = 92
	}
	return base.Button{
		TestID:   "settings-theme-" + string(id),
		Label:    i18n.T(pr.name),
		Selected: func() bool { return selected },
		OnPress:  func(core.PressEvent) { a.selectTheme(id) },
		Style: core.Style{
			Direction:    core.Column,
			CornerRadius: 12,
			Overflow:     core.Hidden,
			Background:   p.bg,
			BorderWidth:  borderWidth,
			BorderColor:  borderColor,
			Active:       &core.Style{Opacity: core.Alpha(0.88)},
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:      core.Pct(100),
					Height:     core.Pt(swatchH),
					Background: preview.bg,
					Overflow:   core.Hidden,
				},
				Children: previewLayers,
			},
			core.View{
				Style: core.Style{Direction: core.Column, Gap: 2, Padding: core.Symmetric(8, 10)},
				Children: []core.Node{
					core.Text{Content: i18n.T(pr.name), MaxLines: 1, Style: core.Style{FontSize: 12, FontWeight: core.FontWeightSemibold, Color: p.text}},
					core.Text{Content: i18n.T(pr.desc), MaxLines: 1, Style: core.Style{FontSize: 10.5, Color: p.muted}},
				},
			},
		},
	}
}
