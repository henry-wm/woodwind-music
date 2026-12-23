package app

import (
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// settingsChoice uses the app's compact field and menu rather than the
// framework's form field. base.Select still owns keyboard and menu behavior.
type settingsChoice[T comparable] struct {
	palette      palette
	Touch        bool
	Options      []ui.Option[T]
	Value        func() T
	OnChange     func(T)
	Disabled     func() bool
	Label        string
	TestID       string
	Style        core.Style
	Presentation base.Presentation
}

func (s settingsChoice[T]) Render(cx *core.Scope) core.Node {
	p := s.palette
	chosen := -1
	for i, o := range s.Options {
		if o.Value == s.Value() {
			chosen = i
			break
		}
	}
	title := ""
	if chosen >= 0 {
		title = s.Options[chosen].Label
	}
	height := core.Points(26)
	itemHeight := core.Points(26)
	triggerPad := core.Symmetric(0, 9)
	if s.Touch {
		height = 36
		itemHeight = 40
		triggerPad = core.Symmetric(0, 8)
	}
	fieldStyle := core.Style{Height: core.Pt(height), BorderWidth: 1, BorderColor: p.hairline, CornerRadius: 6, Background: p.hover, Hover: &core.Style{Background: p.press}, FocusVisible: &core.Style{OutlineWidth: 3, OutlineColor: ui.Alpha(p.accent, .25)}}
	valueColor, align := p.text, core.TextAlignStart
	popupAlign := core.AlignStart
	if s.Touch {
		fieldStyle.BorderWidth = 0
		fieldStyle.CornerRadius = 8
		fieldStyle.Background = core.Transparent
		valueColor = p.muted
		align = core.TextAlignEnd
		popupAlign = core.AlignEnd
	}
	popupStyle := dropdownPopupStyle(p)
	listStyle := core.Style{MaxHeight: core.Pt(280)}
	if s.Presentation == base.PresentSheet {
		popupStyle = core.Style{Background: popupStyle.Background, CornerRadii: core.Corners{TopLeft: 20, TopRight: 20},
			Padding: core.All(12), PaddingEnv: core.EnvEdges{Left: core.EnvSafeArea, Right: core.EnvSafeArea, Bottom: core.EnvSafeArea}}
		listStyle.MaxHeight = core.Pt(360)
	} else if s.Touch {
		popupStyle.MinWidth = core.Pt(140)
	}
	triggerStyle := core.Style{FlexGrow: 1, Direction: core.Row, AlignItems: core.AlignCenter, Padding: triggerPad, Gap: 6}
	triggerTextStyle := core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: 13, Color: valueColor, TextAlign: align}
	if s.Touch {
		triggerTextStyle.FlexGrow = 0
	}
	return anchoredSelect{Label: s.Label, TestID: s.TestID, Disabled: s.Disabled, Presentation: s.Presentation, Align: popupAlign,
		Items: func() []base.SelectItem {
			items := make([]base.SelectItem, len(s.Options))
			for i, o := range s.Options {
				items[i] = base.SelectItem{Value: strconv.Itoa(i), Title: o.Label}
			}
			return items
		}, Value: func() *string {
			if chosen < 0 {
				return nil
			}
			v := strconv.Itoa(chosen)
			return &v
		}, OnChange: func(v *string) {
			if v != nil {
				if i, err := strconv.Atoi(*v); err == nil && i >= 0 && i < len(s.Options) && s.OnChange != nil {
					s.OnChange(s.Options[i].Value)
				}
			}
		},
		RootStyle: core.Style{FlexShrink: core.NoShrink}.Merge(s.Style),
		Style:     fieldStyle,
		Trigger: core.View{Style: triggerStyle, Children: []core.Node{
			core.Text{Content: title, MaxLines: 1, Style: triggerTextStyle},
			icon(lucideChevronDown, 11, p.muted),
		}},
		PopupStyle: popupStyle, BackdropStyle: core.Style{Background: core.RGBA(0x000000, .45)},
		ListStyle: listStyle,
		ItemStyle: core.Style{MinHeight: core.Pt(itemHeight), Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(4, 9), CornerRadius: 6,
			Focus: &core.Style{Background: p.accent, Color: p.onAccent}, Color: p.text},
		RenderItem: func(e base.SelectEntry) core.Node {
			check := core.Color(0)
			if e.Index == chosen {
				check = p.text
			}
			return core.View{TestID: s.TestID + "-" + strconv.Itoa(e.Index),
				Style: core.Style{FlexGrow: 1, Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7}, Children: []core.Node{
					core.View{Style: core.Style{Width: core.Pt(12), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{
						core.Show{When: func() bool { return check != 0 }, Then: func(*core.Scope) core.Node {
							return core.Icon{SVG: lucideCheck, Style: core.Style{Width: core.Pt(12), Height: core.Pt(12)}}
						}},
					}},
					core.Text{Content: e.Title, MaxLines: 1, Style: core.Style{FontSize: 13}},
				}}
		},
	}
}

// settingsSwitch keeps the same accent, size and contrast in both appearances.
type settingsSwitch struct {
	palette  palette
	Touch    bool
	Checked  func() bool
	OnChange func(bool)
	Disabled func() bool
	Label    string
	TestID   string
}

func (s settingsSwitch) Render(cx *core.Scope) core.Node {
	p := s.palette
	minHeight := core.Points(0)
	if s.Touch {
		minHeight = 34
	}
	return base.Switch{Checked: s.Checked, OnChange: s.OnChange, Disabled: s.Disabled, Label: s.Label, TestID: s.TestID,
		Style: core.Style{MinHeight: core.Pt(minHeight), JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink, Padding: core.Symmetric(4, 0),
			FocusVisible: &core.Style{OutlineWidth: 3, OutlineColor: ui.Alpha(p.accent, 0.25), CornerRadius: 12}},
		TrackStyle: core.Style{Width: core.Pt(32), Height: core.Pt(18), Padding: core.All(2), CornerRadius: 9,
			Background: p.press, Checked: &core.Style{Background: p.accent},
			Transition: core.Transition{Duration: 160 * time.Millisecond, Properties: core.TransitionBackground}},
		ThumbStyle: core.Style{Width: core.Pt(14), Height: core.Pt(14), CornerRadius: 7, Background: p.white,
			ShadowColor: core.RGBA(0x000000, 0.18), ShadowRadius: 1, ShadowOffset: core.Point{Y: 1},
			Checked:    &core.Style{Transform: core.Transform{TranslateX: 14}},
			Transition: core.Transition{Duration: 160 * time.Millisecond, Properties: core.TransitionTransform}},
	}
}
