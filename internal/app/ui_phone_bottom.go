package app

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/i18n"
)

const (
	phoneBottomBarHeight core.Points = 64
	phoneBottomBarInset  core.Points = 8
	phoneDiscSize        core.Points = 56
)

func (a *app) phoneNavigation(cx *core.Scope, p palette) core.Node {
	active := core.NewMemo(cx, func() int { a.rev.Get(); return a.phoneTab })
	background := p.playerBar
	if background == 0 {
		background = p.bg
	}
	return core.View{TestID: "phone-navigation", Style: core.Style{
		Height: core.Pt(phoneBottomBarHeight), Direction: core.Row, FlexShrink: core.NoShrink, ZIndex: 2,
	}, Children: []core.Node{
		core.View{PointerEvents: core.PointerEventsNone, Style: core.Style{
			Position: core.Absolute, Top: core.Pt(phoneBottomBarInset), Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0),
			Background: background, BackdropFilters: p.frostFilters(22), Borders: core.Edges{Top: 1}, BorderColor: p.hairline,
		}},
		a.phoneDestination(p, active, phoneTabDiscover, "phone-tab-home", "Discover", lucideHome),
		a.phonePlayerDisc(cx, p, background),
		a.phoneDestination(p, active, phoneTabLibrary, "phone-tab-library", "Music Library", lucideList),
	}}
}

func (a *app) phoneDestination(p palette, active *core.Memo[int], tab int, id, label string, svg *core.SVG) core.Node {
	selected := func() bool { return active.Get() == tab }
	return core.Dynamic(func(*core.Scope) core.Node {
		a.navigationRev.Get()
		color := p.muted
		var children []core.Node
		if selected() {
			color = p.accent
			if p.themed {
				children = append(children, core.View{PointerEvents: core.PointerEventsNone, Style: core.Style{
					Position: core.Absolute, Top: core.Pt(0), Width: core.Pt(26), Height: core.Pt(2.5),
					CornerRadius: 2, Background: p.accent, Gradients: p.accentGradient(90),
				}})
			}
		}
		name := i18n.T(label)
		children = append(children, icon(svg, 21, color),
			core.Text{Content: name, MaxLines: 1, Style: core.Style{FontSize: 10, FontWeight: core.FontWeightMedium, Color: color}})
		return base.Button{TestID: id, Label: name, Selected: selected,
			OnPress: func(core.PressEvent) { a.selectPhoneTab(tab) }, Style: core.Style{
				FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0),
				Height: core.Pt(phoneBottomBarHeight - phoneBottomBarInset), Margin: core.Edges{Top: phoneBottomBarInset},
				Direction: core.Column, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 4,
				Active: &core.Style{Background: p.hover},
			}, Children: children}
	})
}

func (a *app) phonePlayerDisc(cx *core.Scope, p palette, background core.Color) core.Node {
	track := a.displayedTrack(cx)
	cover := core.NewMemo(cx, func() string {
		if tr := track.Get(); tr != nil {
			return tr.Album.ImageURL
		}
		return ""
	})
	playing := func() bool {
		a.playRev.Get()
		return a.pl.Playing() && !a.pl.Loading()
	}
	loading := func() bool {
		a.playRev.Get()
		return a.pl.Loading() && a.pl.Err() == ""
	}
	angle := a.phoneDiscRotation(cx, 12*time.Second, playing)
	open := func(core.PressEvent) {
		if err := a.pl.Err(); err != "" {
			a.phoneMessage = err
			a.openPhoneSheet("playback-error")
		} else if a.pl.Current() != nil {
			a.openNowPlaying()
		}
	}

	return base.Button{TestID: "bar-open", OnPress: open, OnLongPress: func(e core.PressEvent) {
		if a.pl.Err() != "" {
			open(e)
		} else if a.pl.Current() != nil {
			a.toggle()
		}
	}, Disabled: func() bool { return track.Get() == nil && a.pl.Err() == "" }, LabelFunc: func() string {
		a.playRev.Get()
		if a.pl.Err() != "" {
			return i18n.T("Playback unavailable")
		}
		if loading() {
			return i18n.T("Buffering…")
		}
		if tr := track.Get(); tr != nil {
			return i18n.T("Now Playing") + " · " + tr.Name
		}
		return i18n.T("Not Playing")
	}, HintFunc: func() string {
		a.playRev.Get()
		if track.Get() != nil && a.pl.Err() == "" {
			return i18n.T("Long press to play or pause")
		}
		return ""
	}, Style: core.Style{
		Width: core.Pt(phoneDiscSize), Height: core.Pt(phoneDiscSize), FlexShrink: core.NoShrink,
		Margin: core.Edges{Top: 2}, CornerRadius: phoneDiscSize / 2, Background: background,
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Active: &core.Style{Opacity: core.Alpha(.75)},
	}, Children: []core.Node{
		core.View{TestID: "phone-disc-cover", PointerEvents: core.PointerEventsNone, Style: core.Style{Animated: &core.AnimatedStyle{Rotate: angle}},
			Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node { return a.cover(p, cover.Get(), 44, 22) })}},
		core.Show{When: func() bool { return track.Get() != nil }, Then: func(cx *core.Scope) core.Node {
			return a.phoneDiscRing(cx, p, loading)
		}},
		core.Show{When: func() bool { a.playRev.Get(); return a.pl.Err() != "" }, Then: func(*core.Scope) core.Node {
			return core.View{TestID: "phone-disc-error", PointerEvents: core.PointerEventsNone, Style: core.Style{
				Position: core.Absolute, Top: core.Pt(1), Right: core.Pt(1), Width: core.Pt(10), Height: core.Pt(10),
				CornerRadius: 5, Background: core.RGB(0xe64b53), BorderWidth: 1.5, BorderColor: p.bg,
			}}
		}},
	}}
}

func (a *app) phoneDiscRotation(cx *core.Scope, period time.Duration, active func() bool) *core.AnimatedValue {
	angle := core.NewAnimatedValue(cx, 0)
	var run *core.AnimationRun
	cx.Effect(func() {
		if active() && !cx.Env().ReduceMotion() && !a.np.Get() {
			if run == nil {
				angle.Set(0)
				run = cx.StartAnimation(core.AtFrameRate(core.Loop(core.Timing(angle, 360, core.TimingConfig{Duration: period}), 0), 30), nil)
			}
		} else if run != nil {
			run.Stop()
			run = nil
		}
	})
	return angle
}

func (a *app) phoneDiscRing(cx *core.Scope, p palette, loading func() bool) core.Node {
	spin := a.phoneDiscRotation(cx, 1400*time.Millisecond, loading)
	return core.Canvas{TestID: "phone-disc-progress", Style: core.Style{
		Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Width: core.Pct(100), Height: core.Pct(100),
		PointerEvents: core.PointerEventsNone,
	}, StyleFunc: func() core.Style {
		if loading() {
			return core.Style{Animated: &core.AnimatedStyle{Rotate: spin}}
		}
		return core.Style{}
	}, Draw: func(d *core.Drawing, size core.Size) {
		const top = -math.Pi / 2
		const turn = 2 * math.Pi
		center := float32(min(size.Width, size.Height)) / 2
		radius := center - 2
		d.SetLineWidth(2.5).SetLineCap(core.CapRound).SetStrokeColor(p.faint).
			BeginPath().Arc(center, center, radius, top, top+turn, false).Stroke()
		a.tick.Get()
		var fraction float32
		if loading() {
			fraction = .24
		} else if duration := a.pl.Duration(); duration > 0 {
			fraction = min(1, max(0, float32(a.pl.Position())/float32(duration)))
		}
		if fraction > 0 {
			if p.accentEnd != 0 {
				d.SetStrokeGradient(core.CanvasLinear(0, 0, 2*center, 0,
					core.GradientStop{Offset: 0, Color: p.accent}, core.GradientStop{Offset: 1, Color: p.accentEnd}))
			} else {
				d.SetStrokeColor(p.accent)
			}
			d.BeginPath().Arc(center, center, radius, top, top+turn*fraction, false).Stroke()
		}
	}}
}
