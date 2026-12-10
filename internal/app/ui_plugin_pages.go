package app

import (
	"fmt"
	"sort"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

type extraData struct {
	busy, loaded, more bool
	err, draft         string
	stationAt          int
	shows              []music.Show
	show               *music.Show
	stations           []music.Station
	albums             []music.Album
	tracks             []music.Track
	comments           []music.Comment
}

func (a *app) loadExtra(r route, more bool) {
	d := a.extra[r]
	if d == nil {
		d = &extraData{}
		a.extra[r] = d
	}
	if d.busy || d.loaded && !more {
		return
	}
	d.busy = true
	d.err = ""
	src := a.source()
	offset := 0
	if more {
		switch r.page {
		case pageShow:
			offset = len(d.tracks)
		case pageComments:
			offset = len(d.comments)
		case pageSavedAlbums:
			offset = len(d.albums)
		}
	}
	go func() {
		var err error
		var result extraData
		switch r.page {
		case pageShows:
			result.shows, err = src.Shows()
		case pageShow:
			var page *music.ShowPage
			page, err = src.Show(r.id, offset)
			if page != nil {
				result.show = &page.Show
				result.tracks = page.Episodes
				result.more = page.More
			} else if err == nil {
				err = errNoAnswer
			}
		case pageStations:
			result.stations, err = src.Stations()
		case pageComments:
			var page *music.CommentPage
			page, err = src.Comments(r.id, offset)
			if page != nil {
				result.comments = page.Comments
				result.more = page.More
			} else if err == nil {
				err = errNoAnswer
			}
		case pageSavedAlbums:
			var page *music.AlbumList
			page, err = src.SavedAlbums(offset)
			if page != nil {
				result.albums = page.Albums
				result.more = page.More
			} else if err == nil {
				err = errNoAnswer
			}
		}
		a.post(func() {
			if src != a.source() || a.extra[r] != d {
				return
			}
			d.busy = false
			if err != nil {
				d.err = err.Error()
			} else {
				if !more {
					d.shows = nil
					d.stations = nil
					d.tracks = nil
					d.comments = nil
					d.albums = nil
				}
				d.shows = result.shows
				d.stations = result.stations
				d.show = result.show
				d.tracks = append(d.tracks, result.tracks...)
				d.comments = append(d.comments, result.comments...)
				d.albums = append(d.albums, result.albums...)
				d.more = result.more
				d.loaded = true
			}
			a.bump()
		})
	}()
}
func (a *app) showCard(p palette, show music.Show) core.Node {
	return a.cardFrame(p, show.Name, show.Publisher, 10, a.coverArt(p, show.ImageURL, 10, lucideNote), func() { a.open(route{page: pageShow, id: show.ID}) })
}
func (a *app) stationCard(p palette, station music.Station) core.Node {
	return a.cardFrame(p, station.Name, station.Description, 10, a.coverArt(p, station.ImageURL, 10, lucide.Radio()), func() { a.playStation(station) })
}
func (a *app) builtinTitle(builtin, fallback string) string {
	for _, item := range a.source().Info().Navigation {
		if item.Builtin == builtin && item.Title != "" {
			return item.Title
		}
	}
	return i18n.T(fallback)
}

func (a *app) extraPage(cx *core.Scope, p palette, r route) core.Node {
	d := a.extra[r]
	if d == nil || d.busy && !d.loaded {
		return a.loadingPage(p)
	}
	var body []core.Node
	title := a.builtinTitle("shows", "Podcasts")
	if r.page == pageComments {
		title = i18n.T("Comments")
	}
	if r.page == pageSavedAlbums {
		title = a.builtinTitle("savedAlbums", "Saved Albums")
	}
	if d.show != nil {
		title = d.show.Name
	}
	body = append(body, a.titleBlock(p, title, ""))
	if d.err != "" {
		body = append(body, text(d.err, 14, core.FontWeightNormal, p.accent), a.settingsAction(p, i18n.T("Retry"), "source-retry", d.busy, func() { d.loaded = false; a.loadExtra(r, false); a.bump() }))
	}
	if d.show != nil {
		show := *d.show
		if show.Publisher != "" || show.EpisodeCount > 0 {
			var meta []core.Node
			if show.Publisher != "" {
				if show.PublisherPage != "" {
					pageID := show.PublisherPage
					meta = append(meta, base.Button{TestID: "show-publisher", Label: show.Publisher,
						OnPress:  func(core.PressEvent) { a.open(route{page: pageBrowse, id: pageID}) },
						Style:    core.Style{Padding: core.Symmetric(2, 0), Hover: &core.Style{Opacity: core.Alpha(0.75)}},
						Children: []core.Node{text(show.Publisher, 13.5, core.FontWeightMedium, p.accent)}})
				} else {
					meta = append(meta, text(show.Publisher, 13.5, core.FontWeightNormal, p.muted))
				}
			}
			if show.EpisodeCount > 0 {
				if len(meta) > 0 {
					meta = append(meta, text(" · ", 13.5, core.FontWeightNormal, p.muted))
				}
				epText := i18n.Tf("%d episodes", show.EpisodeCount)
				if show.EpisodeCount == 1 {
					epText = i18n.T("1 episode")
				}
				meta = append(meta, text(epText, 13.5, core.FontWeightNormal, p.muted))
			}
			body = append(body, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Margin: core.Edges{Bottom: 8}}, Children: meta})
		}
		if show.Description != "" {
			body = append(body, text(show.Description, 14, core.FontWeightNormal, p.muted))
		}
		if a.can("subscribeShow") {
			label := i18n.T("Subscribe")
			if show.Subscribed {
				label = i18n.T("Unsubscribe")
			}
			src := a.source()
			body = append(body, a.settingsAction(p, label, "show-subscribe", d.busy, func() { a.sourceAction(src, func() error { return src.SubscribeShow(show.ID, !show.Subscribed) }, nil) }))
		}
		episodes := &songRows{tracks: d.tracks}
		list := a.trackRows(p, func() *songRows { return episodes }, songListOptions{covers: true})
		list.Viewport = core.ListViewportParent
		body = append(body, a.playButtons(p, func() []music.Track { return d.tracks }), list)
	}
	if len(d.shows) > 0 {
		body = append(body, a.cardGrid(p, len(d.shows), func(i int) core.Node { return a.showCard(p, d.shows[i]) }))
	}
	if len(d.albums) > 0 {
		body = append(body, a.cardGrid(p, len(d.albums), func(i int) core.Node { return a.albumCard(p, d.albums[i]) }))
	}
	for _, comment := range d.comments {
		c := comment
		children := []core.Node{text(c.Author, 14, core.FontWeightSemibold, p.text), text(music.FormatCommentText(c.Text), 14, core.FontWeightNormal, p.text)}
		if a.can("likeComment") {
			src := a.source()
			children = append(children, a.settingsAction(p, fmt.Sprintf("♥ %d", c.Likes), "comment-like-"+c.ID, false, func() { a.sourceAction(src, func() error { return src.LikeComment(r.id, c.ID, !c.Liked) }, nil) }))
		}
		body = append(body, core.View{Style: core.Style{Gap: 8, Padding: core.All(16), Background: p.sidebar, CornerRadius: 12, Margin: core.Edges{Bottom: 12}}, Children: children})
	}
	if r.page == pageComments && a.can("postComment") {
		src := a.source()
		body = append(body, base.Input{TestID: "comment-text", Label: i18n.T("Write a comment"), Placeholder: i18n.T("Write a comment"), Value: func() string { return d.draft }, OnChange: func(v string) { d.draft = v }, Style: core.Style{Height: core.Pt(48), Padding: core.All(12), Background: p.sidebar, Color: p.text, CornerRadius: 12}},
			a.settingsAction(p, i18n.T("Send"), "comment-send", false, func() {
				value := d.draft
				if value == "" {
					return
				}
				a.sourceAction(src, func() error { _, err := src.PostComment(r.id, value); return err }, nil)
			}))
	}
	if d.more {
		body = append(body, a.settingsAction(p, i18n.T("Load More"), "source-load-more", d.busy, func() { a.loadExtra(r, true); a.bump() }))
	}
	if d.loaded && len(body) == 1 {
		body = append(body, text(i18n.T("Nothing here"), 14, core.FontWeightNormal, p.muted))
	}
	return a.pageScroll(p, body...)
}

func (a *app) sourceNavigation(p palette, r route, phone bool) []core.Node {
	var rows []core.Node
	add := func(id, title string, svg *core.SVG, target route) {
		action := func() { a.open(target) }
		if phone {
			rows = append(rows, a.phoneLibraryRow(p, id, title, "", svg, action))
		} else {
			selected := r.page == target.page && r.id == target.id
			if target.page == pagePlaylists {
				selected = r.page == pagePlaylists || r.page == pagePlaylist
			}
			rows = append(rows, a.navItem(p, id, svg, title, selected, action))
		}
	}
	storedAdded := false
	addStored := func() {
		if phone || storedAdded {
			return
		}
		rows = append(rows, a.navItem(p, "nav-stored", lucide.Download(), i18n.T("Downloaded Music"), r.page == pageStored, a.openStored))
		storedAdded = true
	}
	showPlaylists := !phone && (a.can("playlists") || a.can("createPlaylist"))
	if a.source() == a.local {
		add("nav-home", i18n.T("Home"), lucideHome, route{page: pageHome})
		add("nav-recent", i18n.T("Recently Played"), lucide.ClockArrowLeft(), route{page: pageRecent})
		add("nav-songs", i18n.T("Songs"), lucideNote, route{page: pageBrowse, id: "songs"})
		add("nav-albums", i18n.T("Albums"), lucideDisc, route{page: pageBrowse, id: "albums"})
		add("nav-artists", i18n.T("Artists"), lucideUser, route{page: pageBrowse, id: "artists"})
		add("nav-liked", i18n.T("Liked Songs"), lucideHeart, route{page: pageLiked})
		if showPlaylists {
			add("nav-playlists", i18n.T("Playlists"), lucideList, route{page: pagePlaylists})
		}
		addStored()
		return rows
	}
	nav := a.source().Info().Navigation
	if len(nav) > 0 {
		hasPlaylists := false
		for _, item := range nav {
			if item.Builtin == "playlists" {
				hasPlaylists = true
				break
			}
		}
		playlistsAdded := false
		for i, item := range nav {
			target := route{page: pageBrowse, id: item.Page}
			capability := "browse"
			switch item.Builtin {
			case "home":
				target = route{page: pageHome}
				capability = "home"
			case "liked":
				target = route{page: pageLiked}
				capability = "liked"
			case "playlists":
				target = route{page: pagePlaylists}
				capability = "playlists"
			case "shows":
				target = route{page: pageShows}
				capability = "shows"
			case "stations":
				target = route{page: pageStations}
				capability = "stations"
			case "savedAlbums":
				target = route{page: pageSavedAlbums}
				capability = "savedAlbums"
			}
			if target.page == pageBrowse && target.id == "daily" {
				continue // Daily picks are available from Home.
			}
			if a.can(capability) {
				title := item.Title
				if title == "" {
					switch target.page {
					case pageHome:
						title = i18n.T("Home")
					case pageLiked:
						title = i18n.T("Liked Songs")
					case pagePlaylists:
						title = i18n.T("Playlists")
					case pageSavedAlbums:
						title = i18n.T("Saved Albums")
					case pageShows:
						title = i18n.T("Podcasts")
					case pageStations:
						title = i18n.T("Radio")
					default:
						title = item.Page
					}
				}
				if item.Page == "recent" {
					title = a.accountPlayHistoryTitle()
				}
				id := fmt.Sprintf("source-nav-%d", i)
				if target.page == pagePlaylists {
					id = "nav-playlists"
					playlistsAdded = true
				}
				add(id, title, sourceNavIcon(item.Icon, target.page), target)
				if target.page == pageBrowse && target.id == "cloud" {
					addStored()
				}
				if target.page == pageLiked && showPlaylists && !hasPlaylists && !playlistsAdded {
					add("nav-playlists", i18n.T("Playlists"), lucideList, route{page: pagePlaylists})
					playlistsAdded = true
				}
			}
		}
		if showPlaylists && !playlistsAdded {
			add("nav-playlists", i18n.T("Playlists"), lucideList, route{page: pagePlaylists})
		}
	} else {
		playlistsAdded := false
		for _, item := range []struct {
			cap, label string
			page       pageKind
		}{{"home", i18n.T("Home"), pageHome}, {"liked", i18n.T("Liked Songs"), pageLiked}, {"savedAlbums", i18n.T("Saved Albums"), pageSavedAlbums}, {"shows", i18n.T("Podcasts"), pageShows}, {"stations", i18n.T("Radio"), pageStations}} {
			if a.can(item.cap) {
				add("source-"+item.cap, item.label, sourceNavIcon("", item.page), route{page: item.page})
				if item.page == pageLiked && showPlaylists && !playlistsAdded {
					add("nav-playlists", i18n.T("Playlists"), lucideList, route{page: pagePlaylists})
					playlistsAdded = true
				}
			}
		}
		if showPlaylists && !playlistsAdded {
			add("nav-playlists", i18n.T("Playlists"), lucideList, route{page: pagePlaylists})
		}
	}
	add("nav-recent", i18n.T("Recently Played"), lucide.ClockArrowLeft(), route{page: pageRecent})
	addStored()
	return rows
}

func (a *app) phoneSources(p palette) core.Node {
	var rows []core.Node
	if src := a.source(); src != a.local && (a.account != nil || a.can("account") || a.can("signIn")) {
		closeAction := func(action func()) func() { return func() { a.phoneSheet.Set(""); action() } }
		cardBg := p.sidebar
		cardBorder := p.hairline
		if p.themed {
			if p.trayBg != 0 {
				cardBg = p.trayBg
			}
			if p.popupBorder != 0 {
				cardBorder = p.popupBorder
			}
		}
		var cardBody []core.Node
		if a.account != nil {
			var meta []core.Node
			meta = append(meta, core.Text{TestID: "account-name", Content: a.account.Name, MaxLines: 1,
				Style: core.Style{FontSize: phoneFontSong, FontWeight: core.FontWeightSemibold, Color: p.text}})
			meta = append(meta, core.Dynamic(func(*core.Scope) core.Node {
				a.homeRev.Get()
				sub := a.sourceName()
				if a.home != nil && a.home.Subtitle != "" {
					sub = a.home.Subtitle
				}
				return core.Text{Content: sub, MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, Color: p.muted}}
			}))
			cardBody = append(cardBody, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
				a.accountAvatar(p, a.account, 42),
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 4}, Children: meta},
			}})
			var actions []core.Node
			if a.account.Page != "" {
				actions = append(actions, base.Button{TestID: "phone-account-my-page", Label: i18n.T("My Page"),
					OnPress:  func(core.PressEvent) { closeAction(func() { a.openMyPage(src, a.account) })() },
					Style:    core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinHeight: core.Pt(44), Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6, Padding: core.Symmetric(6, 12), CornerRadius: 12, Background: p.accentSoft, Active: &core.Style{Opacity: core.Alpha(0.75)}},
					Children: []core.Node{icon(lucideUser, 15, p.accent), core.Text{Content: i18n.T("My Page"), MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, FontWeight: core.FontWeightMedium, Color: p.accent}}}})
			}
			if a.can("signOut") {
				actions = append(actions, base.Button{TestID: "phone-account-signout", Label: i18n.T("Sign Out"),
					OnPress:  func(core.PressEvent) { closeAction(func() { a.signOutSource(src) })() },
					Style:    core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinHeight: core.Pt(44), Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6, Padding: core.Symmetric(6, 12), CornerRadius: 12, Background: p.hover, Active: &core.Style{Background: p.press}},
					Children: []core.Node{icon(lucide.LogOut(), 15, p.muted), core.Text{Content: i18n.T("Sign Out"), MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, FontWeight: core.FontWeightMedium, Color: p.muted}}}})
			}
			if len(actions) > 0 {
				cardBody = append(cardBody, core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: actions})
			}
		} else if a.can("signIn") {
			cardBody = append(cardBody, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pt(40), Height: core.Pt(40), FlexShrink: core.NoShrink, CornerRadius: 20, Background: p.accentSoft, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{icon(lucideUser, 19, p.accent)}},
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 3}, Children: []core.Node{
					core.Text{Content: a.sourceName(), MaxLines: 1, Style: core.Style{FontSize: phoneFontSong, FontWeight: core.FontWeightSemibold, Color: p.text}},
					core.Text{Content: i18n.Tf("Sign in to %s", a.sourceName()), MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, Color: p.muted}},
				}},
				base.Button{TestID: "phone-account-signin", Label: i18n.T("Sign In"),
					OnPress:  func(core.PressEvent) { closeAction(func() { a.signInSource(src) })() },
					Style:    core.Style{MinHeight: core.Pt(44), Padding: core.Symmetric(8, 14), CornerRadius: 12, Background: p.accent, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Active: &core.Style{Opacity: core.Alpha(0.8)}},
					Children: []core.Node{text(i18n.T("Sign In"), phoneFontCaption, core.FontWeightMedium, p.onAccent)}},
			}})
		}
		if len(cardBody) > 0 {
			rows = append(rows, core.View{TestID: "phone-source-account-card", Style: core.Style{
				Direction: core.Column, Gap: 10, Padding: core.All(12), Margin: core.Edges{Bottom: 14},
				CornerRadius: 16, Background: cardBg, BorderWidth: 0.75, BorderColor: cardBorder,
			}, Children: cardBody})
		}
	}
	rows = append(rows, text(i18n.T("Music Sources"), phoneFontTitle, core.FontWeightSemibold, p.text), core.View{Style: core.Style{Height: core.Pt(10)}})
	add := func(id, name, sub string, svg *core.SVG) {
		selected := a.source().Info().ID == id
		bg := core.Color(0)
		borderWidth := core.Points(0)
		borderColor := core.Color(0)
		if selected {
			bg = p.accentSoft
			if bg == 0 {
				bg = p.accent.Faded(.07)
			}
			borderWidth = 0.75
			borderColor = p.accent.Faded(.22)
		}
		var mark core.Node = core.View{Style: core.Style{Width: core.Pt(20), Height: core.Pt(20)}}
		if selected {
			mark = icon(lucideCheck, 20, p.accent)
		}
		var symbol core.Node = icon(svg, 21, p.muted)
		if id != "local" {
			initial := []rune(name)
			if len(initial) > 0 {
				symbol = text(string(initial[0]), 18, core.FontWeightSemibold, p.accent)
			}
		}
		rows = append(rows, base.Button{TestID: "source-" + id, Label: name, Selected: func() bool { return selected }, OnPress: func(core.PressEvent) { a.phoneSheet.Set(""); a.switchSource(id) }, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, MinHeight: core.Pt(68), Padding: core.All(10), CornerRadius: 14, Background: bg, BorderWidth: borderWidth, BorderColor: borderColor, Margin: core.Edges{Bottom: 6}, Active: &core.Style{Background: p.hover}}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(40), Height: core.Pt(40), FlexShrink: core.NoShrink, CornerRadius: 12, Background: p.sidebar, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{symbol}},
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 5}, Children: []core.Node{core.Text{Content: name, MaxLines: 1, Style: core.Style{FontSize: phoneFontSong, FontWeight: core.FontWeightMedium, Color: p.text}}, core.Text{Content: sub, MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, Color: p.muted}}}}, mark,
		}})
	}
	add("local", i18n.T("Local Files"), i18n.Songs(a.local.TrackCount()), lucideFolder)
	a.sources.RLock()
	var sources []music.Source
	for id, src := range a.sources.items {
		if id != "local" && a.pluginEnabled(id) {
			sources = append(sources, src)
		}
	}
	a.sources.RUnlock()
	sort.Slice(sources, func(i, j int) bool { return sources[i].Info().Name < sources[j].Info().Name })
	for _, src := range sources {
		sub := i18n.T("Online music")
		if state := a.accountState(src); state.account != nil {
			sub = state.account.Name
		}
		add(src.Info().ID, src.Info().Name, sub, lucideNote)
	}
	if a.route.GetUntracked().page == pageLibrary {
		if a.source() == a.local {
			for _, item := range []struct {
				id, title string
				icon      *core.SVG
			}{
				{"songs", "Songs", lucideNote},
				{"albums", "Albums", lucideDisc},
				{"artists", "Artists", lucideUser},
			} {
				rows = append(rows, a.phoneSheetAction(p, "phone-"+item.id, i18n.T(item.title), item.icon, func() {
					a.phoneSheet.Set("")
					a.open(route{page: pageBrowse, id: item.id})
				}))
			}
		} else {
			for _, item := range []struct {
				id, name, title string
				icon            *core.SVG
				page            pageKind
			}{
				{"phone-saved-albums", "savedAlbums", "Saved Albums", lucideDisc, pageSavedAlbums},
				{"phone-saved-shows", "shows", "Podcasts", lucideMic, pageShows},
			} {
				if !a.can(item.name) {
					continue
				}
				rows = append(rows, a.phoneSheetAction(p, item.id, a.builtinTitle(item.name, item.title), item.icon, func() {
					a.phoneSheet.Set("")
					a.open(route{page: item.page})
				}))
			}
		}
	}
	rows = append(rows, a.phoneSheetAction(p, "source-manage", i18n.T("Manage music sources"), lucideSettings, func() { a.phoneSheet.Set(""); a.settingsPage = "plugins"; a.openSettings() }))
	return core.Scroll{Style: core.Style{MaxHeight: core.Pt(a.cx.Env().Window().Height * .68)}, Children: rows}
}

func sourceNavIcon(name string, page pageKind) *core.SVG {
	switch name {
	case "calendar":
		return lucide.CalendarDays()
	case "chart":
		return lucide.ChartNoAxesCombined()
	case "home":
		return lucideHome
	case "album":
		return lucideDisc
	case "artist":
		return lucideUser
	case "playlist":
		return lucideList
	case "heart":
		return lucideHeart
	case "search":
		return lucideSearch
	case "star":
		return lucide.Star()
	case "radio":
		return lucide.Radio()
	case "podcast":
		return lucide.Rss()
	}
	switch page {
	case pageHome:
		return lucideHome
	case pageLiked:
		return lucideHeart
	case pagePlaylists, pagePlaylist:
		return lucideList
	case pageSavedAlbums:
		return lucideDisc
	case pageShows, pageShow:
		return lucide.Rss()
	case pageStations:
		return lucide.Radio()
	}
	return lucideNote
}
