package app

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func dropdownPopupStyle(p palette) core.Style {
	return core.Style{
		Background: ui.Alpha(p.popupBg, 1), BorderWidth: 1, BorderColor: p.popupBorder,
		CornerRadius: 10, Padding: core.All(4),
		ShadowColor: p.cardShade, ShadowRadius: 16, ShadowOffset: core.Point{Y: 6},
	}
}

type anchoredSelect base.Select

func (s anchoredSelect) Render(cx *core.Scope) core.Node {
	s.Placement, s.Offset, s.Margin = core.PlaceBottom, 6, 8
	node := base.Select(s).Render(cx)
	root, ok := node.(core.View)
	if !ok || s.Presentation == base.PresentSheet {
		return node
	}
	// NSGo v0.5.0 aligns the selected row over the trigger even when
	// Placement is set. Clear the popup overlay's cover anchor so NSGo
	// uses Placement while retaining the Select's selection and keyboard handling.
	for i, child := range root.Children {
		if popup, ok := child.(core.Show); ok && popup.Then != nil {
			render := popup.Then
			popup.Then = func(cx *core.Scope) core.Node {
				child := render(cx)
				if overlay, ok := child.(core.Overlay); ok && overlay.Cover != nil {
					overlay.Cover, overlay.CoverShown = nil, nil
					return overlay
				}
				return child
			}
			root.Children[i] = popup
		}
	}
	return root
}
