package app

import (
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/lyrics"
)

// The cover and lyrics occupy the same stage; controls stay within thumb reach.
func (a *app) phoneNowPlaying(cx *core.Scope, p palette) core.Node {
	lyrics := a.phoneLyrics
	track := a.displayedTrack(cx)
	white := core.RGB(0xffffff)
	ink := palette{bg: core.RGB(0x202024), text: white, muted: core.RGBA(0xffffff, 0.6), faint: core.RGBA(0xffffff, 0.3),
		sidebar: core.RGBA(0xffffff, 0.1), hover: core.RGBA(0xffffff, 0.1), press: core.RGBA(0xffffff, 0.16), accent: white, onAccent: p.bg}
	sideStyle := core.Style{Width: core.Pt(48), Height: core.Pt(48), FlexShrink: core.NoShrink, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		CornerRadius: 24, Active: &core.Style{Background: ink.press}}
	fade, slide := core.NewAnimatedValue(cx, 1), core.NewAnimatedValue(cx, 0)
	if !cx.Env().ReduceMotion() {
		fade.Set(0)
		slide.Set(48)
		cx.StartAnimation(core.Parallel(core.Timing(fade, 1, core.TimingConfig{Duration: 220 * time.Millisecond}),
			core.Timing(slide, 0, core.TimingConfig{Duration: 260 * time.Millisecond})), nil)
	}
	return core.View{TestID: "phone-now-playing", Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0),
		ZIndex: 10, Direction: core.Column, Background: ink.bg, PaddingEnv: core.EnvAll(core.EnvSafeArea),
		Animated: &core.AnimatedStyle{Opacity: fade, TranslateY: slide}}, StyleFunc: func() core.Style {
		a.playRev.Get()
		a.artRev.Get()
		tint := core.RGB(0x525363)
		if tr := a.pl.Current(); tr != nil {
			if c := a.coverTint(tr.Album.ImageURL); c != 0 {
				tint = c
			}
		}
		top, bottom := nowPlayingColors(tint)
		return core.Style{Gradients: []core.Gradient{core.LinearGradient(165, top, bottom)}}
	}, Children: []core.Node{
		core.View{TestID: "phone-player-header", PanActivation: core.PanActivation{ActiveOffsetY: 12, FailOffsetX: 24}, OnPan: func(e core.PanEvent) {
			if e.Phase == core.GestureEnded && (e.Translation.Y > 70 || e.Velocity.Y > 800) {
				a.closeNowPlaying()
			}
		}, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Height: core.Pt(56), FlexShrink: core.NoShrink, Padding: core.Symmetric(0, 12)}, Children: []core.Node{
			a.phoneIcon(ink, "np-close", i18n.T("Close"), lucideChevronDown, white, a.closeNowPlaying),
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), AlignItems: core.AlignCenter}, Children: []core.Node{
				text(i18n.T("Now Playing"), 10.5, core.FontWeightMedium, ink.muted),
				core.Text{ContentFunc: func() string {
					a.playRev.Get()
					if tr := a.pl.Current(); tr != nil {
						if src := a.sourceByID(tr.Source); src != nil {
							if src == a.local {
								return i18n.T("Local Files")
							}
							return src.Info().Name
						}
					}
					return ""
				}, MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, FontWeight: core.FontWeightMedium, Color: white, Margin: core.Edges{Top: 3}}},
			}},
			core.View{Style: core.Style{Width: core.Pt(48), Height: core.Pt(48), FlexShrink: core.NoShrink}},
		}},
		core.Dynamic(func(cx *core.Scope) core.Node {
			tr := track.Get()
			if tr == nil {
				return a.emptyNote(ink, i18n.T("Not Playing"), i18n.T("Choose a song to start listening"))
			}
			status := core.NewMemo(cx, func() string {
				a.playRev.Get()
				return a.phonePlayerStatusText()
			})
			safe, size := cx.Env().SafeArea(), cx.Env().Window()
			coverSize := min(size.Width-safe.Left-safe.Right-64, max(96, size.Height-safe.Top-safe.Bottom-344-core.Points(max(0, cx.Env().FontScale()-1))*100), 340)
			return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), Padding: core.Edges{Left: 24, Right: 24, Bottom: 12}, Direction: core.Column}, Children: []core.Node{
				core.View{TestID: "phone-player-stage", Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinHeight: core.Pt(0), Overflow: core.Hidden}, Children: []core.Node{
					core.Show{When: lyrics.Get, Then: func(cx *core.Scope) core.Node { return a.lyricsPane(cx, white) }, Else: func(cx *core.Scope) core.Node {
						return core.View{Style: core.Style{FlexGrow: 1, Direction: core.Column, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 14},
							PanActivation: core.PanActivation{ActiveOffsetX: 24, FailOffsetY: 16}, OnPan: func(e core.PanEvent) {
								if e.Phase == core.GestureEnded && (e.Translation.X > 60 || e.Translation.X < -60) {
									lyrics.Set(true)
								}
							}, Children: []core.Node{
								base.Button{TestID: "np-cover", Label: i18n.T("Lyrics"), OnPress: func(core.PressEvent) { lyrics.Set(true) },
									Style: core.Style{Width: core.Pt(coverSize), Height: core.Pt(coverSize), CornerRadius: 20,
										ShadowColor: core.RGBA(0x000000, 0.35), ShadowRadius: 30, ShadowOffset: core.Point{Y: 16}}, Children: []core.Node{a.cover(ink, tr.Album.ImageURL, coverSize, 20)}},
								a.phoneCoverLyric(cx, func() { lyrics.Set(true) }),
							}}
					}},
				}},
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, FlexShrink: core.NoShrink}, StyleFunc: func() core.Style {
					if lyrics.Get() {
						return core.Style{Padding: core.Edges{Top: 4, Bottom: 4}}
					}
					return core.Style{Padding: core.Edges{Top: 8, Bottom: 10}}
				}, Children: []core.Node{
					core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 6}, Children: []core.Node{
						a.radioChip(cx),
						core.Text{TestID: "np-title", Content: tr.Name, MaxLines: 1, Style: core.Style{FontSize: phoneFontTitle, FontWeight: core.FontWeightSemibold, Color: white}},
						core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
							core.Show{When: func() bool { return !lyrics.Get() }, Then: func(*core.Scope) core.Node {
								return core.Text{Content: tr.ArtistNames(), MaxLines: 1, Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: phoneFontTranslation, Color: ink.muted}}
							}},
							core.Dynamic(func(*core.Scope) core.Node {
								label := status.Get()
								if label == "" {
									return core.Group{}
								}
								badgeBg := core.RGBA(0xffffff, 0.13)
								badgeColor := core.RGBA(0xffffff, 0.86)
								if a.pl.Err() != "" {
									badgeBg = core.RGBA(0xe64b53, 0.28)
									badgeColor = core.RGB(0xffc9cc)
								}
								return base.Button{TestID: "np-details", Label: i18n.T("Details"), OnPress: func(core.PressEvent) {
									if err := a.pl.Err(); err != "" {
										a.phoneMessage = err
										a.openPhoneSheet("playback-error")
									} else if cur := a.pl.Current(); cur != nil {
										a.phoneTrack = *cur
										a.openPhoneSheet("info")
									}
								}, Style: core.Style{FlexShrink: core.NoShrink, Padding: core.Symmetric(3, 8), CornerRadius: 9, Background: badgeBg, BorderWidth: 0.5, BorderColor: core.RGBA(0xffffff, 0.18), Active: &core.Style{Opacity: core.Alpha(0.75)}}, Children: []core.Node{
									core.Text{TestID: "np-status", Content: label, MaxLines: 1, Style: core.Style{FontSize: 10, FontWeight: core.FontWeightMedium, Color: badgeColor}},
								}}
							}),
						}},
					}},
					core.Show{When: func() bool { return a.canLikeTrack(*tr) }, Then: func(*core.Scope) core.Node {
						return a.npLikeButton(p, *tr, 23, core.Style{Width: core.Pt(48), Height: core.Pt(48), FlexShrink: core.NoShrink, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, CornerRadius: 24, Active: &core.Style{Background: ink.press}})
					}},
				}},
				a.phoneProgress(ink),
				core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, FlexShrink: core.NoShrink}, Children: []core.Node{
					core.Text{ContentFunc: func() string { a.tick.Get(); return clock(a.pl.Position()) }, Style: core.Style{FontSize: 10.5, Color: ink.muted}},
					core.Text{ContentFunc: func() string { a.tick.Get(); return clock(a.pl.Duration()) }, Style: core.Style{FontSize: 10.5, Color: ink.muted}},
				}},
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, FlexShrink: core.NoShrink}, StyleFunc: func() core.Style {
					if lyrics.Get() {
						return core.Style{Padding: core.Symmetric(4, 0)}
					}
					return core.Style{Padding: core.Symmetric(12, 0)}
				}, Children: []core.Node{
					a.playbackModeButton("np-playback-mode", 18, white, sideStyle),
					base.Button{TestID: "np-previous", Label: i18n.T("Previous"), Style: sideStyle,
						OnPress: func(core.PressEvent) { a.pl.Prev() }, Children: []core.Node{icon(lucidePrev, 20, white)}},
					a.phonePlayButton(ink, "np-play-pause", 28),
					base.Button{TestID: "np-next", Label: i18n.T("Next"), Style: sideStyle,
						OnPress: func(core.PressEvent) { a.pl.Next() }, Children: []core.Node{icon(lucideNext, 20, white)}},
					base.Button{TestID: "np-playback-options", LabelFunc: a.playbackOptionsLabel, Style: sideStyle,
						Expanded: func() bool { return a.phoneSheet.Get() == "playback-options" },
						OnPress:  func(core.PressEvent) { a.openPhoneSheet("playback-options") },
						Children: []core.Node{a.playbackOptionsFace("np-playback-options", 20, white, p.accent)}},
				}},
			}}
		}),
	}}
}

func (a *app) phoneCoverLyric(cx *core.Scope, openLyrics func()) core.Node {
	words := a.currentLyrics(cx)
	line := core.NewMemo(cx, func() string {
		a.tick.Get()
		w := words.Get()
		if !w.loaded || len(w.lines) == 0 {
			return ""
		}
		if i := lyrics.Index(w.lines, a.pl.Position()); i >= 0 {
			return strings.TrimSpace(w.lines[i].Text)
		}
		for _, l := range w.lines {
			if s := strings.TrimSpace(l.Text); s != "" {
				return s
			}
		}
		return ""
	})
	return base.Button{
		TestID: "np-cover-lyric",
		Label:  i18n.T("Lyrics"),
		OnPress: func(core.PressEvent) {
			if openLyrics != nil {
				openLyrics()
			}
		},
		Style: core.Style{
			Width:          core.Pct(100),
			MinHeight:      core.Pt(24),
			FlexShrink:     core.NoShrink,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Padding:        core.Symmetric(2, 4),
			Active:         &core.Style{Opacity: core.Alpha(0.75)},
		},
		Children: []core.Node{
			core.Text{
				TestID:      "np-cover-lyric-text",
				ContentFunc: line.Get,
				MaxLines:    1,
				Style: core.Style{
					Width:     core.Pct(100),
					FontSize:  phoneFontSong,
					Color:     core.RGBA(0xffffff, 0.8),
					TextAlign: core.TextAlignCenter,
				},
			},
		},
	}
}

func (a *app) phonePlayerStatusText() string {
	if a.pl.Err() != "" {
		return i18n.T("Playback unavailable") + " · " + i18n.T("Details")
	}
	if stream := a.pl.Stream(); stream != nil {
		label := strings.ToUpper(stream.Type)
		if isLosslessStream(stream) {
			label = i18n.T("Lossless") + " · " + label
		}
		return label
	}
	return ""
}

func (a *app) phoneProgress(p palette) core.Node {
	return phoneThemedProgress{a: a, p: p}
}

type phoneThemedProgress struct {
	a *app
	p palette
}

func (tp phoneThemedProgress) Render(cx *core.Scope) core.Node {
	a, p := tp.a, tp.p
	thumbSVG := a.palette(cx).thumbSVG
	dragPct := core.NewSignal(cx, -1.0)
	thumbStyle := core.Style{Width: core.Pt(9), Height: core.Pt(9), CornerRadius: 5, Background: p.text}
	if thumbSVG != nil {
		thumbStyle = core.Style{Width: core.Pt(0), Height: core.Pt(0)}
	}
	// A large invisible track makes a thin progress line easy to drag.
	slider := base.Slider{TestID: "progress", Label: i18n.T("Progress"),
		Value: func() base.SliderValue { a.tick.Get(); return base.SingleValue(a.pl.Position().Seconds()) },
		Min:   func() float64 { return 0 }, Max: func() float64 { a.tick.Get(); return max(1, a.pl.Duration().Seconds()) },
		OnChange: func(v base.SliderValue) {
			dur := max(1, a.pl.Duration().Seconds())
			dragPct.Set(min(1, max(0, v.End/dur)))
		},
		OnChangeEnd: func(v base.SliderValue) {
			dragPct.Set(-1)
			a.pl.Seek(time.Duration(v.End * float64(time.Second)))
		},
		ValueText:      func(v float64) string { return clock(time.Duration(v * float64(time.Second))) },
		Style:          core.Style{Height: core.Pt(36), FlexShrink: core.NoShrink}, TrackStyle: core.Style{Height: core.Pt(36)},
		IndicatorStyle: core.Style{Height: core.Pt(3), Margin: core.Edges{Top: 16}, CornerRadius: 2, Background: p.faint},
		RangeStyle:     core.Style{Height: core.Pt(3), CornerRadius: 2, Background: p.text},
		ThumbStyle:     thumbStyle,
	}
	if thumbSVG == nil {
		return slider
	}
	thumb := core.View{
		TestID:        "phone-progress-theme-thumb",
		PointerEvents: core.PointerEventsNone,
		StyleFunc: func() core.Style {
			pct := dragPct.Get()
			if pct < 0 {
				a.tick.Get()
				if dur := a.pl.Duration().Seconds(); dur > 0 {
					pct = min(1, max(0, a.pl.Position().Seconds()/dur))
				} else {
					pct = 0
				}
			}
			return core.Style{
				Position:       core.Absolute,
				Top:            core.Pt(8),
				Left:           core.Pct(float32(pct * 100)),
				Width:          core.Pt(20),
				Height:         core.Pt(20),
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Transform:      core.Transform{TranslateXPercent: -50},
				PointerEvents:  core.PointerEventsNone,
			}
		},
		Children: []core.Node{icon(thumbSVG, 18, p.text)},
	}
	return core.View{
		Style:    core.Style{Height: core.Pt(36), FlexShrink: core.NoShrink, Width: core.Pct(100)},
		Children: []core.Node{slider, thumb},
	}
}
