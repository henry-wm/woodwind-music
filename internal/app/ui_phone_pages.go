package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/local"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// All sources share the phone's editorial layout. The source supplies content,
// while the app keeps navigation, density and listening controls consistent.
func (a *app) phoneHome(cx *core.Scope, p palette) core.Node {
	var body []core.Node
	cx.Effect(func() {
		a.homeRev.Get()
		a.prefetchPhoneHomeBrowses()
	})
	errorMessage := core.NewMemo(cx, func() string {
		a.homeRev.Get()
		return a.homeErr
	})
	localFeature := core.NewMemoFunc(cx, func() homeSectionRow {
		a.homeRev.Get()
		if a.source() != a.local {
			return homeSectionRow{index: -1}
		}
		if tracks := a.recentTracks(12, local.ID); len(tracks) > 0 {
			return homeSectionRow{section: music.Section{
				Title: i18n.T("Recently Played"), Tracks: tracks, MorePage: "recent",
			}}
		}
		at := phoneFeaturedSection(a.home, true)
		if at < 0 {
			return homeSectionRow{index: -1}
		}
		return homeSectionRow{section: a.home.Sections[at], index: at}
	}, samePhoneHomeRow)
	fmEntry := core.NewMemo(cx, func() (entry struct {
		link     music.Link
		srcID    string
		stations bool
	}) {
		a.homeRev.Get()
		if a.source() != a.local {
			entry.link, _ = phoneHomeFMLink(a.home)
			entry.srcID = a.source().Info().ID
			entry.stations = a.can("stations")
		}
		return entry
	})
	body = append(body, core.Dynamic(func(*core.Scope) core.Node {
		if message := errorMessage.Get(); message != "" {
			return a.phoneNotice(p, "phone-home-retry", i18n.T("Couldn't refresh your music"), message, a.reloadHome)
		}
		return core.Group{}
	}), core.Dynamic(func(cx *core.Scope) core.Node {
		if entry := fmEntry.Get(); entry.stations || entry.link.Page != "" {
			return a.phoneGuessYouLike(cx, p, entry.srcID, entry.link, entry.stations)
		}
		if row := localFeature.Get(); row.index >= 0 {
			return a.phoneContinueListening(cx, p, row.section, row.index)
		}
		return core.Group{}
	}))
	body = append(body, a.homeRows(true, func(_ *core.Scope, r homeSectionRow) core.Node {
		if r.expandLink.Page != "" && !sectionHasItems(r.section) {
			return core.Group(a.phoneExpandedLinkFallback(p, r.expandLink, r.expandLoading))
		}
		return core.Group(a.phoneHomeSection(p, r.section, r.index, 3))
	}))

	return a.pageScroll(p, body...)
}

func (a *app) phoneGuessYouLike(cx *core.Scope, p palette, srcID string, link music.Link, stations bool) core.Node {
	track := core.NewMemo(cx, func() *music.Track {
		a.playRev.Get()
		if src, _, _ := radioParts(a.pl.Radio()); src == srcID {
			return a.pl.Current()
		}
		return nil
	})
	playing := func() bool {
		a.playRev.Get()
		return track.Get() != nil && a.pl.Playing()
	}
	starting := core.NewMemo(cx, func() bool {
		a.rev.Get()
		a.playRev.Get()
		src, _, _ := radioParts(a.radioStarting)
		return a.radioStarting != "" && (src == srcID || src == "")
	})
	art := core.NewMemo(cx, func() string {
		if tr := track.Get(); tr != nil {
			return tr.Album.ImageURL
		}
		return ""
	})
	colors := core.NewMemo(cx, func() [2]core.Color {
		tint := p.accent
		if url := art.Get(); url != "" {
			a.artRev.Get()
			tint = a.coverTint(url)
		}
		deep, rich, _ := dailyColors(tint)
		return [2]core.Color{deep, rich}
	})
	open := func() {
		if stations {
			a.open(route{page: pageStations})
		} else {
			a.open(route{page: pageBrowse, id: link.Page})
		}
	}
	subtitle := func() string {
		if starting.Get() {
			return i18n.T("Tuning in…")
		}
		if tr := track.Get(); tr != nil {
			if artist := tr.ArtistNames(); artist != "" {
				return tr.Name + " · " + artist
			}
			return tr.Name
		}
		return i18n.T("Endless mix based on your likes")
	}

	var action core.Node
	if stations {
		action = phoneHomeHeroPlay("phone-fm-play", colors.Get, playing, starting.Get, a.startOrTogglePrimaryStation)
	} else {
		action = phoneHomeHeroButton("phone-fm-open", colors.Get, func() string { return i18n.T("Open") },
			func() *core.SVG { return lucideChevronRight }, nil, open)
	}
	size := phoneHomeHeroCoverSize(cx)
	cover := core.View{Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.NoShrink}, Children: []core.Node{
		core.Dynamic(func(*core.Scope) core.Node {
			if url := art.Get(); url != "" {
				return a.cover(p, url, size, 14)
			}
			white := core.RGB(0xffffff)
			return core.View{TestID: "phone-fm-emblem", Style: core.Style{
				Width: core.Pt(size), Height: core.Pt(size), CornerRadius: 14,
				Background: white.Faded(.14), BorderWidth: 0.75, BorderColor: white.Faded(.24),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			}, Children: []core.Node{icon(lucide.Radio(), size*.42, white)}}
		}),
	}}
	title := i18n.T("Guess You Like")
	return phoneHomeHero("phone-fm-card", title, colors.Get, open,
		phoneHomeHeroCopy(i18n.T("Private FM"), title, subtitle, action), cover)
}

func (a *app) openPhoneSection(pageID string, index int, more string) {
	if more != "" {
		a.open(route{page: pageBrowse, id: more})
		return
	}
	a.open(route{page: pageSection, id: pageID, query: strconv.Itoa(index)})
}

func (a *app) phoneContinueListening(cx *core.Scope, p palette, sec music.Section, index int) core.Node {
	tracks := sec.Tracks
	art := tracks[0].Album.ImageURL
	colors := core.NewMemo(cx, func() [2]core.Color {
		a.artRev.Get()
		deep, rich, _ := dailyColors(a.coverTint(art))
		return [2]core.Color{deep, rich}
	})
	playing := core.NewMemo(cx, func() bool {
		a.playRev.Get()
		_, playing := a.dailyPlaying(tracks)
		return playing
	})
	play := phoneHomeHeroPlay("daily-play", colors.Get, playing.Get, nil, func() {
		if current, _ := a.dailyPlaying(tracks); current {
			a.toggle()
		} else {
			a.playTracks(tracks, 0)
		}
	})
	caption := i18n.Today(a.localTime()) + " · " + i18n.T("Continue listening")
	open := func() { a.openPhoneSection("", index, sec.MorePage) }
	if sec.MorePage == "recent" {
		open = a.openRecent
	}
	return phoneHomeHero("daily", sec.Title, colors.Get, open,
		phoneHomeHeroCopy(caption, tracks[0].Name, tracks[0].ArtistNames, play),
		a.phoneFeatureArt(p, tracks, phoneHomeHeroCoverSize(cx)))
}

func phoneHomeHeroCoverSize(cx *core.Scope) core.Points {
	if cx.Env().Window().Width < 350 {
		return 80
	}
	return 94
}

func phoneHomeHero(id, label string, colors func() [2]core.Color, open func(), content, art core.Node) core.Node {
	return core.View{TestID: id, Role: core.RoleButton, Label: label, OnPress: func(core.PressEvent) { open() },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14, MinHeight: core.Pt(144), Padding: core.All(16),
			Margin: core.Edges{Top: 2}, CornerRadius: 20, Overflow: core.Hidden, Active: &core.Style{Opacity: core.Alpha(.94)}},
		StyleFunc: func() core.Style {
			pair := colors()
			return core.Style{Background: pair[0], Gradients: []core.Gradient{core.LinearGradient(125, pair[0], pair[1])}}
		}, Children: []core.Node{content, art}}
}

func phoneHomeHeroCopy(caption, title string, subtitle func() string, action core.Node) core.Node {
	white := core.RGB(0xffffff)
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 6}, Children: []core.Node{
		core.Text{Content: caption, MaxLines: 1, Style: core.Style{FontSize: 10.5, FontWeight: core.FontWeightMedium, Color: white.Faded(.72)}},
		core.Text{Content: title, MaxLines: 2, Style: core.Style{FontSize: phoneFontTitle, FontWeight: core.FontWeightSemibold, LineHeightMultiple: 1.18, Color: white}},
		core.Text{ContentFunc: subtitle, MaxLines: 1, Style: core.Style{FontSize: 10.5, Color: white.Faded(.74)}},
		action,
	}}
}

func phoneHomeHeroPlay(id string, colors func() [2]core.Color, playing, starting func() bool, play func()) core.Node {
	return phoneHomeHeroButton(id, colors, func() string {
		if playing() {
			return i18n.T("Pause")
		}
		return i18n.T("Play")
	}, func() *core.SVG {
		if playing() {
			return lucidePause
		}
		return lucidePlay
	}, starting, play)
}

func phoneHomeHeroButton(id string, colors func() [2]core.Color, label func() string, glyph func() *core.SVG, disabled func() bool, press func()) core.Node {
	return base.Button{TestID: id, LabelFunc: label, Disabled: disabled, OnPress: func(core.PressEvent) { press() },
		Style: core.Style{Width: core.Pt(48), Height: core.Pt(48), CornerRadius: 24, Background: core.RGB(0xffffff),
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Active: &core.Style{Opacity: core.Alpha(.8)}},
		Children: []core.Node{core.Icon{SVGFunc: glyph, Style: core.Style{Width: core.Pt(22), Height: core.Pt(22)},
			StyleFunc: func() core.Style { return core.Style{Color: colors()[0]} }}}}
}

func (a *app) phoneFeatureArt(p palette, tracks []music.Track, cover core.Points) core.Node {
	var arts []string
	seen := map[string]bool{}
	for _, tr := range tracks {
		if u := tr.Album.ImageURL; u != "" && !seen[u] {
			seen[u] = true
			arts = append(arts, u)
			if len(arts) == 3 {
				break
			}
		}
	}
	if len(arts) <= 1 {
		art := ""
		if len(arts) == 1 {
			art = arts[0]
		}
		return core.View{Style: core.Style{Width: core.Pt(cover), Height: core.Pt(cover), FlexShrink: core.NoShrink, CornerRadius: 14,
			ShadowColor: core.RGBA(0x000000, .26), ShadowRadius: 16, ShadowOffset: core.Point{Y: 6}},
			Children: []core.Node{a.cover(p, art, cover, 14)}}
	}
	var stack []core.Node
	if len(arts) >= 3 {
		back := cover - 16
		stack = append(stack, core.View{PointerEvents: core.PointerEventsNone, Style: core.Style{
			Position: core.Absolute, Top: core.Pt(10), Right: core.Pt(0), Width: core.Pt(back), Height: core.Pt(back),
			CornerRadius: 11, Opacity: core.Alpha(0.72), Transform: core.Transform{Rotate: 8},
		}, Children: []core.Node{a.cover(p, arts[2], back, 11)}})
	}
	mid := cover - 8
	stack = append(stack, core.View{PointerEvents: core.PointerEventsNone, Style: core.Style{
		Position: core.Absolute, Top: core.Pt(5), Right: core.Pt(8), Width: core.Pt(mid), Height: core.Pt(mid),
		CornerRadius: 12, Opacity: core.Alpha(0.88), Transform: core.Transform{Rotate: 4},
	}, Children: []core.Node{a.cover(p, arts[1], mid, 12)}})
	stack = append(stack, core.View{Style: core.Style{
		Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Width: core.Pt(cover), Height: core.Pt(cover),
		CornerRadius: 14, ShadowColor: core.RGBA(0x000000, .28), ShadowRadius: 14, ShadowOffset: core.Point{Y: 5},
	}, Children: []core.Node{a.cover(p, arts[0], cover, 14)}})
	return core.View{TestID: "phone-daily-stack", Style: core.Style{
		Width: core.Pt(cover + 18), Height: core.Pt(cover + 6), FlexShrink: core.NoShrink,
	}, Children: stack}
}

func (a *app) phoneHomeSection(p palette, sec music.Section, index, limit int) []core.Node {
	var body []core.Node
	if len(sec.Tracks) > 0 {
		open := func() { a.openPhoneSection("", index, sec.MorePage) }
		var heading core.Node
		if sec.MorePage == "daily" && a.source() != a.local {
			limit = min(limit, 2)
			label := i18n.T("See All")
			more := base.Button{TestID: "phone-daily-more", Label: label, OnPress: func(core.PressEvent) { open() },
				Style: core.Style{MinHeight: core.Pt(48), Padding: core.Symmetric(0, 8), JustifyContent: core.JustifyCenter,
					Active: &core.Style{Opacity: core.Alpha(.75)}},
				Children: []core.Node{core.Text{Content: label, MaxLines: 1, Style: core.Style{
					FontSize: phoneFontCaption, FontWeight: core.FontWeightMedium, Color: p.accent}}}}
			heading = phoneSectionHeader(p, i18n.T("Daily picks"), more)
		} else {
			heading = a.phoneSectionHeading(p, sec.Title, open)
		}
		body = append(body, heading)
		for i := range min(limit, len(sec.Tracks)) {
			body = append(body, a.phoneTrackRow(p, sec.Tracks, i, ""))
		}
	}
	cards, plainLinks := a.phoneSectionCards(p, sec)
	if len(cards) > 0 {
		// A source can put several content types in one section. Keep the heading
		// once and let its actual artwork set the visual rhythm.
		if len(sec.Tracks) == 0 {
			body = append(body, a.phoneSectionHeading(p, sec.Title, func() { a.openPhoneSection("", index, sec.MorePage) }))
		}
		body = append(body, a.phoneRail(cards))
	}
	if len(plainLinks) > 0 {
		if len(sec.Tracks) == 0 && len(cards) == 0 {
			var more func()
			if sec.MorePage != "" {
				more = func() { a.openPhoneSection("", index, sec.MorePage) }
			}
			body = append(body, a.phoneSectionHeading(p, sec.Title, more))
		}
		body = append(body, a.phonePlainLinkRail(p, plainLinks))
	}
	if sec.Empty != "" && len(sec.Tracks) == 0 && len(cards) == 0 && len(plainLinks) == 0 {
		body = append(body, text(sec.Empty, phoneFontBody, core.FontWeightNormal, p.muted))
	}
	if p.hasBackdrop() && len(body) > 0 {
		return []core.Node{
			core.View{
				Style: core.Style{
					Direction:       core.Column,
					Background:      p.trayBg,
					BorderWidth:     0.75,
					BorderColor:     p.trayBorder,
					CornerRadius:    16,
					Padding:         core.Edges{Top: 2, Right: 12, Bottom: 10, Left: 12},
					Margin:          core.Edges{Top: 10, Bottom: 4},
					BackdropFilters: p.frostFilters(14),
				},
				Children: body,
			},
		}
	}
	if sec.MorePage == "daily" && len(sec.Tracks) > 0 {
		return []core.Node{
			core.View{
				Style: core.Style{
					Direction:    core.Column,
					Background:   p.sidebar,
					CornerRadius: 16,
					Padding:      core.Edges{Top: 2, Right: 12, Bottom: 8, Left: 12},
					Margin:       core.Edges{Top: 12, Bottom: 4},
				},
				Children: body,
			},
		}
	}
	return body
}

func (a *app) phoneSectionCards(p palette, sec music.Section) ([]core.Node, []music.Link) {
	var cards []core.Node
	var plainLinks []music.Link
	wrap := func(card core.Node) {
		cards = append(cards, core.View{Style: core.Style{Width: core.Pt(142), FlexShrink: core.NoShrink}, Children: []core.Node{card}})
	}
	for _, v := range sec.Albums {
		wrap(a.albumCard(p, v))
	}
	for _, v := range sec.Playlists {
		wrap(a.playlistCard(p, v))
	}
	for _, v := range sec.Artists {
		wrap(a.artistCard(p, v))
	}
	for _, v := range sec.Shows {
		wrap(a.showCard(p, v))
	}
	for _, v := range sec.Stations {
		wrap(a.stationCard(p, v))
	}
	for _, v := range sec.Links {
		if strings.TrimSpace(v.ImageURL) == "" {
			plainLinks = append(plainLinks, v)
			continue
		}
		wrap(a.linkCard(p, v))
	}
	return cards, plainLinks
}

func (a *app) phonePlainLinkTile(p palette, link music.Link, subOverride string, fullWidth bool) core.Node {
	bg, border := p.sidebar, p.hairline
	if p.hasBackdrop() {
		bg, border = p.trayBg, p.trayBorder
	}
	sub := link.Subtitle
	if subOverride != "" {
		sub = subOverride
	}
	labels := []core.Node{
		core.Text{Content: link.Title, MaxLines: 1, Style: core.Style{FontSize: phoneFontSong, FontWeight: core.FontWeightMedium, Color: p.text}},
	}
	if strings.TrimSpace(sub) != "" {
		labels = append(labels, core.Text{Content: sub, MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, Color: p.muted}})
	}
	style := core.Style{
		Direction:       core.Row,
		AlignItems:      core.AlignCenter,
		Gap:             11,
		MinHeight:       core.Pt(58),
		Padding:         core.Symmetric(10, 12),
		CornerRadius:    14,
		Background:      bg,
		BorderWidth:     0.75,
		BorderColor:     border,
		BackdropFilters: p.frostFilters(14),
		Active:          &core.Style{Opacity: core.Alpha(0.78)},
	}
	if fullWidth {
		style.Width = core.Pct(100)
	} else {
		style.MinWidth = core.Pt(164)
		style.FlexShrink = core.NoShrink
	}
	return base.Button{
		TestID: "phone-link-" + link.Page,
		Label:  link.Title,
		OnPress: func(core.PressEvent) {
			a.open(route{page: pageBrowse, id: link.Page})
		},
		Style: style,
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:          core.Pt(36),
					Height:         core.Pt(36),
					FlexShrink:     core.NoShrink,
					CornerRadius:   10,
					Background:     p.accentSoft,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{icon(homeLinkIcon(link), 18, p.accent)},
			},
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: labels},
			icon(lucideChevronRight, 16, p.faint),
		},
	}
}

func (a *app) phonePlainLinkRail(p palette, links []music.Link) core.Node {
	var items []core.Node
	for _, l := range links {
		items = append(items, a.phonePlainLinkTile(p, l, "", false))
	}
	return a.phoneRail(items)
}

func (a *app) phoneExpandedLinkFallback(p palette, link music.Link, loading bool) []core.Node {
	sub := link.Subtitle
	if loading {
		sub = i18n.T("Loading…")
	} else if strings.TrimSpace(sub) == "" {
		sub = i18n.T("Browse all")
	}
	body := []core.Node{
		a.phoneSectionHeading(p, link.Title, func() { a.open(route{page: pageBrowse, id: link.Page}) }),
		core.View{Style: core.Style{Margin: core.Edges{Bottom: 10}}, Children: []core.Node{
			a.phonePlainLinkTile(p, link, sub, true),
		}},
	}
	if p.hasBackdrop() {
		return []core.Node{
			core.View{
				Style: core.Style{
					Direction:       core.Column,
					Background:      p.trayBg,
					BorderWidth:     0.75,
					BorderColor:     p.trayBorder,
					CornerRadius:    16,
					Padding:         core.Edges{Top: 2, Right: 12, Bottom: 10, Left: 12},
					Margin:          core.Edges{Top: 10, Bottom: 4},
					BackdropFilters: p.frostFilters(14),
				},
				Children: body,
			},
		}
	}
	return body
}

func (a *app) phoneRail(cards []core.Node) core.Node {
	return core.Scroll{Horizontal: true, HideIndicator: true, Style: core.Style{Margin: core.Edges{Bottom: 10}}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Gap: 12, Padding: core.Edges{Bottom: 6}}, Children: cards},
	}}
}

func (a *app) phoneSectionHeading(p palette, title string, more func()) core.Node {
	var action core.Node = core.Group{}
	if more != nil {
		action = a.phoneIcon(p, "", i18n.T("See All"), lucideChevronRight, p.muted, more)
	}
	return phoneSectionHeader(p, title, action)
}

func phoneSectionHeader(p palette, title string, action core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinHeight: core.Pt(48), Margin: core.Edges{Top: 12, Bottom: 2}}, Children: []core.Node{
		core.Text{Content: title, MaxLines: 1, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: phoneFontSection, FontWeight: core.FontWeightSemibold, Color: p.text}}, action,
	}}
}

// Source navigation is promoted into listening destinations, with stable IDs
// kept for source-provided pages. Unknown destinations remain available below
// the listener's own collection rather than taking over its first screen.
func phoneNavRoute(item music.NavItem) (route, string) {
	switch item.Builtin {
	case "home":
		return route{page: pageHome}, "home"
	case "liked":
		return route{page: pageLiked}, "liked"
	case "savedAlbums":
		return route{page: pageSavedAlbums}, "savedAlbums"
	case "stations":
		return route{page: pageStations}, "stations"
	case "shows":
		return route{page: pageShows}, "shows"
	default:
		return route{page: pageBrowse, id: item.Page}, "browse"
	}
}
func (a *app) phoneShortcut(p palette, id, label string, svg *core.SVG, action func()) core.Node {
	tileStyle := core.Style{Width: core.Pt(34), Height: core.Pt(30), CornerRadius: 10, Background: p.accent.Faded(.07), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}
	if p.themed {
		tileStyle.Width = core.Pt(38)
		tileStyle.Height = core.Pt(34)
		tileStyle.CornerRadius = 12
		tileStyle.Background = p.accentSoft
		tileStyle.Gradients = []core.Gradient{core.LinearGradient(135, p.accent.Faded(0.20), p.accentEnd.Faded(0.18))}
		tileStyle.BorderWidth = 0.75
		tileStyle.BorderColor = p.navActiveBorder
	}
	return base.Button{TestID: id, Label: label, OnPress: func(core.PressEvent) { action() }, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(0), MinHeight: core.Pt(68), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 7, Padding: core.Symmetric(8, 2), CornerRadius: 12, Active: &core.Style{Background: p.hover}}, Children: []core.Node{
		core.View{Style: tileStyle, Children: []core.Node{icon(svg, 19, p.accent)}},
		core.Text{Content: label, MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, FontWeight: core.FontWeightMedium, Color: p.text}},
	}}
}

func (a *app) phoneLibrary(cx *core.Scope, p palette) core.Node {
	var body []core.Node
	likedID := "phone-liked"
	for i, item := range a.phoneNavigationItems() {
		if item.Builtin == "liked" {
			likedID = fmt.Sprintf("source-nav-%d", i)
		}
	}
	storedSub := i18n.T("Offline copies and automatic cache")
	if a.disk != nil {
		if count := len(a.disk.List()); count > 0 {
			storedSub = i18n.Songs(count)
		}
	}
	storedBg := p.sidebar
	storedBorder := p.hairline
	if p.hasBackdrop() {
		storedBg = p.trayBg
		storedBorder = p.trayBorder
	}
	storedCard := base.Button{TestID: "phone-stored", Label: i18n.T("Downloaded Music"), OnPress: func(core.PressEvent) { a.openStored() },
		Style: core.Style{
			FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), MinHeight: core.Pt(96),
			Direction: core.Column, JustifyContent: core.JustifySpaceBetween, Gap: 10, Padding: core.All(14),
			CornerRadius: 16, Background: storedBg, BorderWidth: 0.75, BorderColor: storedBorder,
			BackdropFilters: p.frostFilters(14), Active: &core.Style{Opacity: core.Alpha(0.78)},
		}, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pt(38), Height: core.Pt(38), CornerRadius: 12, Background: p.accentSoft, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{icon(lucideDownload, 19, p.accent)}},
				icon(lucideChevronRight, 16, p.faint),
			}},
			core.View{Style: core.Style{Gap: 3}, Children: []core.Node{
				core.Text{Content: i18n.T("Downloaded Music"), MaxLines: 1, Style: core.Style{FontSize: phoneFontSong, FontWeight: core.FontWeightSemibold, Color: p.text}},
				core.Text{Content: storedSub, MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, Color: p.muted}},
			}},
		}}
	if a.can("liked") {
		likedCount := i18n.Songs(len(a.liked))
		if a.likedBusy && len(a.liked) == 0 {
			likedCount = i18n.T("Loading…")
		}
		likedBg := p.accentSoft
		likedBorder := p.accent.Faded(0.16)
		if p.hasBackdrop() {
			likedBg = p.trayBg
			likedBorder = p.trayBorder
		}
		likedCard := base.Button{TestID: likedID, Label: i18n.T("Liked Songs"), OnPress: func(core.PressEvent) { a.open(route{page: pageLiked}) },
			Style: core.Style{
				FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), MinHeight: core.Pt(96),
				Direction: core.Column, JustifyContent: core.JustifySpaceBetween, Gap: 10, Padding: core.All(14),
				CornerRadius: 16, Background: likedBg, BorderWidth: 0.75, BorderColor: likedBorder,
				BackdropFilters: p.frostFilters(14), Active: &core.Style{Opacity: core.Alpha(0.78)},
			}, Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
					core.View{Style: core.Style{Width: core.Pt(38), Height: core.Pt(38), CornerRadius: 12, Background: p.accent, Gradients: p.accentGradient(135), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{icon(lucideHeart, 19, p.onAccent)}},
					icon(lucideChevronRight, 16, p.muted),
				}},
				core.View{Style: core.Style{Gap: 3}, Children: []core.Node{
					core.Text{Content: i18n.T("Liked Songs"), MaxLines: 1, Style: core.Style{FontSize: phoneFontSong, FontWeight: core.FontWeightSemibold, Color: p.text}},
					core.Text{Content: likedCount, MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, Color: p.muted}},
				}},
			}}
		body = append(body, core.View{TestID: "phone-library-hero", Style: core.Style{Direction: core.Row, Gap: 10, Margin: core.Edges{Top: 2}}, Children: []core.Node{likedCard, storedCard}})
	} else {
		body = append(body, core.View{TestID: "phone-library-hero", Style: core.Style{Direction: core.Row, Margin: core.Edges{Top: 2}}, Children: []core.Node{storedCard}})
	}
	var shortcuts []core.Node
	if a.source() == a.local {
		for _, item := range []struct {
			id, label, page string
			svg             *core.SVG
		}{{"phone-songs", i18n.T("Songs"), "songs", lucideNote}, {"phone-albums", i18n.T("Albums"), "albums", lucideDisc}, {"phone-artists", i18n.T("Artists"), "artists", lucideUser}} {
			it := item
			shortcuts = append(shortcuts, a.phoneShortcut(p, it.id, it.label, it.svg, func() { a.open(route{page: pageBrowse, id: it.page}) }))
		}
	} else {
		for i, item := range a.phoneNavigationItems() {
			target, cap := phoneNavRoute(item)
			if !a.can(cap) || !(cap == "savedAlbums" || cap == "shows" || item.Page == "cloud") {
				continue
			}
			title := item.Title
			if title == "" {
				if cap == "shows" {
					title = i18n.T("Podcasts")
				} else {
					title = i18n.T("Saved Albums")
				}
			}
			shortcuts = append(shortcuts, a.phoneShortcut(p, fmt.Sprintf("source-nav-%d", i), title, sourceNavIcon(item.Icon, target.page), func() { a.open(target) }))
		}
	}
	if len(shortcuts) > 0 {
		shortcutRowStyle := core.Style{Direction: core.Row, Gap: 6, Margin: core.Edges{Top: 10}}
		if p.hasBackdrop() {
			shortcutRowStyle.Background = p.trayBg
			shortcutRowStyle.BorderWidth = 0.75
			shortcutRowStyle.BorderColor = p.trayBorder
			shortcutRowStyle.CornerRadius = 16
			shortcutRowStyle.Padding = core.All(4)
			shortcutRowStyle.BackdropFilters = p.frostFilters(14)
		}
		body = append(body, core.View{Style: shortcutRowStyle, Children: shortcuts})
	}
	body = append(body, a.phoneLibraryRow(p, "phone-recent", i18n.T("Recently Played"), "", lucide.ClockArrowLeft(), a.openRecent))
	if a.source() != a.local {
		var pills []core.Node
		pillBg := p.sidebar
		pillBorder := p.hairline
		if p.hasBackdrop() {
			pillBg = p.trayBg
			pillBorder = p.trayBorder
		}
		for i, item := range a.phoneNavigationItems() {
			target, cap := phoneNavRoute(item)
			if !a.can(cap) || cap == "home" || cap == "liked" || cap == "savedAlbums" || cap == "shows" || item.Page == "cloud" {
				continue
			}
			title := item.Title
			if item.Page == "recent" {
				title = a.accountPlayHistoryTitle()
			} else if title == "" {
				title = i18n.T("Radio")
			}
			dest := target
			pills = append(pills, base.Button{TestID: fmt.Sprintf("source-nav-%d", i), Label: title,
				OnPress: func(core.PressEvent) { a.open(dest) },
				Style:   core.Style{MinHeight: core.Pt(48), FlexShrink: core.NoShrink, JustifyContent: core.JustifyCenter, Active: &core.Style{Opacity: core.Alpha(0.72)}},
				Children: []core.Node{
					core.View{Style: core.Style{
						Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6,
						Padding: core.Symmetric(8, 13), CornerRadius: 18, Background: pillBg,
						BorderWidth: 0.75, BorderColor: pillBorder, BackdropFilters: p.frostFilters(14),
					}, Children: []core.Node{
						icon(sourceNavIcon(item.Icon, dest.page), 15, p.accent),
						core.Text{Content: title, MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, FontWeight: core.FontWeightMedium, Color: p.text}},
					}},
				},
			})
		}
		if len(pills) > 0 {
			body = append(body, core.Scroll{TestID: "phone-library-explore", Horizontal: true, HideIndicator: true,
				Style: core.Style{Margin: core.Edges{Top: 8}}, Children: []core.Node{
					core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: pills},
				}})
		}
	}
	if a.can("playlists") || a.can("createPlaylist") || len(a.mine) > 0 {
		body = append(body, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Margin: core.Edges{Top: 14, Bottom: 6}}, Children: []core.Node{
			core.Text{Content: i18n.T("My Playlists"), Style: core.Style{FlexGrow: 1, FontSize: phoneFontSection, FontWeight: core.FontWeightSemibold, Color: p.text}},
			core.Show{When: func() bool { return a.can("createPlaylist") }, Then: func(*core.Scope) core.Node {
				return a.phoneIcon(p, "new-playlist", i18n.T("New Playlist"), lucidePlus, p.text, a.newPlaylist)
			}},
		}})
		if a.playlistsBusy && len(a.mine) == 0 {
			body = append(body, a.phoneSkeletonRows(p, 2))
		} else if a.playlistsErr != "" {
			body = append(body, a.phoneNotice(p, "phone-library-retry", i18n.T("Couldn't refresh your playlists"), a.playlistsErr, a.reload))
		}
		if len(a.mine) == 0 && !a.playlistsBusy && a.playlistsErr == "" {
			body = append(body, core.View{Style: core.Style{Padding: core.Symmetric(16, 4), Gap: 6}, Children: []core.Node{
				text(i18n.T("Make room for your favorites"), phoneFontBody, core.FontWeightMedium, p.text), core.Text{Content: i18n.T("Create a playlist for your favorite moments"), Style: core.Style{FontSize: phoneFontCaption, Color: p.muted}},
			}})
		}
		for _, list := range a.mine {
			body = append(body, a.phonePlaylistRow(p, list))
		}
	}

	if a.source() == a.local {
		body = append(body, core.View{Style: core.Style{Margin: core.Edges{Top: 20}}, Children: []core.Node{a.phoneLibraryRow(p, "phone-library-import", i18n.T("Add Folder…"), i18n.T("Import local music"), lucideFolder, a.pickFolders)}})
	}
	return a.pageScroll(p, body...)
}

func (a *app) phonePlaylistRow(p palette, pl music.Playlist) core.Node {
	var more core.Node = core.Group{}
	if a.playlistEditable(pl) {
		more = a.phoneIcon(p, "playlist-more-"+pl.ID, i18n.T("More"), lucideMore, p.muted, func() { a.phonePlaylist = pl.ID; a.openPhoneSheet("playlist") })
	}
	sub := playlistLine(pl)
	if sub == "" {
		sub = i18n.Songs(pl.TrackCount)
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 2, MinHeight: core.Pt(68)}, Children: []core.Node{
		base.Button{TestID: "playlist-" + pl.ID, Label: pl.Name, OnPress: func(core.PressEvent) { a.open(route{page: pagePlaylist, id: pl.ID}) }, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 13, Padding: core.Symmetric(8, 0), CornerRadius: 12, Active: &core.Style{Background: p.hover}}, Children: []core.Node{
			a.cover(p, pl.ImageURL, 48, 10), core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 5}, Children: []core.Node{
				core.Text{Content: pl.Name, MaxLines: 2, Style: core.Style{FontSize: phoneFontSong, FontWeight: core.FontWeightNormal, Color: p.text}}, text(sub, phoneFontCaption, core.FontWeightNormal, p.muted),
			}},
		}}, more,
	}}
}

// Secondary destinations look like lightweight list rows; collections and
// artwork, rather than configuration cards, own the library's visual weight.
func (a *app) phoneLibraryRow(p palette, id, title, sub string, svg *core.SVG, action func()) core.Node {
	var labels []core.Node
	labels = append(labels, core.Text{Content: title, MaxLines: 1, Style: core.Style{FontSize: phoneFontBody, FontWeight: core.FontWeightMedium, Color: p.text}})
	if strings.TrimSpace(sub) != "" {
		labels = append(labels, core.Text{Content: sub, MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, Color: p.muted}})
	}
	return base.Button{TestID: id, Label: title, OnPress: func(core.PressEvent) { action() }, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinHeight: core.Pt(52), Gap: 12, Padding: core.Symmetric(8, 4), CornerRadius: 10, Active: &core.Style{Background: p.hover}}, Children: []core.Node{
		icon(svg, 20, p.muted), core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 4}, Children: labels}, icon(lucideChevronRight, 17, p.faint),
	}}
}

func (a *app) phoneNavigationItems() []music.NavItem {
	if nav := a.source().Info().Navigation; len(nav) > 0 {
		return nav
	}
	return []music.NavItem{{Builtin: "home"}, {Builtin: "liked"}, {Builtin: "savedAlbums"}, {Builtin: "shows"}, {Builtin: "stations"}}
}
