package app

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
)

func (a *app) playNextTrack(tr music.Track) {
	if tr.Source == "" && tr.StoredID == "" {
		tr.Source = a.source().Info().ID
	}
	queued := len(a.pl.Queue()) > 0
	a.cancelRadioStart()
	a.pl.PlayNext([]music.Track{tr})
	a.saveSession()
	if queued {
		a.say(i18n.T("Queued to play next"))
	}
}

func (a *app) clearPlaybackQueue() {
	a.cancelRadioStart()
	a.pl.Clear()
	a.saveQueueEdit()
}

func (a *app) queuePlaylist() {
	tracks := a.pl.OrderedQueue()
	if len(tracks) == 0 {
		return
	}
	a.namingQueue = tracks
	a.naming, a.namingNew, a.namingText, a.namingID = true, true, "", ""
	a.phoneSheet.Set("")
	a.bump()
}

func (a *app) queuePane(cx *core.Scope, white core.Color) core.Node {
	p := palette{text: white, accent: white, muted: white.Faded(.65), faint: white.Faded(.4),
		hover: white.Faded(.07), press: white.Faded(.12), accentSoft: white.Faded(.12), sidebar: white.Faded(.08)}
	return a.playbackQueue(cx, p, false)
}

func (a *app) phoneQueue(cx *core.Scope, p palette) core.Node {
	return a.playbackQueue(cx, p, true)
}

func (a *app) playbackQueue(cx *core.Scope, p palette, phone bool) core.Node {
	list := new(core.Ref)
	revision := core.NewMemo(cx, func() int { a.playRev.Get(); a.modeRev.Get(); return a.pl.QueueRevision() })
	current := core.NewMemo(cx, func() int { a.playRev.Get(); a.modeRev.Get(); _, at := a.pl.PlayOrder(); return at })
	target := core.NewSignal(cx, -1)
	count := func() int { revision.Get(); return len(a.pl.Queue()) }
	_, at := a.pl.PlayOrder()
	listID, paneID, rowHeight, size, gap := "desktop-queue-list", "desktop-queue", core.Points(54), core.Points(32), core.Points(2)
	style := core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinHeight: core.Pt(0)}
	if phone {
		listID, paneID, rowHeight, size, gap = "phone-queue-list", "phone-queue", phoneTwoLineHeight(cx, phoneFontSong), 44, 0
		style = core.Style{Height: core.Pt(min(420, cx.Env().Window().Height*.52)), MinHeight: core.Pt(0)}
	}
	button := func(id, label string, svg *core.SVG, fn func(), needsQueue bool) core.Node {
		label = i18n.T(label)
		var tooltip core.Node
		if !phone {
			tooltip = text(label, 12, core.FontWeightNormal, core.Color(0))
		}
		return base.Button{TestID: id, Label: label, Tooltip: tooltip, OnPress: func(core.PressEvent) { fn() },
			Disabled: func() bool { return needsQueue && count() == 0 },
			Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.NoShrink, AlignItems: core.AlignCenter,
				JustifyContent: core.JustifyCenter, CornerRadius: 10, Hover: &core.Style{Background: p.hover}, Active: &core.Style{Background: p.press}},
			Children: []core.Node{core.Icon{SVG: svg, Style: core.Style{Width: core.Pt(20), Height: core.Pt(20)},
				StyleFunc: func() core.Style {
					color := p.muted
					if needsQueue && count() == 0 {
						color = p.faint
					}
					return core.Style{Color: color}
				}}}}
	}
	titleSize := core.Points(15)
	if phone {
		titleSize = phoneFontTitle
	}
	heading := []core.Node{
		core.Text{ContentFunc: func() string { return fmt.Sprintf("%s · %d", i18n.T("Queue"), count()) },
			Style: core.Style{FlexGrow: 1, FontSize: titleSize, FontWeight: core.FontWeightSemibold, Color: p.text}},
		button(paneID+"-save", "Save Queue as Playlist…", lucideListPlus, a.queuePlaylist, true),
		button(paneID+"-clear", "Clear Queue", lucide.ListX(), a.clearPlaybackQueue, true),
	}
	if phone {
		heading = append(heading,
			button("phone-queue-current", "Current song", lucideVolume, func() {
				if i := current.Get(); i >= 0 {
					list.ScrollToIndexAt(i, .5, 0, !cx.Env().ReduceMotion())
				}
			}, true),
			button("phone-sheet-close", "Close", lucideX, func() { a.phoneSheet.Set("") }, false))
	}
	queueList := core.List{Ref: list, TestID: listID, Count: count, Style: style, EstimatedSize: rowHeight, Gap: gap,
		InitialScrollIndex: max(0, at),
		Empty:              a.emptyNote(p, i18n.T("Not Playing"), i18n.T("Choose a song to start listening")),
		Row: func(cx *core.Scope, row core.ListRow) core.Node {
			return core.Dynamic(func(cx *core.Scope) core.Node {
				rev := revision.Get()
				order, _ := a.pl.PlayOrder()
				position := row.Index()
				if position < 0 || position >= len(order) {
					return core.Group{}
				}
				index := order[position]
				tr := a.pl.Queue()[index]
				valid := func() bool { return rev == a.pl.QueueRevision() }
				move := func(to int) {
					if valid() && to != position {
						a.pl.MoveQueueTrack(position, to)
						a.saveQueueEdit()
					}
				}
				return a.queueRow(p, paneID, size, rowHeight, phone, position, index, tr, current, target,
					rowHeight+gap, len(order), valid, move)
			})
		}}
	cx.Effect(func() {
		revision.Get()
		target.Set(-1)
	})
	if phone {
		if a.phoneQueueVisited {
			queueList.InitialScrollIndex = 0
			queueList.ContentOffset = a.phoneQueueOffset
		}
		a.phoneQueueVisited = true
		save := func(e core.ScrollEvent) { a.phoneQueueOffset = e.Offset }
		queueList.OnScroll, queueList.OnScrollEnd = save, save
	} else {
		last := a.pl.Current()
		cx.Effect(func() {
			a.playRev.Get()
			if track := a.pl.Current(); track != last {
				last = track
				if i := current.GetUntracked(); i >= 0 {
					list.ScrollToIndex(i, !cx.Env().ReduceMotion())
				}
			}
		})
	}
	return core.View{TestID: paneID, Style: core.Style{Direction: core.Column, FlexGrow: 1, MinHeight: core.Pt(0)}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexShrink: core.NoShrink, Padding: core.Symmetric(0, 8)}, Children: heading},
		queueList,
	}}
}

func (a *app) queueRow(p palette, id string, size, height core.Points, phone bool, position, index int, tr music.Track,
	current *core.Memo[int], target *core.Signal[int], step core.Points, count int, valid func() bool, move func(int),
) core.Node {
	coverSize, titleSize, subtitleSize := core.Points(40), core.Points(13.5), core.Points(12)
	subtitle := tr.ArtistNames()
	if phone {
		coverSize, titleSize, subtitleSize = 44, phoneFontSong, phoneFontCaption
		subtitle = phoneTrackSubtitle(tr)
	}
	testID := fmt.Sprintf("%s-%d", id, index)
	song := base.Button{TestID: testID, Label: tr.Name, Disabled: func() bool { return tr.Unavailable }, OnPress: func(core.PressEvent) {
		if valid() {
			a.pl.Jump(index)
		}
	}, Style: core.Style{Height: core.Pt(height), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
		FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), Padding: core.Symmetric(0, 8), CornerRadius: 10,
		Hover: &core.Style{Background: p.hover}, Active: &core.Style{Background: p.press}},
		Children: []core.Node{
			a.cover(p, tr.Album.ImageURL, coverSize, 7),
			core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{
				core.Text{Content: tr.Name, MaxLines: 1, Style: core.Style{FontSize: titleSize}, StyleFunc: func() core.Style {
					if current.Get() == position {
						return core.Style{Color: p.accent, FontWeight: core.FontWeightSemibold}
					}
					if tr.Unavailable {
						return core.Style{Color: p.faint}
					}
					return core.Style{Color: p.text}
				}},
				core.Text{Content: subtitle, MaxLines: 1, Style: core.Style{FontSize: subtitleSize, Color: p.muted}},
			}},
		}}
	if phone {
		song.Children = append(song.Children, core.Show{When: func() bool { return current.Get() == position }, Then: func(*core.Scope) core.Node {
			return icon(lucideVolume, 16, p.accent)
		}})
	} else {
		song.Children = append(song.Children, text(clock(tr.Length()), 12, core.FontWeightNormal, p.faint))
	}
	remove := func() {
		if valid() {
			a.pl.RemoveQueueTrack(position)
			a.saveQueueEdit()
		}
	}
	items := []core.Node{
		ui.MenuItem{TestID: testID + "-up", Text: i18n.T("Move Up"), Icon: lucide.ArrowUp, Disabled: func() bool { return position == 0 }, OnSelect: func() { move(position - 1) }},
		ui.MenuItem{TestID: testID + "-down", Text: i18n.T("Move Down"), Icon: lucide.ArrowDown, Disabled: func() bool { return position+1 == count }, OnSelect: func() { move(position + 1) }},
		ui.MenuItem{TestID: testID + "-remove", Text: i18n.T("Remove from Queue"), Icon: lucide.Trash, Variant: ui.MenuItemDanger, OnSelect: remove},
	}
	menu := ui.Menu{TestID: testID + "-actions", Label: i18n.T("More"), Align: core.AlignEnd,
		Trigger: ui.Button{Variant: ui.ButtonGhost, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.NoShrink,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}},
		Face: icon(lucideMore, 18, p.muted), Children: items}
	children := []core.Node{song, menu}
	if count > 1 {
		handle := core.View{TestID: testID + "-drag", Label: i18n.T("Drag to Reorder"),
			PanActivation: core.PanActivation{ActiveOffsetY: 4},
			OnPan: func(e core.PanEvent) {
				if !valid() {
					target.Set(-1)
					return
				}
				to := min(count-1, max(0, position+int(math.Round(float64(e.Translation.Y/step)))))
				switch e.Phase {
				case core.GestureBegan, core.GestureChanged:
					target.Set(to)
				case core.GestureEnded:
					target.Set(-1)
					move(to)
				case core.GestureCancelled:
					target.Set(-1)
				}
			}, Style: core.Style{Width: core.Pt(size), Height: core.Pt(height), FlexShrink: core.NoShrink, AlignItems: core.AlignCenter,
				JustifyContent: core.JustifyCenter, CornerRadius: 8, Hover: &core.Style{Background: p.hover}},
			Children: []core.Node{icon(lucide.GripVertical(), 18, p.muted)}}
		children = append(children, handle)
	}
	row := core.View{Style: core.Style{Height: core.Pt(height), Direction: core.Row, AlignItems: core.AlignCenter, CornerRadius: 10},
		StyleFunc: func() core.Style {
			if target.Get() == position {
				return core.Style{Background: p.accent.Faded(.24)}
			}
			if current.Get() == position {
				return core.Style{Background: p.accentSoft}
			}
			return core.Style{}
		}, Children: children}
	if phone {
		return row
	}
	contextItems := append(a.liveTrackMenu(tr, "", -1), ui.MenuSeparator{})
	return ui.ContextMenu{Trigger: row, Children: append(contextItems, items...)}
}
