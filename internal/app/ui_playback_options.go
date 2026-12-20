package app

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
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
				return i18n.T(a.currentEqualizerPreset().label)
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
	a.playRev.Get()
	a.rev.Get()
	tr := a.pl.Current()
	var src music.Source
	if tr != nil {
		src = a.sourceByID(tr.Source)
		if tr.Source == "" {
			src = a.source()
		}
	}
	can := func(cap string) bool { return src != nil && src.Can(cap) }
	canAdd := tr != nil && src == a.source() && can("addToPlaylist")
	rowStyle := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, MinHeight: core.Pt(52),
		FlexShrink: core.NoShrink, CornerRadius: 10, Active: &core.Style{Background: p.hover}, Disabled: &core.Style{Opacity: core.Alpha(.5)}}
	actionRow := func(id, label string, svg *core.SVG, action func()) core.Node {
		return base.Button{TestID: id, Label: label, OnPress: func(core.PressEvent) { action() }, Style: rowStyle, Children: []core.Node{
			icon(svg, 22, p.muted),
			core.Text{Content: label, MaxLines: 1, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: phoneFontBody, Color: p.text}},
		}}
	}
	divider := func() core.Node {
		return core.View{Style: core.Style{Height: core.Pt(1), FlexShrink: core.NoShrink, Background: p.hairline, Margin: core.Symmetric(6, 0)}}
	}
	children := []core.Node{core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter}, Children: []core.Node{
		core.Text{Content: i18n.T("Playback Options"), Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0),
			FontSize: phoneFontTitle, FontWeight: core.FontWeightSemibold, Color: p.text}},
		a.phoneIcon(p, "phone-sheet-close", i18n.T("Close"), lucideX, p.muted, func() { a.phoneSheet.Set("") }),
	}}}
	options := a.playbackOptions(true)
	optionRow := func(o playbackOption) core.Node {
		return base.Button{TestID: "playback-option-" + o.id, LabelFunc: o.accessibilityLabel, Disabled: o.disabled,
			OnPress: func(core.PressEvent) {
				if o.id != "queue" {
					a.phoneSheet.Set("")
				}
				o.action()
			}, Children: o.row(p, phoneFontBody, 22), Style: rowStyle}
	}

	lyricsLabel := func() string {
		if a.phoneLyrics.Get() {
			return i18n.T("Cover")
		}
		return i18n.T("Lyrics")
	}
	children = append(children, base.Button{TestID: "phone-toggle-lyrics", LabelFunc: lyricsLabel,
		OnPress: func(core.PressEvent) {
			a.phoneSheet.Set("")
			a.phoneLyrics.Update(func(v bool) bool { return !v })
		}, Style: rowStyle, Children: []core.Node{
			core.Icon{SVGFunc: func() *core.SVG {
				if a.phoneLyrics.Get() {
					return lucideImage
				}
				return lucideMic
			}, Style: core.Style{Width: core.Pt(22), Height: core.Pt(22), Color: p.muted}},
			core.Text{ContentFunc: lyricsLabel, MaxLines: 1, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: phoneFontBody, Color: p.text}},
		}})
	if tr != nil && can("comments") {
		trackCopy := *tr
		children = append(children, actionRow("np-comments", i18n.T("Comments"), lucideMessageCircle, func() {
			a.phoneSheet.Set("")
			a.closeNowPlaying()
			a.openTrackPage(trackCopy, pageComments, trackCopy.ID)
		}))
	}
	for _, o := range options {
		if o.id == "queue" {
			children = append(children, optionRow(o))
			break
		}
	}
	if tr != nil {
		trackCopy := *tr
		children = append(children, actionRow("np-info", i18n.T("Song Info"), lucideNote, func() {
			if err := a.pl.Err(); err != "" {
				a.phoneMessage = err
				a.openPhoneSheet("playback-error")
			} else {
				a.phoneTrack = trackCopy
				a.openPhoneSheet("info")
			}
		}))
	}

	children = append(children, divider())
	for _, o := range options {
		if o.id == "queue" {
			continue
		}
		children = append(children, optionRow(o))
	}

	if tr != nil {
		trackCopy := *tr
		var trackActions []core.Node
		if canAdd {
			trackActions = append(trackActions, actionRow("phone-track-add", i18n.T("Add to Playlist"), lucideListPlus, func() {
				a.phoneTrack, a.phonePlaylist, a.phoneTrackIndex = trackCopy, "", -1
				a.openPhoneSheet("add")
			}))
		}
		for i, node := range a.storedMenu(trackCopy) {
			if item, ok := node.(ui.MenuItem); ok {
				if item.Text == i18n.T("Song Info") {
					continue
				}
				svg := lucideFolder
				if item.Icon != nil {
					svg = item.Icon()
				}
				action := item.OnSelect
				trackActions = append(trackActions, actionRow(fmt.Sprintf("phone-stored-action-%d", i), item.Text, svg, func() {
					a.phoneSheet.Set("")
					action()
				}))
			}
		}
		if trackCopy.Album.ID != "" && can("album") {
			trackActions = append(trackActions, actionRow("phone-track-album", i18n.Tf("Go to Album: %s", trackCopy.Album.Name), lucideDisc, func() {
				a.phoneSheet.Set("")
				a.closeNowPlaying()
				a.openTrackPage(trackCopy, pageAlbum, trackCopy.Album.ID)
			}))
		}
		for _, ar := range trackCopy.Artists {
			artist := ar
			if artist.ID != "" && can("artist") {
				trackActions = append(trackActions, actionRow("phone-track-artist-"+artist.ID, i18n.Tf("Go to Artist: %s", artist.Name), lucideUser, func() {
					a.phoneSheet.Set("")
					a.closeNowPlaying()
					a.openTrackPage(trackCopy, pageArtist, artist.ID)
				}))
			}
		}
		if len(trackActions) > 0 {
			children = append(children, divider())
			children = append(children, trackActions...)
		}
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
			title, body = i18n.T("Equalizer"), a.equalizerPresetPicker(p, "playback")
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
