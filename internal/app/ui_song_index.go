package app

import (
	"slices"
	"time"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	minSongBrowseCount = 15
	songIndexIdle      = 1400 * time.Millisecond
)

var songIndexViewportKey = core.NewKey[*songIndexViewport]("song list viewport", nil)

type songIndexTarget struct {
	list  *core.Ref
	jumps func() []songJump
	jump  func(int)
}

type songIndexViewport struct {
	cx          *core.Scope
	scroll      *core.Ref
	targets     []*songIndexTarget
	active      *core.Signal[*songIndexTarget]
	frame       *core.Signal[core.Bounds]
	stopHide    func() bool
	ignoreUntil time.Time
}

func (v *songIndexViewport) add(cx *core.Scope, target *songIndexTarget) {
	v.targets = append(v.targets, target)
	cx.Cleanup(func() {
		v.targets = slices.DeleteFunc(v.targets, func(entry *songIndexTarget) bool { return entry == target })
		if v.active.GetUntracked() == target {
			v.active.Set(nil)
		}
	})
}

func (v *songIndexViewport) hideAfterIdle() {
	if v.stopHide != nil {
		v.stopHide()
	}
	v.stopHide = v.cx.AfterFunc(songIndexIdle, func() { v.active.Set(nil) })
}

func (v *songIndexViewport) reset() {
	v.active.Set(nil)
	// Filtering can also reposition the scroll view.
	v.ignoreUntil = v.cx.Now().Add(120 * time.Millisecond)
}

func (v *songIndexViewport) onScroll(e core.ScrollEvent) {
	if e.ContentSize.Height <= e.Size.Height || v.cx.Now().Before(v.ignoreUntil) {
		v.active.Set(nil)
		return
	}
	view, ok := v.scroll.Bounds()
	if !ok {
		return
	}
	var active *songIndexTarget
	var largest core.Points
	for _, target := range v.targets {
		bounds, ok := target.list.Bounds()
		if !ok || len(target.jumps()) < 2 {
			continue
		}
		visible := min(view.Origin.Y+view.Size.Height, bounds.Origin.Y+bounds.Size.Height) - max(view.Origin.Y, bounds.Origin.Y)
		if visible > largest {
			active, largest = target, visible
		}
	}
	v.active.Set(active)
	if active != nil {
		v.hideAfterIdle()
	}
}

func (v *songIndexViewport) index(p palette) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		target := v.active.Get()
		if target == nil {
			return core.Group{}
		}
		jumps := target.jumps()
		frame := v.frame.Get()
		height := frame.Size.Height
		if len(jumps) < 2 || height < 24 {
			return core.Group{}
		}
		step := min(25, (height-12)/core.Points(len(jumps)))
		if step < 10 {
			return core.Group{}
		}
		letters := make([]core.Node, 0, len(jumps))
		for _, to := range jumps {
			letters = append(letters, base.Button{TestID: "song-index-" + to.letter, Label: i18n.Tf("Jump to %s", to.letter),
				OnPress: func(core.PressEvent) { target.jump(to.index); v.hideAfterIdle() },
				Style: core.Style{Width: core.Pt(27), Height: core.Pt(step), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					CornerRadius: 5, Hover: &core.Style{Background: p.hover}, Active: &core.Style{Background: p.press}},
				Children: []core.Node{text(to.letter, min(12, step-2), core.FontWeightMedium, p.accent)}})
		}
		return core.View{TestID: "song-index", Style: core.Style{Position: core.Absolute, Right: core.Pt(3),
			Top: core.Pt(frame.Origin.Y + (height-step*core.Points(len(jumps))-6)/2), Padding: core.Symmetric(3, 0),
			Background: p.sidebar, BorderWidth: .5, BorderColor: p.hairline, CornerRadius: 9}, Children: letters}
	})
}

// songIndexViewportFor keeps the index beside the native scroll view so it
// neither scrolls with the rows nor changes their size or layout.
func songIndexViewportFor(p palette, render func(*core.Scope, *songIndexViewport) core.Node) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		v := &songIndexViewport{cx: cx, scroll: new(core.Ref), active: core.NewSignal[*songIndexTarget](cx, nil),
			frame: core.NewSignal(cx, core.Bounds{})}
		var previous core.ScrollEvent
		cx.WatchScroll(func() *core.Ref { return v.scroll }, func(e core.ScrollEvent) {
			if frame, ok := v.scroll.Frame(); ok {
				v.frame.Set(frame)
			}
			moved := previous.Size.Height > 0 && e.Offset.Y != previous.Offset.Y
			previous = e
			if moved {
				v.onScroll(e)
			}
		})
		return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: []core.Node{
			render(cx, v),
			v.index(p),
		}}
	})
}

func withSongIndex(p palette, scroll core.Scroll) core.Node {
	if scroll.TestID == "" {
		scroll.TestID = "song-page-scroll"
	}
	return songIndexViewportFor(p, func(_ *core.Scope, v *songIndexViewport) core.Node {
		scroll.Ref = v.scroll
		return core.Dynamic(func(cx *core.Scope) core.Node {
			songIndexViewportKey.Provide(cx, v)
			return scroll
		})
	})
}
