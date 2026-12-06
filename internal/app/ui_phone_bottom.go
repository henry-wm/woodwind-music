package app

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/i18n"
)

const (
	phoneBottomBarHeight    core.Points = 72
	phoneBottomBarInset     core.Points = 10
	phoneBottomBarPadX      core.Points = 14
	phoneBottomBarPadBottom core.Points = 6
	phoneDiscSize           core.Points = 60
	phoneDiscVinylSize      core.Points = 48
	phoneDiscCoverSize      core.Points = 40
)

func (a *app) phoneNavigation(cx *core.Scope, p palette) core.Node {
	active := core.NewMemo(cx, func() int { a.rev.Get(); return a.phoneTab })
	dockBg, dockBorder, dockShadows := phoneDockChrome(p)
	cradleBg, cradleShadows := phoneDiscChrome(p)
	dockHeight := phoneBottomBarHeight - phoneBottomBarInset - phoneBottomBarPadBottom
	return core.View{TestID: "phone-navigation", Style: core.Style{
		Height: core.Pt(phoneBottomBarHeight), Direction: core.Row, FlexShrink: core.NoShrink, ZIndex: 2,
		Padding: core.Edges{Left: phoneBottomBarPadX, Right: phoneBottomBarPadX},
	}, Children: []core.Node{
		core.View{PointerEvents: core.PointerEventsNone, Style: core.Style{
			Position: core.Absolute, Top: core.Pt(phoneBottomBarInset), Left: core.Pt(phoneBottomBarPadX),
			Right: core.Pt(phoneBottomBarPadX), Bottom: core.Pt(phoneBottomBarPadBottom),
			CornerRadius: dockHeight / 2, Background: dockBg, BackdropFilters: p.frostFilters(22),
			BorderWidth: 0.75, BorderColor: dockBorder, Shadows: dockShadows,
		}},
		a.phoneDestination(p, active, phoneTabDiscover, "phone-tab-home", "Discover", lucideHome),
		a.phonePlayerDisc(cx, p, cradleBg, cradleShadows),
		a.phoneDestination(p, active, phoneTabLibrary, "phone-tab-library", "Music Library", lucideList),
	}}
}

func phoneDockChrome(p palette) (bg, border core.Color, shadows []core.BoxShadow) {
	if p.themed {
		bg = p.playerBar
		if bg == 0 {
			bg = p.bg
		}
		border = p.trayBorder
		if border == 0 {
			border = p.hairline
		}
		if p.dark {
			return bg, border, []core.BoxShadow{{Offset: core.Point{Y: 6}, Blur: 22, Spread: -4, Color: core.RGBA(0x000000, 0.42)}}
		}
		return bg, border, []core.BoxShadow{{Offset: core.Point{Y: 6}, Blur: 20, Spread: -4, Color: core.RGBA(0x000000, 0.12)}}
	}
	if p.dark {
		return core.RGB(0x1f1f24), core.RGBA(0xffffff, 0.10), []core.BoxShadow{
			{Offset: core.Point{Y: 8}, Blur: 24, Spread: -4, Color: core.RGBA(0x000000, 0.48)},
		}
	}
	return core.RGB(0xffffff), core.RGBA(0x000000, 0.08), []core.BoxShadow{
		{Offset: core.Point{Y: 6}, Blur: 22, Spread: -4, Color: core.RGBA(0x000000, 0.10)},
		{Offset: core.Point{Y: 1}, Blur: 4, Color: core.RGBA(0x000000, 0.05)},
	}
}

func phoneDiscChrome(p palette) (bg core.Color, shadows []core.BoxShadow) {
	if p.themed {
		bg = p.popupBg
		if bg == 0 {
			bg = p.bg
		}
	} else if p.dark {
		bg = core.RGB(0x25252b)
	} else {
		bg = core.RGB(0xffffff)
	}
	if p.dark {
		return bg, []core.BoxShadow{
			{Offset: core.Point{Y: 5}, Blur: 16, Spread: -2, Color: core.RGBA(0x000000, 0.52)},
		}
	}
	return bg, []core.BoxShadow{
		{Offset: core.Point{Y: 4}, Blur: 14, Spread: -2, Color: core.RGBA(0x000000, 0.16)},
		{Offset: core.Point{Y: 1}, Blur: 3, Color: core.RGBA(0x000000, 0.08)},
	}
}

func (a *app) phoneDestination(p palette, active *core.Memo[int], tab int, id, label string, svg *core.SVG) core.Node {
	selected := func() bool { return active.Get() == tab }
	tabHeight := phoneBottomBarHeight - phoneBottomBarInset - phoneBottomBarPadBottom
	return core.Dynamic(func(*core.Scope) core.Node {
		a.navigationRev.Get()
		isSelected := selected()
		color := p.muted
		weight := core.FontWeightMedium
		pillStyle := core.Style{
			Direction: core.Column, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Gap: 2, MinWidth: core.Pt(78), MaxWidth: core.Pct(92),
			Padding: core.Symmetric(4, 14), CornerRadius: 20,
		}
		if isSelected {
			color = p.accent
			weight = core.FontWeightSemibold
			if p.themed {
				pillStyle.Background = p.navActive
				if p.navActiveBorder != 0 {
					pillStyle.BorderWidth = 0.5
					pillStyle.BorderColor = p.navActiveBorder
				}
			} else {
				pillStyle.Background = p.accentSoft
			}
		}
		name := i18n.T(label)
		return base.Button{TestID: id, Label: name, Selected: selected,
			OnPress: func(core.PressEvent) { a.selectPhoneTab(tab) }, Style: core.Style{
				FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0),
				Height: core.Pt(tabHeight), Margin: core.Edges{Top: phoneBottomBarInset, Bottom: phoneBottomBarPadBottom},
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Active: &core.Style{Opacity: core.Alpha(0.72)},
			}, Children: []core.Node{
				core.View{PointerEvents: core.PointerEventsNone, Style: pillStyle, Children: []core.Node{
					icon(svg, 20, color),
					core.Text{Content: name, MaxLines: 1, Style: core.Style{FontSize: 10, FontWeight: weight, Color: color}},
				}},
			}}
	})
}

func (a *app) phonePlayerDisc(cx *core.Scope, p palette, cradleBg core.Color, cradleShadows []core.BoxShadow) core.Node {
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
	paused := func() bool {
		a.playRev.Get()
		return track.Get() != nil && !a.pl.Playing() && !a.pl.Loading() && a.pl.Err() == ""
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
		Margin: core.Edges{Top: 2}, CornerRadius: phoneDiscSize / 2, Background: cradleBg,
		Shadows: cradleShadows, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		Active: &core.Style{Opacity: core.Alpha(.78)},
	}, Children: []core.Node{
		core.View{TestID: "phone-disc-cover", PointerEvents: core.PointerEventsNone, Style: core.Style{
			Width: core.Pt(phoneDiscVinylSize), Height: core.Pt(phoneDiscVinylSize), CornerRadius: phoneDiscVinylSize / 2,
			Background: core.RGB(0x18181c),
			Gradients:  []core.Gradient{core.LinearGradient(135, core.RGB(0x2e2e36), core.RGB(0x111115))},
			BorderWidth: 1, BorderColor: core.RGBA(0xffffff, 0.12), Overflow: core.Hidden,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Animated: &core.AnimatedStyle{Rotate: angle},
		}, Children: []core.Node{
			core.Dynamic(func(*core.Scope) core.Node {
				if url := cover.Get(); url != "" {
					return a.cover(p, url, phoneDiscCoverSize, phoneDiscCoverSize/2)
				}
				return core.View{Style: core.Style{
					Width: core.Pt(phoneDiscCoverSize), Height: core.Pt(phoneDiscCoverSize),
					CornerRadius: phoneDiscCoverSize / 2, Background: core.RGBA(0xffffff, 0.08),
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				}, Children: []core.Node{icon(lucideNote, 17, core.RGBA(0xffffff, 0.58))}}
			}),
			core.Show{When: func() bool { return track.Get() != nil }, Then: func(*core.Scope) core.Node {
				return core.View{PointerEvents: core.PointerEventsNone, Style: core.Style{
					Position: core.Absolute, Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4,
					Background: cradleBg, BorderWidth: 1, BorderColor: core.RGBA(0x000000, 0.35),
				}}
			}},
		}},
		core.Show{When: paused, Then: func(*core.Scope) core.Node {
			return core.View{TestID: "phone-disc-paused", PointerEvents: core.PointerEventsNone, Style: core.Style{
				Position: core.Absolute, Width: core.Pt(22), Height: core.Pt(22), CornerRadius: 11,
				Background: core.RGBA(0x000000, 0.46), BorderWidth: 0.75, BorderColor: core.RGBA(0xffffff, 0.28),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			}, Children: []core.Node{
				core.View{Style: core.Style{Margin: core.Edges{Left: 1.5}}, Children: []core.Node{
					icon(lucidePlay, 10, core.RGB(0xffffff)),
				}},
			}}
		}},
		core.Show{When: func() bool { return track.Get() != nil }, Then: func(cx *core.Scope) core.Node {
			return a.phoneDiscRing(cx, p, loading)
		}},
		core.Show{When: func() bool { a.playRev.Get(); return a.pl.Err() != "" }, Then: func(*core.Scope) core.Node {
			return core.View{TestID: "phone-disc-error", PointerEvents: core.PointerEventsNone, Style: core.Style{
				Position: core.Absolute, Top: core.Pt(2), Right: core.Pt(2), Width: core.Pt(11), Height: core.Pt(11),
				CornerRadius: 5.5, Background: core.RGB(0xe64b53), BorderWidth: 1.5, BorderColor: cradleBg,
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
		const strokeWidth float32 = 3.5
		center := float32(min(size.Width, size.Height)) / 2
		radius := center - strokeWidth/2 - 0.75
		trackColor := p.accent.Faded(0.16)
		if p.dark {
			trackColor = core.RGBA(0xffffff, 0.14)
		}
		d.SetLineWidth(strokeWidth).SetLineCap(core.CapRound).SetStrokeColor(trackColor).
			BeginPath().Arc(center, center, radius, top, top+turn, false).Stroke()
		a.tick.Get()
		var fraction float32
		isLoading := loading()
		if isLoading {
			fraction = .26
		} else if duration := a.pl.Duration(); duration > 0 {
			fraction = min(1, max(0, float32(a.pl.Position())/float32(duration)))
		}
		if fraction > 0 {
			if p.accentEnd != 0 {
				d.SetStrokeGradient(core.CanvasLinear(0, 0, 2*center, 2*center,
					core.GradientStop{Offset: 0, Color: p.accent}, core.GradientStop{Offset: 1, Color: p.accentEnd}))
			} else {
				d.SetStrokeColor(p.accent)
			}
			end := top + turn*fraction
			d.BeginPath().Arc(center, center, radius, top, end, false).Stroke()
			if !isLoading && fraction > 0.01 && fraction < 0.995 {
				hx := center + radius*float32(math.Cos(float64(end)))
				hy := center + radius*float32(math.Sin(float64(end)))
				d.SetFillColor(core.RGBA(0xffffff, 0.92)).
					BeginPath().Arc(hx, hy, 1.35, 0, turn, false).Fill()
			}
		}
	}}
}
