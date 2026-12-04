package app

import (
	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// musicSearchField owns the appearance of the music search inputs. The
// parent lays out its width and the input supplies the search behavior.
type musicSearchField struct {
	p               palette
	anchor          *core.Ref
	testID, clearID string
	input           core.Input
	onClear         func()
}

func (s musicSearchField) Render(*core.Scope) core.Node {
	p, input := s.p, s.input
	fill := blend(p.bg, p.text, .055)
	if p.hasBackdrop() {
		fill = p.surface
	}
	input.NoAutoCorrect = true
	input.Style = core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Height: core.Pt(30), FontSize: 13,
		Background: core.Transparent, Color: p.text, PlaceholderColor: p.faint}

	return core.View{Ref: s.anchor, TestID: s.testID, OnPress: func(core.PressEvent) { input.Ref.Focus() },
		Style: core.Style{
			Height: core.Pt(36), Direction: core.Row, AlignItems: core.AlignCenter,
			Gap: 8, Padding: core.Symmetric(0, 10), CornerRadius: 9, Background: fill, BackdropFilters: p.frostFilters(14),
			BorderWidth: 1, BorderColor: p.hairline, FocusWithin: &core.Style{BorderColor: p.accent},
		}, Children: []core.Node{
			icon(lucideSearch, 15, p.muted),
			input,
			core.Show{When: func() bool { return input.Value() != "" }, Then: func(*core.Scope) core.Node {
				return base.Button{TestID: s.clearID, Label: i18n.T("Clear Search"), NoFocus: true,
					OnPress: func(core.PressEvent) { s.onClear() },
					Style: core.Style{Width: core.Pt(24), Height: core.Pt(28), FlexShrink: core.NoShrink, CornerRadius: 6,
						AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Hover: &core.Style{Background: p.hover},
						Active: &core.Style{Background: p.press}},
					Children: []core.Node{icon(lucideX, 14, p.muted)}}
			}},
		}}
}
