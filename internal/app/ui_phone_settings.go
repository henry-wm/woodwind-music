package app

import (
	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"time"
)

// Settings starts with a vertical directory. Each category has its own page.
func (a *app) phoneSettings(cx *core.Scope, p palette, cats []settingsCatDef) core.Node {
	title := i18n.T("Settings")
	var headerAction core.Node
	var body []core.Node
	var dirRows []core.Node
	for i, cat := range cats {
		category := cat
		if a.settingsPage == "" {
			iconBadgeBg := p.accentSoft
			if iconBadgeBg == 0 {
				iconBadgeBg = p.hover
			}
			rowChildren := []core.Node{
				core.View{Style: core.Style{Width: core.Pt(34), Height: core.Pt(34), FlexShrink: core.NoShrink, CornerRadius: 10, Background: iconBadgeBg, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{icon(cat.icon, 18, p.accent)}},
				core.Text{Content: cat.label, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: phoneFontSong, FontWeight: core.FontWeightMedium, Color: p.text}},
			}
			if cat.badge != "" {
				rowChildren = append(rowChildren, settingsBadge(p, "phone-settings-badge-"+cat.id, cat.badge))
			}
			rowChildren = append(rowChildren, icon(lucideChevronRight, 18, p.faint))
			rowStyle := core.Style{MinHeight: core.Pt(60), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14, Padding: core.Symmetric(8, 14), Active: &core.Style{Background: p.hover}}
			if i < len(cats)-1 {
				rowStyle.Borders = core.Edges{Bottom: 1}
				rowStyle.BorderColor = p.hairline
			}
			dirRows = append(dirRows, base.Button{TestID: "phone-settings-" + cat.id, Label: cat.label,
				OnPress:  func(core.PressEvent) { a.settingsPage = category.id; a.bump() },
				Style:    rowStyle,
				Children: rowChildren,
			})
		} else if cat.id == a.settingsPage {
			title = cat.label
			if cat.headerAction != nil {
				headerAction = cat.headerAction(p)
			}
			for _, group := range cat.groups {
				if len(group.rows) > 0 || len(group.blocks) > 0 {
					body = append(body, a.settingsGroupCard(p, group))
				}
			}
		}
	}
	if len(dirRows) > 0 {
		cardBg, cardBorder := phoneSettingsCardSurface(p)
		body = append(body, core.View{Style: core.Style{
			Direction: core.Column, Background: cardBg, BorderWidth: 0.75, BorderColor: cardBorder,
			CornerRadius: 16, Overflow: core.Hidden, BackdropFilters: p.frostFilters(16),
		}, Children: dirRows})
	}
	key := "settings:" + a.settingsPage
	headerChildren := []core.Node{
		a.phoneIcon(p, "settings-back", i18n.T("Back"), lucideChevronLeft, p.text, a.backSettings),
		core.Text{Content: title, MaxLines: 1, Style: core.Style{FontSize: phoneFontTitle, FontWeight: core.FontWeightSemibold, Color: p.text, FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}},
	}
	if headerAction != nil {
		headerChildren = append(headerChildren, headerAction)
	}
	rootBg := p.bg
	if p.themed && p.popupBg != 0 {
		rootBg = p.popupBg
	}
	return core.View{TestID: "phone-settings", Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Direction: core.Column, Background: rootBg, BackdropFilters: p.frostFilters(26), PaddingEnv: core.EnvAll(core.EnvSafeArea)}, Children: []core.Node{
		core.View{Style: core.Style{MinHeight: core.Pt(56), FlexShrink: core.NoShrink, Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: core.Symmetric(0, 12)}, Children: headerChildren},
		core.Scroll{TestID: "settings-content", ContentOffset: core.Point{Y: a.scroll[key]}, ScrollEventThrottle: 80 * time.Millisecond,
			OnScroll: func(e core.ScrollEvent) { a.scroll[key] = e.Offset.Y }, OnScrollEnd: func(e core.ScrollEvent) { a.scroll[key] = e.Offset.Y },
			Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinHeight: core.Pt(0)}, Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Column, Padding: core.Edges{Top: 8, Left: 16, Right: 16, Bottom: 24}, Gap: 8}, Children: body},
			}},
	}}
}

func phoneSettingsCardSurface(p palette) (bg, border core.Color) {
	if p.themed {
		bg = p.trayBg
		if bg == 0 {
			bg = p.surface
		}
		border = p.popupBorder
		if border == 0 {
			border = p.hairline
		}
		return bg, border
	}
	return p.sidebar, p.hairline
}
