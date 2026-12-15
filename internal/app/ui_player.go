package app

import (
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/HengWh/woodwind-music/internal/player"
)

const playerBarHeight core.Points = 84

// displayedTrack changes with the song metadata, including newly available
// artwork. RefreshStored can publish a cleaned copy with internal fields
// cleared during playback, so compare only the fields rendered in player views.
func (a *app) displayedTrack(cx *core.Scope) *core.Memo[*music.Track] {
	return core.NewMemoFunc(cx, func() *music.Track {
		a.playRev.Get()
		return a.pl.Current()
	}, sameDisplayedTrack)
}

func sameDisplayedTrack(before, after *music.Track) bool {
	if before == nil || after == nil {
		return before == after
	}
	if before.ID != after.ID || before.Source != after.Source ||
		before.Name != after.Name || before.ShowID != after.ShowID ||
		before.Unavailable != after.Unavailable || before.Duration != after.Duration ||
		before.Album.ID != after.Album.ID || before.Album.Name != after.Album.Name ||
		before.Album.ImageURL != after.Album.ImageURL ||
		len(before.Artists) != len(after.Artists) {
		return false
	}
	for i := range before.Artists {
		if before.Artists[i].ID != after.Artists[i].ID || before.Artists[i].Name != after.Artists[i].Name {
			return false
		}
	}
	return true
}

// playerBar is the strip along the foot: what plays, the transport, its
// progress and the volume.
func (a *app) playerBar(cx *core.Scope, p palette) core.Node {
	track := a.displayedTrack(cx)
	left := core.Dynamic(func(*core.Scope) core.Node { return a.barTrack(p, track.Get()) })
	controls := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 2}, Children: a.transport(cx, "bar-playback-options", p, p.muted, 18)}
	progress := a.progress(p, false)
	volumeWidth, trackWidth := core.Points(92), core.Points(150)
	if cx.Env().Window().Width < 1000 {
		volumeWidth, trackWidth = 48, 142
	}
	rightWidth := volumeWidth + 66
	var right []core.Node
	right = append(right, core.Dynamic(func(cx *core.Scope) core.Node {
		a.playRev.Get()
		if a.pl.Current() == nil {
			return core.Group{}
		}
		return core.Group{
			base.Button{Label: i18n.T("Lyrics"), TestID: "bar-lyrics", OnPress: func(core.PressEvent) {
				a.openNowPlaying()
				a.npPane.Set(0)
			}, Style: core.Style{Width: core.Pt(30), Height: core.Pt(30), Direction: core.Row, AlignItems: core.AlignCenter,
				JustifyContent: core.JustifyCenter, CornerRadius: 8, Hover: &core.Style{Background: p.hover}},
				Children: []core.Node{icon(lucideMic, 16, p.muted)}},
		}
	}))
	if a.supportsDesktopLyrics() {
		right = append(right, a.desktopLyricsButton(p))
		rightWidth += 36
	}
	right = append(right, core.View{TestID: "bar-volume-wrap", OnWheel: a.adjustVolumeByWheel,
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
			base.Button{Label: i18n.T("Volume"), TestID: "volume-icon", OnPress: func(core.PressEvent) {
				a.mute()
			}, Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), Direction: core.Row, AlignItems: core.AlignCenter,
				JustifyContent: core.JustifyCenter, CornerRadius: 6, Hover: &core.Style{Background: p.hover}},
				Children: []core.Node{icon(lucideVolume, 16, p.muted)}},
			a.volumeSlider(p, volumeWidth),
		}})
	barBg := p.playerBar
	if barBg == 0 {
		barBg = p.bg
	}
	return core.View{TestID: "player-bar", Style: core.Style{Height: core.Pt(playerBarHeight), FlexShrink: core.NoShrink, Direction: core.Row, AlignItems: core.AlignCenter,
		Padding: core.Symmetric(0, 18), Gap: 16, Background: barBg, BackdropFilters: p.frostFilters(22), ZIndex: 2, Borders: core.Edges{Top: 1},
		BorderColor: p.hairline}, Children: []core.Node{
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(trackWidth)}, Children: []core.Node{left}},
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(192), Direction: core.Column, AlignItems: core.AlignCenter, Gap: 1}, Children: []core.Node{
			controls,
			core.View{Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(620), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
				Children: []core.Node{
					core.Text{ContentFunc: func() string { a.tick.Get(); return clock(a.pl.Position()) },
						Style: core.Style{Width: core.Pt(36), TextAlign: core.TextAlignEnd, FontSize: 10.5, Color: p.faint}},
					core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{progress}},
					core.Text{ContentFunc: func() string { a.tick.Get(); return clock(a.pl.Duration()) },
						Style: core.Style{Width: core.Pt(36), FontSize: 10.5, Color: p.faint}},
				}},
		}},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(rightWidth), JustifyContent: core.JustifyEnd},
			Children: right},
	}}
}

// barTrack is the cover, title and artist in the player bar, which opens
// Now Playing.
func (a *app) barTrack(p palette, tr *music.Track) core.Node {
	if tr == nil {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(52), Height: core.Pt(52), CornerRadius: 8, Background: p.hover,
				Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{icon(lucideNote, 20, p.faint)}},
			text(i18n.T("Not Playing"), 13, core.FontWeightNormal, p.muted),
		}}
	}
	open := func(core.PressEvent) { a.openNowPlaying() }
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
		base.Button{Label: i18n.T("Now Playing"), TestID: "bar-open", OnPress: open, Style: core.Style{Width: core.Pt(52), Height: core.Pt(52), CornerRadius: 8},
			Children: []core.Node{a.cover(p, tr.Album.ImageURL, 52, 8)}},
		core.View{Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), MaxWidth: core.Pt(170), Direction: core.Column, Gap: 3}, Children: []core.Node{
			base.Button{Label: tr.Name, TestID: "bar-open-title", OnPress: open, Style: core.Style{Padding: core.Symmetric(0, 0)},
				Children: []core.Node{core.Text{Content: tr.Name, MaxLines: 1, Style: core.Style{FontSize: 13.5, FontWeight: core.FontWeightSemibold, Color: p.text}}}},
			core.Text{Spans: a.artistSpans(p, *tr, 12, p.muted), MaxLines: 1, Style: core.Style{FontSize: 12, Color: p.muted}},
			core.Show{When: func() bool { a.playRev.Get(); return a.pl.Err() != "" }, Then: func(*core.Scope) core.Node {
				return core.Text{TestID: "bar-error", ContentFunc: func() string { a.playRev.Get(); return a.pl.Err() },
					MaxLines: 1, Style: core.Style{FontSize: 11, Color: p.accent}}
			}},
		}},
		a.likeButton(p, *tr, 15, p.muted),
	}}
}

// artistSpans is a track's artists as links.
func (a *app) artistSpans(p palette, tr music.Track, size core.Points, color core.Color) []core.Span {
	var spans []core.Span
	for i, ar := range tr.Artists {
		if i > 0 {
			spans = append(spans, core.Span{Content: ", "})
		}
		if ar.Name == "" {
			continue
		}
		id := ar.ID
		spans = append(spans, core.Span{Content: ar.Name, Style: core.Style{Color: color},
			OnPress: func(core.PressEvent) {
				if id != "" {
					a.open(route{page: pageArtist, id: id})
				}
			}})
	}
	return spans
}

func (a *app) playbackModeAppearance() (string, *core.SVG) {
	a.modeRev.Get()
	switch a.pl.PlaybackMode() {
	case player.ModeSingleLoop:
		return i18n.T("Single-track Loop"), lucideRepeatOne
	case player.ModeShuffle:
		return i18n.T("Shuffle"), lucideShuffle
	default:
		return i18n.T("List Loop"), lucideRepeat
	}
}

// Bind the mode directly to the button's label and icon so changing it keeps
// the surrounding player, artwork and lyric scroll position mounted.
func (a *app) playbackModeButton(id string, size core.Points, color core.Color, style core.Style) core.Node {
	return base.Button{TestID: id, LabelFunc: func() string {
		label, _ := a.playbackModeAppearance()
		return label
	}, OnPress: func(core.PressEvent) { a.cyclePlaybackMode() }, Style: style,
		Children: []core.Node{core.Icon{SVGFunc: func() *core.SVG {
			_, svg := a.playbackModeAppearance()
			return svg
		}, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), Color: color}}}}
}

// transport shows one playback mode button alongside the playback controls.
func (a *app) transport(cx *core.Scope, optionsID string, p palette, fg core.Color, size core.Points) []core.Node {
	pl := a.pl
	modeSize := size*0.62 + 16
	sideStyle := core.Style{Width: core.Pt(modeSize), Height: core.Pt(modeSize), Direction: core.Row, AlignItems: core.AlignCenter,
		JustifyContent: core.JustifyCenter, CornerRadius: 999,
		Hover: &core.Style{Background: p.hover}, Active: &core.Style{Background: p.press}}
	playStyle := core.Style{Width: core.Pt(size*1.25 + 16), Height: core.Pt(size*1.25 + 16), CornerRadius: 999,
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		Hover: &core.Style{Background: p.hover}, Active: &core.Style{Background: p.press}}
	playIconColor := p.text
	if p.themed {
		playStyle.Background = p.accent
		playStyle.Gradients = p.accentGradient(135)
		playStyle.ShadowColor = p.accent.Faded(0.42)
		playStyle.ShadowRadius = 10
		playStyle.ShadowOffset = core.Point{Y: 3}
		playStyle.Hover = &core.Style{Opacity: core.Alpha(0.92)}
		playStyle.Active = &core.Style{Opacity: core.Alpha(0.84)}
		playIconColor = p.onAccent
	}
	return []core.Node{core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: size * 0.5}, Children: []core.Node{
		a.playbackModeButton("playback-mode", size*0.62, fg, sideStyle),
		a.roundButton(nil, p, size*0.85, p.text, i18n.T("Previous"), transportPrev, pl.Prev),
		base.Button{Label: i18n.T("Play/Pause"), TestID: "play-pause", OnPress: func(core.PressEvent) { a.toggle() },
			Style: playStyle,
			Children: []core.Node{core.Icon{SVGFunc: func() *core.SVG {
				a.playRev.Get()
				if pl.Playing() {
					return transportPause
				}
				return transportPlay
			}, Style: core.Style{Width: core.Pt(size * 1.12), Height: core.Pt(size * 1.12), Color: playIconColor}}}},
		a.roundButton(nil, p, size*0.85, p.text, i18n.T("Next"), transportNext, pl.Next),
		a.desktopPlaybackOptions(cx, optionsID, size*0.8, fg, sideStyle),
	}}}
}

// progress is the bar of what has played. On the Now Playing view it is
// drawn in white; in the bar, in the theme's gradient with a sculpted
// seasonal thumb when a skin is active.
func (a *app) progress(p palette, nowPlaying bool) core.Node {
	return themedProgress{a: a, p: p, nowPlaying: nowPlaying}
}

type themedProgress struct {
	a          *app
	p          palette
	nowPlaying bool
}

func (tp themedProgress) Render(cx *core.Scope) core.Node {
	a, p := tp.a, tp.p
	track := p.accent
	if tp.nowPlaying {
		track = core.RGB(0xffffff)
	}
	rest := p.press
	if tp.nowPlaying {
		rest = core.RGBA(0xffffff, 0.18)
	}
	pl := a.pl
	dragPct := core.NewSignal(cx, -1.0)
	rangeStyle := core.Style{Height: core.Pt(4), CornerRadius: 2, Background: track}
	if !tp.nowPlaying && p.themed {
		rangeStyle.Height = core.Pt(5)
		rangeStyle.CornerRadius = 2.5
		rangeStyle.Gradients = p.accentGradient(90)
	}
	indStyle := core.Style{Height: core.Pt(4), CornerRadius: 2,
		Margin: core.Edges{Top: 7, Left: 0, Right: 0}, Background: rest}
	if !tp.nowPlaying && p.themed {
		indStyle.Height = core.Pt(5)
		indStyle.CornerRadius = 2.5
		indStyle.Margin = core.Edges{Top: 6.5, Left: 0, Right: 0}
	}
	slider := base.Slider{
		Value: func() base.SliderValue {
			a.tick.Get()
			return base.SingleValue(pl.Position().Seconds())
		},
		Min: func() float64 { return 0 },
		Max: func() float64 {
			a.tick.Get()
			return max(1, pl.Duration().Seconds())
		},
		OnChange: func(v base.SliderValue) {
			dur := max(1, pl.Duration().Seconds())
			dragPct.Set(min(1, max(0, v.End/dur)))
		},
		OnChangeEnd: func(v base.SliderValue) {
			dragPct.Set(-1)
			pl.Seek(time.Duration(v.End * float64(time.Second)))
		},
		Label:          i18n.T("Progress"),
		TestID:         "progress",
		ValueText:      func(v float64) string { return clock(time.Duration(v * float64(time.Second))) },
		Style:          core.Style{Height: core.Pt(18)},
		TrackStyle:     core.Style{Height: core.Pt(18)},
		IndicatorStyle: indStyle,
		RangeStyle:     rangeStyle,
		ThumbStyle:     core.Style{Width: core.Pt(0), Height: core.Pt(0)},
	}
	if tp.nowPlaying || p.thumbSVG == nil {
		return slider
	}
	thumb := core.View{
		TestID:        "progress-theme-thumb",
		PointerEvents: core.PointerEventsNone,
		StyleFunc: func() core.Style {
			pct := dragPct.Get()
			if pct < 0 {
				a.tick.Get()
				dur := pl.Duration().Seconds()
				if dur > 0 {
					pct = min(1, max(0, pl.Position().Seconds()/dur))
				} else {
					pct = 0
				}
			}
			return core.Style{
				Position:      core.Absolute,
				Top:           core.Pt(-1),
				Left:          core.Pct(float32(pct * 100)),
				Width:         core.Pt(20),
				Height:        core.Pt(20),
				AlignItems:    core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Transform:     core.Transform{TranslateXPercent: -50},
				PointerEvents: core.PointerEventsNone,
			}
		},
		Children: []core.Node{icon(p.thumbSVG, 19, p.accent)},
	}
	return core.View{
		Style:    core.Style{Height: core.Pt(18), Width: core.Pct(100), JustifyContent: core.JustifyCenter},
		Children: []core.Node{slider, thumb},
	}
}

// volumeSlider is the volume in the player bar.
func (a *app) volumeSlider(p palette, width core.Points) core.Node {
	pl := a.pl
	rangeStyle := core.Style{Height: core.Pt(4), CornerRadius: 2, Background: p.muted}
	thumbStyle := core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4, Background: p.text}
	if p.themed {
		rangeStyle.Background = p.accent
		rangeStyle.Gradients = p.accentGradient(90)
		thumbStyle = core.Style{Width: core.Pt(10), Height: core.Pt(10), CornerRadius: 5, Background: p.white, BorderWidth: 1.5, BorderColor: p.accent}
	}
	return base.Slider{
		Value: func() base.SliderValue { a.tick.Get(); return base.SingleValue(pl.Volume() * 100) },
		Min:   func() float64 { return 0 },
		Max:   func() float64 { return 100 },
		OnChange: func(v base.SliderValue) {
			a.set.Volume = v.End / 100
			pl.SetVolume(a.set.Volume)
			a.set.save()
		},
		Label:      i18n.T("Volume"),
		TestID:     "bar-volume",
		Style:      core.Style{Width: core.Pt(width), Height: core.Pt(18)},
		TrackStyle: core.Style{Height: core.Pt(18)},
		IndicatorStyle: core.Style{Height: core.Pt(4), CornerRadius: 2,
			Margin: core.Edges{Top: 7, Left: 0, Right: 0}, Background: p.press},
		RangeStyle: rangeStyle,
		ThumbStyle: thumbStyle,
	}
}

// wheelVolumeStep is how much one mouse-wheel notch changes volume.
const wheelVolumeStep = 0.03

func volumeWheelDelta(ev core.WheelEvent) float64 {
	if ev.Touchpad {
		return float64(ev.Delta.Y) / 400
	}
	switch {
	case ev.Delta.Y > 0:
		return wheelVolumeStep
	case ev.Delta.Y < 0:
		return -wheelVolumeStep
	}
	return 0
}

// adjustVolumeByWheel adjusts volume by a fixed step per mouse-wheel notch,
// or proportionally for precise touchpad scrolling.
func (a *app) adjustVolumeByWheel(ev core.WheelEvent) {
	delta := volumeWheelDelta(ev)
	if delta == 0 {
		return
	}
	next := min(1, max(0, a.pl.Volume()+delta))
	if next == a.set.Volume && next == a.pl.Volume() {
		return
	}
	a.set.Volume = next
	a.pl.SetVolume(next)
	a.set.save()
	a.tick.Update(func(n int) int { return n + 1 })
}

func isLosslessStream(st *music.Stream) bool {
	if st == nil {
		return false
	}
	return st.Quality == "lossless" || st.Type == "flac" || st.Type == "wav" || st.Type == "alac"
}
