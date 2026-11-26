package app

import (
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
				i18n.T("Full-Screen Scenic"),
				i18n.T("Soft Atmosphere"),
				i18n.T("Custom Skin"),
				i18n.T("Spring · Blossoms"),
				i18n.T("Summer · Azure Coast"),
				i18n.T("Autumn · Crimson Maples"),
				i18n.T("Winter · Snow Pines"),
				i18n.T("Spring · Sprout"),
				i18n.T("Summer · Breeze"),
				i18n.T("Autumn · Red Leaf"),
				i18n.T("Winter · Frost"),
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
	if current.isCustom() && !hasCustom {
		current = themeDefault
	}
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

	renderGrid := func(presets []themePreset, gridCols core.GridTracks) core.Node {
		var cards []core.Node
		for _, pr := range presets {
			cards = append(cards, a.themePresetCard(p, pr, current == pr.id, customURL, customAccent))
		}
		return core.View{
			Style: core.Style{
				Display:             core.DisplayGrid,
				Width:               core.Pct(100),
				GridTemplateColumns: gridCols,
				Gap:                 10,
				RowGap:              10,
			},
			Children: cards,
		}
	}

	defaultPreset := themePreset{
		id:           themeDefault,
		season:       seasonNone,
		presentation: presentDefault,
		name:         i18n.N("Classic Default"),
		desc:         i18n.N("Clean solid surface"),
	}

	// Custom background action bar (upload / replace / remove).
	uploadLabel := i18n.T("Upload Background…")
	if hasCustom {
		uploadLabel = i18n.T("Replace Background…")
	}
	var customActions []core.Node
	customActions = append(customActions, a.themeActionButton(p, "settings-theme-custom-upload", lucideImage, uploadLabel, true, func() {
		target := themeCustomFull
		if current == themeCustomSoft {
			target = themeCustomSoft
		}
		a.pickCustomThemeBackground(target)
	}))
	if hasCustom {
		customActions = append(customActions, a.themeActionButton(p, "settings-theme-custom-clear", lucideTrash, i18n.T("Remove"), false, a.clearCustomThemeBackground))
	}

	customCols := core.GridTracks("repeat(2, minmax(0, 1fr))")
	customSection := core.View{
		Style: core.Style{Direction: core.Column, Gap: 8},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 10, Wrap: core.Wrap},
				Children: []core.Node{
					sectionHeading(i18n.T("Custom Skin"), i18n.T("Upload your own PNG, JPEG, or WebP background (auto-matched accent)")),
					core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: customActions},
				},
			},
			renderGrid(customSkinPresets, customCols),
		},
	}

	pad := core.Symmetric(14, 16)
	if phone {
		pad = core.Symmetric(12, 12)
	}
	return core.View{
		TestID: "settings-theme-picker",
		Style:  core.Style{Direction: core.Column, Gap: 16, Padding: pad},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Column, Gap: 8},
				Children: []core.Node{
					sectionHeading(i18n.T("Full-Screen Scenic"), i18n.T("Four seasonal illustrations with translucent frosted glass and themed seek thumb")),
					renderGrid(fullSeasonPresets, cols),
				},
			},
			core.View{
				Style: core.Style{Direction: core.Column, Gap: 8},
				Children: []core.Node{
					sectionHeading(i18n.T("Soft Atmosphere"), i18n.T("Real seasonal artwork softly blended along the top into a clean canvas")),
					renderGrid(softSeasonPresets, cols),
				},
			},
			customSection,
			core.View{
				Style: core.Style{Direction: core.Column, Gap: 8},
				Children: []core.Node{
					sectionHeading(i18n.T("Default"), ""),
					renderGrid([]themePreset{defaultPreset}, customCols),
				},
			},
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

func (a *app) themePresetCard(p palette, pr themePreset, selected bool, customURL string, customAccent core.Color) core.Node {
	// Preview reflects the current light/dark mode so users see exact day/night variants.
	preview := resolveThemePalette(pr.id, p.dark, false, customURL, customAccent)
	hasArt := pr.presentation != presentDefault && (len(preview.backdropBytes) > 0 || preview.backdropURL != "")

	var previewLayers []core.Node
	if hasArt {
		var src core.ImageSource
		if preview.backdropURL != "" {
			src = imageSource(preview.backdropURL)
		} else {
			src = core.ImageSource{Data: preview.backdropBytes}
		}
		blur := core.Points(0)
		if pr.presentation == presentSoft {
			blur = 2
		}
		previewLayers = append(previewLayers,
			core.Image{
				Source:     src,
				ResizeMode: core.Cover,
				BlurRadius: blur,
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
	} else if pr.id.isCustom() {
		previewLayers = append(previewLayers, core.View{
			Style: core.Style{
				Position:       core.Absolute,
				Top:            core.Pt(0),
				Right:          core.Pt(0),
				Bottom:         core.Pt(0),
				Left:           core.Pt(0),
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Gap:            4,
				Background:     p.hover,
			},
			Children: []core.Node{
				icon(lucideImage, 18, p.muted),
				text(i18n.T("Tap to Upload"), 10.5, core.FontWeightMedium, p.muted),
			},
		})
	}

	// Mini bar preview inside the swatch showing the accent gradient and seasonal thumb.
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
					Height:     core.Pt(78),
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
