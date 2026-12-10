package app

import (
	"errors"
	"strings"
	"time"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// Keep the source and station with the player's radio, including in sessions.
func radioName(src string, st music.Station) string { return src + "\x00" + st.ID + "\x00" + st.Name }

func radioParts(name string) (src, id, label string) {
	parts := strings.SplitN(name, "\x00", 3)
	if len(parts) == 3 {
		return parts[0], parts[1], parts[2]
	}
	return "", "", ""
}

func (a *app) cancelRadioStart() {
	a.radioRequest++
	a.radioStarting = ""
}

// A source can return a batch of unavailable songs. Ask up to three times,
// as upstream does, before leaving the current queue alone.
func (a *app) radioFeed(name string) func(func([]music.Track)) {
	return func(got func([]music.Track)) {
		id, station, _ := radioParts(name)
		src := a.sourceByID(id)
		if src == nil {
			got(nil)
			return
		}
		seeded, usesSeeds := src.(music.LibraryRadio)
		usesSeeds = usesSeeds && seeded.UsesLibrarySeeds(station)
		seen := map[string]bool{}
		if usesSeeds && a.pl.Radio() == name {
			for _, t := range a.pl.Queue() {
				seen[radioTrackKey(t)] = true
				seen[radioSongKey(t)] = true
			}
		}
		go func() {
			var tracks []music.Track
			var err error
			var seeds []music.Track
			attempts := 3
			if usesSeeds {
				seeds, err = a.radioSeeds(src)
				if err != nil {
					attempts = 0
				}
			}
			for tries := 0; tries < attempts && len(tracks) == 0; tries++ {
				var batch []music.Track
				if usesSeeds {
					batch, err = seeded.StationNextFrom(station, pickRadioSeeds(seeds))
				} else {
					batch, err = src.StationNext(station)
				}
				if err != nil {
					if usesSeeds && errors.Is(err, music.ErrUnavailable) {
						continue
					}
					break
				}
				for _, tr := range batch {
					key, song := radioTrackKey(tr), radioSongKey(tr)
					if tr.Unavailable || usesSeeds && (tr.ID == "" || seen[key] || seen[song]) {
						continue
					}
					tracks = append(tracks, tr)
					seen[key], seen[song] = true, true
				}
			}
			a.post(func() {
				if a.sourceByID(id) != src {
					got(nil)
					return
				}
				report := a.radioStarting == name || a.pl.Radio() == name
				got(tracks)
				// Keep the useful seed error after the start callback's generic
				// empty-station message, without reporting a stale request.
				if err != nil && report {
					a.say(err.Error())
				}
				a.playRev.Update(func(n int) int { return n + 1 })
			})
		}()
	}
}

func (a *app) playStation(station music.Station) {
	src := a.source()
	account := a.accountState(src)
	if src.Can("signIn") && account.asked && account.account == nil {
		a.signInSource(src)
		return
	}
	name := radioName(src.Info().ID, station)
	if a.pl.Radio() == name {
		a.cancelRadioStart()
		if !a.pl.Playing() {
			a.toggle()
		}
		a.bump()
		return
	}
	if a.radioStarting == name {
		return
	}
	a.cancelRadioStart()
	request, current := a.radioRequest, a.pl.Current()
	a.radioStarting = name
	a.bump()
	feed := a.radioFeed(name)
	feed(func(tracks []music.Track) {
		if request != a.radioRequest {
			return
		}
		a.radioStarting = ""
		if src != a.source() || a.sourceByID(src.Info().ID) != src || a.pl.Current() != current {
			a.bump()
			return
		}
		if len(tracks) == 0 {
			a.say(i18n.T("This station can't play right now. Try again later."))
		} else {
			a.pl.PlayRadio(name, tracks, feed)
			a.heartbeat()
		}
		a.playRev.Update(func(n int) int { return n + 1 })
		a.bump()
	})
}

func (a *app) startOrTogglePrimaryStation() {
	src := a.source()
	id := src.Info().ID
	if radioSrc, _, _ := radioParts(a.pl.Radio()); radioSrc == id && a.pl.Current() != nil {
		a.toggle()
		return
	}
	if a.radioStarting != "" {
		return
	}
	account := a.accountState(src)
	if src.Can("signIn") && account.asked && account.account == nil {
		a.signInSource(src)
		return
	}
	r := route{page: pageStations, src: id}
	if d := a.extra[r]; d != nil && len(d.stations) > 0 {
		at := max(0, min(d.stationAt, len(d.stations)-1))
		a.playStation(d.stations[at])
		return
	}
	a.cancelRadioStart()
	request := a.radioRequest
	a.radioStarting = id + "\x00\x00"
	a.playRev.Update(func(n int) int { return n + 1 })
	a.bump()
	go func() {
		stations, err := src.Stations()
		a.post(func() {
			if request != a.radioRequest {
				return
			}
			a.radioStarting = ""
			if src != a.source() || a.sourceByID(id) != src {
				a.playRev.Update(func(n int) int { return n + 1 })
				a.bump()
				return
			}
			if err != nil {
				a.say(err.Error())
				a.playRev.Update(func(n int) int { return n + 1 })
				a.bump()
				return
			}
			if len(stations) == 0 {
				a.say(i18n.T("No stations yet"))
				a.playRev.Update(func(n int) int { return n + 1 })
				a.bump()
				return
			}
			d := a.extra[r]
			if d == nil {
				d = &extraData{}
				a.extra[r] = d
			}
			d.stations = stations
			d.loaded = true
			d.err = ""
			at := max(0, min(d.stationAt, len(stations)-1))
			a.playStation(stations[at])
		})
	}()
}

func (a *app) exitRadio() {
	_, _, label := radioParts(a.pl.Radio())
	a.cancelRadioStart()
	a.pl.EndRadio()
	a.playRev.Update(func(n int) int { return n + 1 })
	a.saveSession()
	a.say(i18n.Tf("Left %s", label))
}

const maxSwitchedStations = 4

func (a *app) stationsTitle() string {
	for _, nav := range a.source().Info().Navigation {
		if nav.Builtin == "stations" && nav.Title != "" {
			return nav.Title
		}
	}
	return i18n.T("Radio")
}

type radioTrackView struct {
	current func() *music.Track
	active  func() bool
	artwork func() string
}

func (a *app) stationsPage(cx *core.Scope, p palette, r route) core.Node {
	d := a.extra[r]
	if d == nil || d.busy && !d.loaded {
		return a.loadingPage(p)
	}
	radio := core.NewMemo(cx, func() string { a.playRev.Get(); return a.pl.Radio() })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		few := len(d.stations) > 1 && len(d.stations) <= maxSwitchedStations
		src, playing, label := radioParts(radio.Get())
		current := func() *music.Track {
			a.playRev.Get()
			a.diskRev.Get()
			if src == a.source().Info().ID {
				return a.pl.Current()
			}
			return nil
		}
		active := core.NewMemo(cx, func() bool { return current() != nil })
		artwork := core.NewMemo(cx, func() string {
			if tr := current(); tr != nil {
				return tr.Album.ImageURL
			}
			return ""
		})
		track := radioTrackView{current: current, active: active.Get, artwork: artwork.Get}
		_, starting, _ := radioParts(a.radioStarting)
		for i, st := range d.stations {
			if a.radioStarting != "" && st.ID == starting || a.radioStarting == "" && src == a.source().Info().ID && st.ID == playing {
				d.stationAt = i
			}
		}
		d.stationAt = max(0, min(d.stationAt, len(d.stations)-1))
		if a.phoneLayout(cx) {
			return core.Dynamic(func(cx *core.Scope) core.Node { return a.phoneRadioPage(cx, p, d, r, track) })
		}
		heading := []core.Node{core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
			a.titleBlock(p, a.stationsTitle(), i18n.T("Music without end")),
		}}}
		if few {
			heading = append(heading, a.stationSwitch(p, d))
		}
		direction := core.Row
		if a.phoneLayout(cx) || cx.Env().Window().Width < 1000 {
			direction = core.Column
		}
		body := []core.Node{core.View{Style: core.Style{Direction: direction, AlignItems: core.AlignStretch, Gap: 8}, Children: heading}}
		if d.err != "" {
			body = append(body, text(d.err, 14, core.FontWeightNormal, p.accent),
				a.settingsAction(p, i18n.T("Retry"), "source-retry", d.busy, func() { d.loaded = false; a.loadExtra(r, false); a.bump() }))
		}
		if len(d.stations) == 0 && d.err == "" {
			body = append(body, a.emptyNote(p, i18n.T("No stations yet"), ""))
		}
		if len(d.stations) > 0 {
			body = append(body, core.Dynamic(func(cx *core.Scope) core.Node {
				return a.radioCard(cx, p, d.stations[d.stationAt], track, label)
			}))
			if len(d.stations) > maxSwitchedStations {
				body = append(body, core.View{Style: core.Style{Margin: core.Edges{Top: 28, Bottom: 14}}, Children: []core.Node{text(i18n.T("Stations"), 20, core.FontWeightBold, p.text)}},
					a.cardGrid(p, len(d.stations), func(i int) core.Node { return a.stationCard(p, d.stations[i]) }))
			}
		}
		return a.pageScroll(p, body...)
	})
}

func (a *app) stationSwitch(p palette, d *extraData) core.Node {
	var buttons []core.Node
	for i, st := range d.stations {
		bg, fg := core.Color(0), p.muted
		if i == d.stationAt {
			bg, fg = p.bg, p.text
		}
		buttons = append(buttons, base.Button{TestID: "station-" + st.ID, Label: st.Name,
			OnPress: func(core.PressEvent) {
				d.stationAt = i
				src, _, _ := radioParts(a.pl.Radio())
				if src == a.source().Info().ID || a.radioStarting != "" {
					a.playStation(st)
				}
				a.bump()
			}, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Padding: core.Symmetric(8, 12), CornerRadius: 8, Background: bg,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Hover: &core.Style{Background: p.hover}},
			Children: []core.Node{core.Text{Content: st.Name, MaxLines: 1, Style: core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, Color: fg}}}})
	}
	return core.View{TestID: "station-switch", Style: core.Style{Direction: core.Row, AlignSelf: core.AlignStart, Padding: core.All(3),
		CornerRadius: 11, Background: p.sidebar, Margin: core.Edges{Bottom: 22}, MaxWidth: core.Pct(100)}, Children: buttons}
}

// Match MyGo's 320-point card and 232-point cover, stacking vertically on phones.
func (a *app) radioCard(cx *core.Scope, p palette, first music.Station, track radioTrackView, label string) core.Node {
	white, dark := core.RGB(0xffffff), core.RGB(0x1d1d1f)
	ink := palette{sidebar: white.Faded(.12), faint: white.Faded(.3), hover: white.Faded(.1), press: white.Faded(.16)}
	active := track.active()
	if !active {
		label = first.Name
	}
	phone := a.phoneLayout(cx)
	height, coverSize, pad, gap, titleSize := core.Points(320), core.Points(232), core.Points(40), core.Points(40), core.Points(30)
	direction := core.Row
	if phone {
		height, coverSize, pad, gap, titleSize, direction = 0, min(232, cx.Env().Window().Width-120), 24, 26, 26, core.Column
	} else if cx.Env().Window().Width < 1050 {
		coverSize, pad, gap = 200, 28, 24
	}
	children := []core.Node{core.Dynamic(func(*core.Scope) core.Node {
		artwork := track.artwork()
		if artwork == "" {
			return core.Group{}
		}
		return a.sourceImage(core.Image{Source: imageSource(artwork), ResizeMode: core.Cover, BlurRadius: 60, FadeDuration: 300 * time.Millisecond,
			Style: core.Style{Position: core.Absolute, Top: core.Pt(-40), Left: core.Pt(-40), Right: core.Pt(-40), Bottom: core.Pt(-40), Opacity: core.Alpha(.7)}})
	})}
	children = append(children, core.View{Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0),
		Gradients: []core.Gradient{core.LinearGradient(90, core.RGBA(0x000000, .35), core.RGBA(0x000000, .1))}, PointerEvents: core.PointerEventsNone}})
	info := []core.Node{core.View{Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter}, Children: []core.Node{
		icon(lucide.Radio(), 14, white.Faded(.75)), text(label, 12, core.FontWeightSemibold, white.Faded(.75)),
	}}}
	info = append(info, core.Text{TestID: "radio-title", ContentFunc: func() string {
		if tr := track.current(); tr != nil {
			return tr.Name
		}
		return i18n.T("Hear something new")
	}, MaxLines: 2,
		Style: core.Style{FontSize: titleSize, FontWeight: core.FontWeight(800), LetterSpacing: -.6, LineHeightMultiple: 1.2, Color: white}})
	if !active {
		if first.Description != "" {
			info = append(info, core.Text{Content: first.Description, MaxLines: 2, Style: core.Style{FontSize: 13.5, Color: white.Faded(.75)}})
		}
		start := i18n.T("Start Listening")
		if a.radioStarting != "" {
			start = i18n.T("Tuning in…")
		}
		button := a.pillButton(p, transportPlay, start, white, dark, func() { a.playStation(first) }).(base.Button)
		button.TestID, button.Disabled = "radio-start", func() bool { return a.radioStarting != "" }
		info = append(info, core.View{Style: core.Style{Margin: core.Edges{Top: 18}, AlignItems: core.AlignStart}, Children: []core.Node{button}})
	} else {
		info = append(info, core.Dynamic(func(*core.Scope) core.Node {
			a.playRev.Get()
			status := core.Text{MaxLines: 1, Style: core.Style{FontSize: 14, Color: white.Faded(.7)}}
			if a.pl.Loading() {
				status.Content = i18n.T("Buffering…")
			} else if err := a.pl.Err(); err != "" {
				status.Content = err
			} else if tr := track.current(); tr != nil {
				status.Spans = a.artistSpans(p, *tr, 14, white.Faded(.7))
			}
			return status
		}))
		controls := []core.Node{}
		if a.can("like") {
			controls = append(controls, a.radioLikeButton(track.current, white, ink.hover, false))
		}
		controls = append(controls, base.Button{TestID: "radio-play", Label: i18n.T("Play/Pause"), OnPress: func(core.PressEvent) { a.toggle() },
			Style: core.Style{Width: core.Pt(56), Height: core.Pt(56), CornerRadius: 28, Background: white, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Transition: core.Transition{Duration: 180 * time.Millisecond, Properties: core.TransitionTransform}, Hover: &core.Style{Transform: core.Transform{ScaleX: 1.05, ScaleY: 1.05}}, Active: &core.Style{Transform: core.Transform{ScaleX: .92, ScaleY: .92}}},
			Children: []core.Node{core.Icon{SVGFunc: func() *core.SVG {
				a.playRev.Get()
				if a.pl.Playing() {
					return transportPause
				}
				return transportPlay
			}, Style: core.Style{Width: core.Pt(22), Height: core.Pt(22), Color: dark}}}},
			base.Button{TestID: "radio-next", Label: i18n.T("Next"), OnPress: func(core.PressEvent) { a.pl.Next(); a.heartbeat() },
				Style:    core.Style{Width: core.Pt(44), Height: core.Pt(48), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, CornerRadius: 24, Hover: &core.Style{Background: ink.hover}},
				Children: []core.Node{icon(transportNext, 20, white.Faded(.8))}})
		info = append(info, core.View{Style: core.Style{Direction: core.Row, Gap: 14, AlignItems: core.AlignCenter, Margin: core.Edges{Top: 20, Left: -8}}, Children: controls})
	}
	infoStyle := core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 8}
	if phone {
		infoStyle.Width = core.Pct(100)
	}
	contentStyle := core.Style{Direction: direction, AlignItems: core.AlignCenter, Padding: core.Symmetric(36, pad), Gap: gap}
	if !phone {
		contentStyle.Height = core.Pct(100)
	}
	children = append(children, core.View{Style: contentStyle, Children: []core.Node{
		a.radioCovers(cx, ink, active, track.artwork, coverSize), core.View{Style: infoStyle, Children: info},
	}})
	style := core.Style{CornerRadius: 24, Overflow: core.Hidden, Background: core.RGB(0x232328),
		Gradients: []core.Gradient{core.LinearGradient(135, core.RGB(0x793e43), core.RGB(0x39284f))},
		Shadows:   []core.BoxShadow{{Offset: core.Point{Y: 18}, Blur: 44, Spread: -16, Color: p.cardShade}}}
	if !phone {
		style.Height = core.Pt(height)
	}
	return core.View{TestID: "radio-card", Style: style, Children: children}
}

var filledHeart = transportIcon(`<path d="M20.8 4.6a5.5 5.5 0 0 0-7.8 0l-1 1-1-1a5.5 5.5 0 0 0-7.8 7.8l1 1L12 21l7.8-7.6 1-1a5.5 5.5 0 0 0 0-7.8z"/>`)

func (a *app) radioLikeButton(current func() *music.Track, white, hover core.Color, phone bool) core.Node {
	liked := func() bool {
		a.rev.Get()
		tr := current()
		return tr != nil && a.isTrackLiked(*tr)
	}
	width, size := core.Points(44), core.Points(20)
	muted := white.Faded(.8)
	style := core.Style{Height: core.Pt(48), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, CornerRadius: 24, Hover: &core.Style{Background: hover}}
	if phone {
		width, size, muted = 48, 24, white
		style.Hover, style.Active = nil, &core.Style{Background: hover}
	}
	style.Width = core.Pt(width)
	return base.Button{TestID: "radio-like", Label: i18n.T("Like"), Selected: liked,
		OnPress: func(core.PressEvent) {
			if tr := current(); tr != nil {
				a.toggleTrackLike(*tr)
			}
		},
		Style: style,
		Children: []core.Node{core.Icon{SVGFunc: func() *core.SVG {
			if liked() {
				return filledHeart
			}
			return lucideHeart
		}, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), Color: muted}, StyleFunc: func() core.Style {
			if liked() {
				return core.Style{Color: white}
			}
			return core.Style{}
		}}}}
}

func (a *app) radioCovers(cx *core.Scope, p palette, active bool, artwork func() string, size core.Points) core.Node {
	var covers []core.Node
	if active {
		nextCover := core.NewMemo(cx, func() (cover struct {
			present bool
			url     string
		}) {
			a.playRev.Get()
			a.modeRev.Get()
			a.diskRev.Get()
			order, at := a.pl.PlayOrder()
			if at >= 0 && at+1 < len(order) {
				cover.present, cover.url = true, a.pl.Queue()[order[at+1]].Album.ImageURL
			}
			return cover
		})
		covers = append(covers, core.Dynamic(func(*core.Scope) core.Node {
			next := nextCover.Get()
			if !next.present {
				return core.Group{}
			}
			return core.View{TestID: "radio-next-cover", Style: core.Style{Position: core.Absolute, Top: core.Pt(16), Left: core.Pt(36),
				Width: core.Pt(size - 32), Height: core.Pt(size - 32), CornerRadius: 14, Opacity: core.Alpha(.55), Transform: core.Transform{Rotate: 6, TranslateX: 14},
				Shadows: []core.BoxShadow{{Offset: core.Point{Y: 10}, Blur: 24, Spread: -8, Color: core.RGBA(0x000000, .4)}}}, Children: []core.Node{a.cover(p, next.url, size-32, 14)}}
		}))
	}
	front := core.View{TestID: "radio-cover", Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: 16, Background: p.sidebar,
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Transition: core.Transition{Duration: 600 * time.Millisecond, Properties: core.TransitionTransform},
		Shadows: []core.BoxShadow{{Offset: core.Point{Y: 20}, Blur: 44, Spread: -10, Color: core.RGBA(0x000000, .55)}}}}
	if !active {
		front.Children = []core.Node{icon(lucide.Radio(), 64, core.RGBA(0xffffff, .85))}
	} else {
		front.Children = []core.Node{core.Dynamic(func(*core.Scope) core.Node {
			return a.cover(p, artwork(), size, 16)
		})}
		front.StyleFunc = func() core.Style {
			a.playRev.Get()
			if !a.pl.Playing() {
				return core.Style{Transform: core.Transform{ScaleX: .94, ScaleY: .94}}
			}
			return core.Style{}
		}
	}
	covers = append(covers, front)
	return core.View{Style: core.Style{Width: core.Pt(size + 36), Height: core.Pt(size), FlexShrink: core.NoShrink}, Children: covers}
}

func (a *app) radioChip(cx *core.Scope) core.Node {
	radio := core.NewMemo(cx, func() string { a.playRev.Get(); return a.pl.Radio() })
	return core.Dynamic(func(*core.Scope) core.Node {
		_, _, label := radioParts(radio.Get())
		if label == "" {
			return core.Group{}
		}
		white := core.RGB(0xffffff)
		return base.Button{TestID: "radio-leave", Label: i18n.Tf("Leave %s", label), OnPress: func(core.PressEvent) { a.exitRadio() },
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, AlignSelf: core.AlignStart, Gap: 6, Padding: core.Symmetric(6, 10),
				Margin: core.Edges{Bottom: 8}, CornerRadius: 999, Background: white.Faded(.12), Hover: &core.Style{Background: white.Faded(.2)}},
			Children: []core.Node{icon(lucide.Radio(), 12, white.Faded(.8)), text(label, 12, core.FontWeightMedium, white.Faded(.8)), icon(lucideX, 12, white.Faded(.6))}}
	})
}
