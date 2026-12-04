package app

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/HengWh/woodwind-music/internal/i18n"
)

type playbackOption struct {
	id, label string
	icon      *core.SVG
	value     func() string
	disabled  func() bool
	action    func()
}

func (a *app) playbackOptions(phone bool) []playbackOption {
	queue := func() {
		if phone {
			a.openPhoneSheet("queue")
			return
		}
		a.openNowPlaying()
		a.npPane.Set(npPaneQueue)
	}
	adjust := func(kind string) func() {
		return func() { a.playbackAdjustment.Set(kind) }
	}
	return []playbackOption{
		{id: "queue", label: i18n.T("Up Next"), icon: lucideList, action: queue},
		{id: "speed", label: i18n.T("Playback Speed"), icon: lucide.Gauge(), action: adjust("speed"),
			disabled: a.speedUnavailable, value: func() string {
				if a.speedUnavailable() {
					return ""
				}
				a.speedRev.Get()
				return speedLabel(a.pl.Speed())
			}},
		{id: "timer", label: i18n.T("Sleep Timer"), icon: lucideTimer, action: a.openSleepDialog,
			value: func() string {
				if remaining := a.sleepCountdown(); remaining != "" {
					return remaining
				}
				return i18n.T("Off")
			}},
		{id: "equalizer", label: i18n.T("Equalizer"), icon: lucide.SlidersHorizontal(), action: adjust("equalizer"),
			value: func() string {
				a.rev.Get()
				current := a.equalizerProfile().Preset
				for _, preset := range equalizerPresets {
					if preset.id == current {
						return i18n.T(preset.label)
					}
				}
				return ""
			}},
		{id: "crossfade", label: i18n.T("Crossfade"), icon: lucide.AudioWaveform(), action: adjust("crossfade"),
			value: func() string {
				a.rev.Get()
				return crossfadeLabel(a.set.Crossfade)
			}},
	}
}

func (o playbackOption) accessibilityLabel() string {
	if o.value != nil {
		if value := o.value(); value != "" {
			return o.label + " · " + value
		}
	}
	return o.label
}

func (o playbackOption) row(p palette, font, iconSize core.Points) []core.Node {
	children := []core.Node{
		icon(o.icon, iconSize, p.muted),
		core.Text{Content: o.label, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: font, Color: p.text}},
	}
	if o.value != nil {
		children = append(children, core.Text{TestID: "playback-option-" + o.id + "-value", ContentFunc: o.value,
			Style: core.Style{FontSize: font - 1, Color: p.muted, FlexShrink: core.NoShrink}})
	}
	return children
}

func (a *app) playbackOptionsLabel() string {
	if remaining := a.sleepCountdown(); remaining != "" {
		return i18n.T("Playback Options") + " · " + i18n.Tf("Sleep timer · %s", remaining)
	}
	return i18n.T("Playback Options")
}

func (a *app) playbackOptionsFace(id string, size core.Points, color, accent core.Color) core.Node {
	return core.View{Style: core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{
		icon(lucideMore, size, color),
		core.Show{When: func() bool {
			a.sleepRev.Get()
			return a.pl.SleepRemaining() > 0
		}, Then: func(*core.Scope) core.Node {
			return core.View{TestID: id + "-timer-active", PointerEvents: core.PointerEventsNone, Style: core.Style{
				Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(-3), Width: core.Pt(6), Height: core.Pt(6), CornerRadius: 3, Background: accent}}
		}},
	}}
}

func (a *app) desktopPlaybackOptions(cx *core.Scope, id string, size core.Points, color core.Color, style core.Style) core.Node {
	p := a.palette(cx)
	var items []core.Node
	for _, o := range a.playbackOptions(false) {
		items = append(items, base.MenuItem{TestID: "playback-option-" + o.id, LabelFunc: o.accessibilityLabel,
			Disabled: o.disabled, OnSelect: o.action, Children: o.row(p, 13, 17),
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(37), Padding: core.Symmetric(5, 10),
				CornerRadius: 8, Hover: &core.Style{Background: p.hover}, Focus: &core.Style{Background: p.hover},
				Disabled: &core.Style{Opacity: core.Alpha(.5)}}})
	}
	return base.Menu{TestID: id, LabelFunc: a.playbackOptionsLabel, Trigger: a.playbackOptionsFace(id, size, color, p.accent),
		Placement: core.PlaceTop, Align: core.AlignCenter, Offset: 7, Margin: 8, Style: style, Children: items,
		PopupStyle: core.Style{MinWidth: core.Pt(260), Direction: core.Column, Padding: core.All(6), Background: p.sidebar, Color: p.text,
			CornerRadius: 12, BorderWidth: 1, BorderColor: p.hairline, ShadowColor: p.cardShade, ShadowRadius: 16, ShadowOffset: core.Point{Y: 6}}}
}

func (a *app) phonePlaybackOptions(cx *core.Scope, p palette) core.Node {
	children := []core.Node{core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter}, Children: []core.Node{
		core.Text{Content: i18n.T("Playback Options"), Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0),
			FontSize: phoneFontTitle, FontWeight: core.FontWeightSemibold, Color: p.text}},
		a.phoneIcon(p, "phone-sheet-close", i18n.T("Close"), lucideX, p.muted, func() { a.phoneSheet.Set("") }),
	}}}
	for _, o := range a.playbackOptions(true) {
		children = append(children, base.Button{TestID: "playback-option-" + o.id, LabelFunc: o.accessibilityLabel, Disabled: o.disabled,
			OnPress: func(core.PressEvent) {
				if o.id != "queue" {
					a.phoneSheet.Set("")
				}
				o.action()
			}, Children: o.row(p, phoneFontBody, 22),
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, MinHeight: core.Pt(52),
				FlexShrink: core.NoShrink, CornerRadius: 10, Active: &core.Style{Background: p.hover}, Disabled: &core.Style{Opacity: core.Alpha(.5)}}})
	}
	return core.Scroll{TestID: "phone-playback-options", Style: core.Style{MinHeight: core.Pt(0)}, StyleFunc: func() core.Style {
		safe := cx.Env().SafeArea()
		return core.Style{MaxHeight: core.Pt(max(0, cx.Env().Window().Height-safe.Top-safe.Bottom-74))}
	}, Children: children}
}

func (a *app) playbackAdjustmentDialog(p palette) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		kind := a.playbackAdjustment.Get()
		if kind == "" {
			return core.Group{}
		}

		phone := a.phoneLayout(cx)
		var title string
		var body core.Node
		switch kind {
		case "speed":
			title, body = i18n.T("Playback Speed"), a.playbackSpeedChoices(p, phone)
		case "equalizer":
			title, body = i18n.T("Equalizer"), a.playbackEqualizer(p, phone)
		case "crossfade":
			title = i18n.T("Crossfade")
			body = core.Dynamic(func(*core.Scope) core.Node {
				a.rev.Get()
				return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
					text(i18n.T("Overlap consecutive songs by up to 12 seconds"), 13, core.FontWeightNormal, p.muted),
					a.crossfadeChoice(p, phone, "playback-crossfade"),
				}}
			})
		}

		closeDialog := func() { a.playbackAdjustment.Set("") }
		scroll := core.Scroll{TestID: "playback-adjustment-scroll", Style: core.Style{MinHeight: core.Pt(0)}, StyleFunc: func() core.Style {
			reserve := core.Points(166)
			if phone {
				reserve = cx.Env().SafeArea().Top + 16
			}
			return core.Style{MaxHeight: core.Pt(max(0, cx.Env().Window().Height-reserve))}
		}, Children: []core.Node{body}}
		children := []core.Node{scroll}
		if phone {
			children = []core.Node{body}
		}
		panel := a.fitPhoneDialog(cx, p, ui.Dialog{Title: title, TestID: "playback-adjustment-" + kind,
			Open: func() bool { return a.playbackAdjustment.Get() == kind },
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					closeDialog()
				}
			},
			Children: children,
			Footer:   []core.Node{ui.Button{Text: i18n.T("Close"), Variant: ui.ButtonSecondary, TestID: "playback-adjustment-close", OnPress: closeDialog}},
		})
		if sheet, ok := panel.(base.Sheet); ok {
			scroll.Children = sheet.Children
			sheet.Children = []core.Node{scroll}
			return sheet
		}
		return panel
	})
}

func (a *app) playbackEqualizer(p palette, phone bool) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		a.rev.Get()
		var rows []core.Node
		for _, row := range a.equalizerRows(phone, core.Pt(200), "playback") {
			row.sub = ""
			rows = append(rows, core.View{Style: core.Style{MinHeight: core.Pt(36), FlexShrink: core.NoShrink,
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{row.info(p), row.control(p)}})
		}
		return core.View{Children: rows}
	})
}
