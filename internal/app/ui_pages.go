package app

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/HengWh/woodwind-music/internal/player"
)

const pagePad = 40

// page is the page shown, as the route says.
func (a *app) page(cx *core.Scope, p palette) core.Node {
	r := a.route.Get()
	switch r.page {
	case pageStored:
		return a.storedPage(cx, p)
	case pageRecent:
		return a.recentPage(cx, p)
	case pageHome:
		return a.homeView(p)
	case pageStations:
		return a.stationsPage(cx, p, r)
	case pageShows, pageShow, pageComments, pageSavedAlbums:
		return a.extraPage(cx, p, r)
	case pageLibrary:
		return a.phoneLibrary(cx, p)
	case pageLiked:
		return a.likedPage(cx, p)
	case pagePlaylists:
		return a.playlistsPage(cx, p)
	case pagePlaylist:
		return a.playlistPage(cx, p, r.id)
	case pageAlbum:
		return a.albumPage(cx, p, r.id)
	case pageArtist:
		return a.artistPage(cx, p, r.id)
	case pageBrowse:
		return a.browsePage(cx, p, r.id)
	case pageSearch:
		return a.searchPage(cx, p, r)
	case pageSection:
		return a.sectionPage(cx, p, r)
	}
	return a.emptyNote(p, i18n.T("Nothing here"), "")
}

// pageScroll is a page that scrolls, its content padded from the window's
// edges.
func (a *app) pageScroll(p palette, children ...core.Node) core.Node {
	if a.phoneLayout(a.cx) {
		key := phoneScrollKey(a.route.GetUntracked())
		return core.Scroll{TestID: "phone-page-scroll", ContentOffset: core.Point{Y: a.scroll[key]},
			OnScroll:            func(e core.ScrollEvent) { a.scroll[key] = e.Offset.Y },
			OnScrollEnd:         func(e core.ScrollEvent) { a.scroll[key] = e.Offset.Y },
			ScrollEventThrottle: 64 * time.Millisecond,
			Behavior:            core.ScrollBehavior{KeyboardDismissMode: core.KeyboardDismissOnDrag},
			Style:               core.Style{FlexGrow: 1, MinHeight: core.Pt(0)}, Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Column, Padding: core.Edges{Top: 8, Left: 16, Right: 16, Bottom: 24}}, Children: children},
			}}
	}
	return core.Scroll{Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Column, Padding: core.Edges{Top: 12, Right: pagePad - 8, Bottom: 48, Left: pagePad - 8}},
			Children: children},
	}}
}

func (a *app) songPageScroll(p palette, children ...core.Node) core.Node {
	return withSongIndex(p, a.pageScroll(p, children...).(core.Scroll))
}

// titleBlock is the greeting or page heading.
func (a *app) titleBlock(p palette, title, sub string) core.Node {
	var children []core.Node
	if sub != "" {
		subStyle := core.Style{FontSize: 12, FontWeight: core.FontWeightSemibold, LetterSpacing: 0.4, Color: p.muted}
		if p.textShadow != 0 {
			subStyle.TextShadowColor, subStyle.TextShadowRadius = p.textShadow, 6
		}
		children = append(children, core.Text{Content: sub, Style: subStyle})
	}
	titleStyle := core.Style{FontSize: a.headingSize(30, phoneFontDisplay), FontWeight: a.headingWeight(),
		LetterSpacing: a.headingSize(-0.6, 0), Color: p.text}
	if p.textShadow != 0 {
		titleStyle.TextShadowColor, titleStyle.TextShadowRadius = p.textShadow, 8
	}
	children = append(children, core.Text{Content: title, Style: titleStyle})
	padding := core.Points(12)
	if a.phoneLayout(a.cx) {
		padding = 0
	}
	return core.View{Style: core.Style{Padding: core.Symmetric(0, padding), Gap: 4, Margin: core.Edges{Bottom: 18}},
		Children: []core.Node{core.Group(children)}}
}

func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return i18n.T("Good night")
	case h < 12:
		return i18n.T("Good morning")
	case h < 18:
		return i18n.T("Good afternoon")
	default:
		return i18n.T("Good evening")
	}
}

func (a *app) homePage(cx *core.Scope, p palette) core.Node {
	type heading struct{ title, subtitle, description string }
	header := core.NewMemo(cx, func() heading {
		a.homeRev.Get()
		if !hasHome(a.home) {
			return heading{}
		}
		title, sub := greeting(a.localTime()), i18n.Today(a.localTime())
		if a.source() != a.local {
			title, sub = a.home.Title, a.home.Subtitle
			if title == "" {
				title = a.sourceName()
			}
		}
		return heading{title, sub, a.home.Description}
	})
	scroller := a.pageScroll(p,
		core.Dynamic(func(*core.Scope) core.Node {
			h := header.Get()
			body := core.Group{a.titleBlock(p, h.title, h.subtitle)}
			if h.description != "" {
				body = append(body, text(h.description, 14, core.FontWeightNormal, p.muted))
			}
			return body
		}),
		a.homeRows(false, func(_ *core.Scope, r homeSectionRow) core.Node {
			return core.Group(a.browseSection(p, r.section, "", r.index, r.first))
		}),
	).(core.Scroll)
	key := "desktop:" + phoneScrollKey(a.route.GetUntracked())
	scroller.TestID = "desktop-home-scroll"
	scroller.ContentOffset = core.Point{Y: a.scroll[key]}
	scroller.OnScroll = func(e core.ScrollEvent) { a.scroll[key] = e.Offset.Y }
	scroller.OnScrollEnd = scroller.OnScroll
	scroller.ScrollEventThrottle = 64 * time.Millisecond
	return scroller
}

// emptyHome invites the listener to add a folder.
func (a *app) emptyHome(p palette) core.Node {
	if a.source() != a.local {
		return a.sourceEmpty(p)
	}
	title, sub := i18n.T("Add a music folder"), i18n.T("Choose where your music lives, and it will all be here: MP3, FLAC, Ogg, WAV and M4A files, with their tags, covers and lyrics.")
	if a.local != nil && len(a.local.Folders()) > 0 {
		title, sub = i18n.T("No music found"), i18n.T("There are no music files in the folders you chose. Try another.")
	}
	if a.local != nil && a.local.Scanning() {
		title, sub = i18n.T("Looking for music…"), i18n.T("Songs will show here as they're found.")
	}
	return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.All(a.headingSize(40, 24)), Gap: 10},
		Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(72), Height: core.Pt(72), CornerRadius: 20, Background: p.sidebar,
				Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Margin: core.Edges{Bottom: 8}},
				Children: []core.Node{icon(lucideFolder, 32, p.muted)}},
			text(title, a.headingSize(22, 18), a.headingWeight(), p.text),
			core.Text{Content: sub, Style: core.Style{MaxWidth: core.Pt(420), FontSize: 13.5, Color: p.muted, TextAlign: core.TextAlignCenter}},
			a.pillButton(p, lucideFolder, i18n.T("Add Folder…"), p.accent, p.onAccent, a.pickFolders),
		}}
}

// sectionOf finds the section a section page shows.
func (a *app) sectionOf(r route) *music.Section {
	var page *music.Browse
	if r.id == "" {
		page = a.home
	} else if d := a.browses[r.id]; d != nil {
		page = d.browse
	}
	at, err := strconv.Atoi(r.query)
	if page == nil || err != nil || at < 0 || at >= len(page.Sections) {
		return nil
	}
	return &page.Sections[at]
}

// sectionPage lists all the songs of a feature card, headed as the card is:
// the day over the first cover's colors, and its date over the title.
func (a *app) sectionPage(cx *core.Scope, p palette, r route) core.Node {
	sec := a.sectionOf(r)
	if sec == nil {
		return a.emptyNote(p, i18n.T("This page is gone"), "")
	}
	tracks := sec.Tracks
	compact := sec.MorePage == "daily" || r.id == "daily" || r.id == "discover"
	options := songListOptions{covers: true, album: !a.phoneLayout(cx), compact: compact}
	visible := a.visibleSongTracks(tracks, options)
	title := sec.PageTitle
	if title == "" {
		title = sec.Title
	}
	if a.phoneLayout(cx) {
		var pic core.Node = a.cover(p, "", a.headingSize(212, 112), 14)
		if len(tracks) > 0 {
			pic = a.cover(p, tracks[0].Album.ImageURL, a.headingSize(212, 112), 14)
		}
		return a.songPageScroll(p, a.hero(p, pic, i18n.T("Songs"), title, i18n.Songs(len(tracks)), visible), a.trackList(p, tracks, options))
	}
	now := a.localTime()
	about := i18n.Songs(len(tracks))
	if sec.Subtitle != "" {
		about += " · " + sec.Subtitle
	}
	header := core.View{Style: core.Style{Direction: core.Row, Gap: 28, AlignItems: core.AlignEnd, Padding: core.Edges{Bottom: 26}},
		Children: []core.Node{
			a.dayCover(p, tracks, now),
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 8}, Children: []core.Node{
				core.Text{Content: i18n.Today(now), MaxLines: 1, Style: core.Style{FontSize: 12, FontWeight: core.FontWeightSemibold,
					LetterSpacing: 0.3, Color: p.muted}},
				core.Text{Content: title, MaxLines: 2, Style: core.Style{FontSize: 30, FontWeight: core.FontWeight(800),
					LetterSpacing: -0.6, LineHeightMultiple: 1.2, Color: p.text}},
				core.Text{Content: about, MaxLines: 2, Style: core.Style{FontSize: 13, Color: p.muted}},
				core.View{Style: core.Style{Direction: core.Row, Gap: 10, Margin: core.Edges{Top: 8}}, Children: []core.Node{
					a.playButtons(p, visible)}},
			}},
		}}
	return a.songPageScroll(p, header, a.trackList(p, tracks, options))
}

// browseSection is one heading of a source's page, and what it lists.
func (a *app) browseSection(p palette, sec music.Section, pageID string, index int, first bool) []core.Node {
	if a.phoneLayout(a.cx) {
		return a.phoneBrowseSection(p, sec, pageID, index)
	}
	var out []core.Node
	// The songs of a source's Home lead it with a card of their own.
	feature := pageID == "" && first && len(sec.Tracks) > 0
	if feature {
		below := core.Points(0)
		if len(sec.Albums)+len(sec.Artists)+len(sec.Playlists)+len(sec.Links) > 0 {
			below = cardRowGap
		}
		out = append(out, core.View{Style: core.Style{Padding: core.Edges{Right: 12, Bottom: below, Left: 12}},
			Children: []core.Node{a.featureCard(p, sec, pageID, index, a.localTime())}})
	} else if sec.Title != "" || sec.MorePage != "" {
		heading := a.sectionHeaderAt(p, sec.Title, sec.MorePage, first)
		if pageID == "" && sec.MorePage == "recent" {
			heading = a.sectionHeaderAction(p, sec.Title, first, a.openRecent)
		}
		out = append(out, core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{heading}})
	}
	if len(sec.Tracks) > 0 && !feature {
		out = append(out, a.trackList(p, sec.Tracks, songListOptions{covers: true, compact: songBrowsePreview(pageID), section: index + 1}))
	}
	if len(sec.Albums) > 0 {
		out = append(out, a.cardGrid(p, len(sec.Albums), func(i int) core.Node { return a.albumCard(p, sec.Albums[i]) }))
	}
	if len(sec.Artists) > 0 {
		out = append(out, a.cardGrid(p, len(sec.Artists), func(i int) core.Node { return a.artistCard(p, sec.Artists[i]) }))
	}
	if len(sec.Playlists) > 0 {
		out = append(out, a.cardGrid(p, len(sec.Playlists), func(i int) core.Node { return a.playlistCard(p, sec.Playlists[i]) }))
	}
	if len(sec.Shows) > 0 {
		out = append(out, a.cardGrid(p, len(sec.Shows), func(i int) core.Node { return a.showCard(p, sec.Shows[i]) }))
	}
	if len(sec.Stations) > 0 {
		out = append(out, a.cardGrid(p, len(sec.Stations), func(i int) core.Node { return a.stationCard(p, sec.Stations[i]) }))
	}
	if len(sec.Links) > 0 {
		if allLinksCoverless(sec.Links) {
			out = append(out, a.desktopCompactLinkGrid(p, sec.Links))
		} else {
			out = append(out, a.cardGrid(p, len(sec.Links), func(i int) core.Node {
				l := sec.Links[i]
				return a.linkCard(p, l)
			}))
		}
	}
	if len(sec.Tracks)+len(sec.Albums)+len(sec.Artists)+len(sec.Playlists)+len(sec.Shows)+len(sec.Stations)+len(sec.Links) == 0 && sec.Empty != "" {
		out = append(out, core.View{Style: core.Style{Padding: core.Edges{Top: 4, Right: 12, Bottom: 8, Left: 12}},
			Children: []core.Node{text(sec.Empty, 13.5, core.FontWeightNormal, p.muted)}})
	}
	if p.hasBackdrop() && len(out) > 0 {
		// Keep the featured hero card outside the glass tray, while wrapping
		// album grids and track lists in an airy translucent crystal tray so
		// covers and typography remain razor-sharp over full-screen artwork.
		start := 0
		if feature {
			start = 1
		}
		if start < len(out) {
			children := append([]core.Node(nil), out[start:]...)
			tray := core.View{
				TestID: "theme-section-tray",
				Style: core.Style{
					Direction:       core.Column,
					Background:      p.trayBg,
					BorderWidth:     0.75,
					BorderColor:     p.trayBorder,
					CornerRadius:    16,
					Padding:         core.Edges{Top: 14, Right: 8, Bottom: 16, Left: 8},
					Margin:          core.Edges{Top: 4, Right: 12, Bottom: 14, Left: 12},
					BackdropFilters: p.frostFilters(15),
				},
				Children: children,
			}
			out = append(out[:start:start], tray)
		}
	}
	return out
}

// cardGrid lays n cards in as many columns as fit. The grid fills the page
// it is on, its tracks at least 156 points wide, so a narrower window wraps
// its cards instead of cutting them off.
func (a *app) cardGrid(p palette, n int, card func(i int) core.Node) core.Node {
	if a.phoneLayout(a.cx) {
		width := (a.cx.Env().Window().Width - 46) / 2
		return core.List{Count: func() int { return n }, Key: func(i int) any { return i }, Viewport: core.ListViewportParent, NumColumns: 2,
			EstimatedSize: width + 72, ColumnGap: 14, Gap: 24, Style: core.Style{Width: core.Pct(100), Margin: core.Edges{Top: 12}},
			Row: func(cx *core.Scope, row core.ListRow) core.Node {
				return core.Dynamic(func(*core.Scope) core.Node { return card(row.Index()) })
			}}
	}
	var cards []core.Node
	for i := 0; i < n; i++ {
		cards = append(cards, card(i))
	}
	return core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{
		core.View{Style: core.Style{Display: core.DisplayGrid, Width: core.Pct(100),
			GridTemplateColumns: "repeat(auto-fill, minmax(156px, 1fr))",
			Gap:                 20, RowGap: cardRowGap, Margin: core.Edges{Top: 12, Bottom: 0}}, Children: cards},
	}}
}

// cardRowGap is the room under a row of cards.
const cardRowGap = 28

// coverArt fills a card's square with a cover, or the icon of what it shows
// when it has none.
func (a *app) coverArt(p palette, url string, radius core.Points, fallback *core.SVG) core.Node {
	if url == "" {
		return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Background: p.hover,
			CornerRadius: radius, Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			Children: []core.Node{icon(fallback, 40, p.faint)}}
	}
	return a.sourceImage(core.Image{Source: imageSource(url), ResizeMode: core.Cover, FadeDuration: coverFadeDuration(url),
		Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), CornerRadius: radius, Background: p.sidebar}})
}

// cardBox is a card's cover, lifting as the pointer comes onto its card.
func (a *app) cardBox(p palette, radius core.Points, art core.Node) core.View {
	return core.View{Style: core.Style{Width: core.Pct(100), AspectRatio: 1, CornerRadius: radius,
		Shadows: []core.BoxShadow{{Offset: core.Point{Y: 2}, Blur: 8, Spread: -2, Color: p.cardShade}},
		Transition: core.Transition{Duration: 180 * time.Millisecond, Easing: core.EaseOut,
			Properties: core.TransitionTransform | core.TransitionShadow},
		GroupStyle: &core.GroupStyle{Name: "card", Hover: &core.Style{Transform: core.Transform{TranslateY: -3},
			Shadows: []core.BoxShadow{{Offset: core.Point{Y: 12}, Blur: 28, Spread: -6, Color: p.cardShade}}}}},
		Children: []core.Node{art}}
}

// cardButton is a card as one button, hovering as one.
func cardButton(name string, style core.Style, onPress func(), children ...core.Node) core.Node {
	return base.Button{Label: name, OnPress: func(core.PressEvent) { onPress() }, Style: style, Children: children}
}

// cardFrame is a cover over a name and a line under it, lifting as the pointer
// comes onto it: the shape of an album's, an artist's and a playlist's card.
func (a *app) cardFrame(p palette, name, sub string, radius core.Points, art core.Node, onPress func()) core.Node {
	var children []core.Node
	children = append(children, a.cardBox(p, radius, art))
	children = append(children, core.Text{Content: name, MaxLines: 2, Style: core.Style{FontSize: 13,
		FontWeight: core.FontWeightMedium, LineHeightMultiple: 1.35, Color: p.text}})
	if sub != "" {
		children = append(children, core.Text{Content: sub, MaxLines: 1, Style: core.Style{FontSize: 12, Color: p.muted,
			Margin: core.Edges{Top: -6}}})
	}
	return cardButton(name, core.Style{Direction: core.Column, Gap: 10, AlignItems: core.AlignStretch, Group: "card"},
		onPress, children...)
}

// albumCard is an album's cover over its name and the year it came out.
func (a *app) albumCard(p palette, al music.Album) core.Node {
	var meta []string
	if by := artistsOf(al.Artists); by != "" && a.route.Get().page != pageArtist {
		meta = append(meta, by)
	}
	if len(al.Released) >= 4 {
		meta = append(meta, al.Released[:4])
	}
	id := al.ID
	return a.cardFrame(p, al.Name, strings.Join(meta, " · "), 10, a.coverArt(p, al.ImageURL, 10, lucideNote),
		func() { a.open(route{page: pageAlbum, id: id}) })
}

// artistAvatarSize is how wide an artist's round picture is on their card,
// keeping the cards around it apart whatever the window's width.
const artistAvatarSize = 128

// artistCard is an artist's picture, round, over their name, centered under
// it.
func (a *app) artistCard(p palette, ar music.Artist) core.Node {
	id := ar.ID
	box := a.cardBox(p, 999, a.coverArt(p, ar.ImageURL, 999, lucideUser))
	box.Style.MaxWidth = core.Pt(artistAvatarSize)
	return cardButton(ar.Name,
		core.Style{Direction: core.Column, Gap: 10, AlignItems: core.AlignCenter, Group: "card"},
		func() { a.open(route{page: pageArtist, id: id}) },
		box,
		core.Text{Content: ar.Name, MaxLines: 1, Style: core.Style{Width: core.Pct(100), TextAlign: core.TextAlignCenter,
			FontSize: 13, FontWeight: core.FontWeightMedium, LineHeightMultiple: 1.35, Color: p.text}})
}

// playlistCard is a playlist's cover over its name and how many songs it has,
// with a button that plays it on the cover under the pointer.
func (a *app) playlistCard(p palette, pl music.Playlist) core.Node {
	id := pl.ID
	if a.phoneLayout(a.cx) {
		return a.cardFrame(p, pl.Name, playlistLine(pl), 12, a.coverArt(p, pl.ImageURL, 12, lucideList), func() { a.open(route{page: pagePlaylist, id: id}) })
	}
	art := core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}, Children: []core.Node{
		a.coverArt(p, a.playlistCoverURL(pl), 10, lucideNote),
		a.coverPlayButton(p, func() { a.playPlaylist(id) }),
	}}
	card := a.cardFrame(p, pl.Name, playlistLine(pl), 10, art, func() { a.open(route{page: pagePlaylist, id: id}) })
	return card
}

// linkCard is a page's card, as a section of a source's page links it.
func (a *app) linkCard(p palette, l music.Link) core.Node {
	var art core.Node
	if strings.TrimSpace(l.ImageURL) != "" {
		art = a.coverArt(p, l.ImageURL, 10, homeLinkIcon(l))
	} else {
		endColor := p.accentEnd
		if endColor == 0 {
			endColor = blend(p.accent, core.RGB(0x5b3fa8), 0.42)
		}
		art = core.View{
			Style: core.Style{
				Width:          core.Pct(100),
				Height:         core.Pct(100),
				CornerRadius:   10,
				Background:     p.accentSoft,
				Gradients:      []core.Gradient{core.LinearGradient(135, p.accent.Faded(0.18), endColor.Faded(0.08))},
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
			},
			Children: []core.Node{icon(homeLinkIcon(l), 36, p.accent)},
		}
	}
	return a.cardFrame(p, l.Title, l.Subtitle, 10, art,
		func() { a.open(route{page: pageBrowse, id: l.Page}) })
}

func (a *app) desktopCompactLinkGrid(p palette, links []music.Link) core.Node {
	endColor := p.accentEnd
	if endColor == 0 {
		endColor = blend(p.accent, core.RGB(0x5b3fa8), 0.42)
	}
	bg := p.sidebar
	if p.surface != 0 && !p.hasBackdrop() {
		bg = p.surface
	}
	if p.hasBackdrop() {
		bg = p.trayBg
	}
	border := p.hairline
	if p.hasBackdrop() && p.trayBorder != 0 {
		border = p.trayBorder
	}
	var cards []core.Node
	for _, item := range links {
		l := item
		labels := []core.Node{
			core.Text{Content: l.Title, MaxLines: 1, Style: core.Style{FontSize: 13.5, FontWeight: core.FontWeightMedium, Color: p.text}},
		}
		if strings.TrimSpace(l.Subtitle) != "" {
			labels = append(labels, core.Text{Content: l.Subtitle, MaxLines: 1, Style: core.Style{FontSize: 12, Color: p.muted}})
		}
		cards = append(cards, base.Button{
			TestID:  "desktop-link-" + l.Page,
			Label:   l.Title,
			OnPress: func(core.PressEvent) { a.open(route{page: pageBrowse, id: l.Page}) },
			Style: core.Style{
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          12,
				MinHeight:    core.Pt(62),
				Padding:      core.Symmetric(10, 14),
				CornerRadius: 12,
				Background:   bg,
				BorderWidth:  0.75,
				BorderColor:  border,
				Hover:        &core.Style{Background: p.hover},
				Active:       &core.Style{Opacity: core.Alpha(0.84)},
			},
			Children: []core.Node{
				core.View{
					Style: core.Style{
						Width:          core.Pt(38),
						Height:         core.Pt(38),
						FlexShrink:     core.NoShrink,
						CornerRadius:   10,
						Background:     p.accentSoft,
						Gradients:      []core.Gradient{core.LinearGradient(135, p.accent.Faded(0.18), endColor.Faded(0.08))},
						AlignItems:     core.AlignCenter,
						JustifyContent: core.JustifyCenter,
					},
					Children: []core.Node{icon(homeLinkIcon(l), 18, p.accent)},
				},
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: labels},
				icon(lucideChevronRight, 16, p.faint),
			},
		})
	}
	return core.View{
		TestID: "desktop-compact-links",
		Style:  core.Style{Padding: core.Symmetric(0, 12)},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Display:             core.DisplayGrid,
					Width:               core.Pct(100),
					GridTemplateColumns: "repeat(auto-fill, minmax(210px, 1fr))",
					Gap:                 12,
					Margin:              core.Edges{Top: 12, Bottom: 8},
				},
				Children: cards,
			},
		},
	}
}

// playlistLine is what a playlist's card says under its name: how many songs
// it has and who made it.
func playlistLine(pl music.Playlist) string {
	var meta []string
	if pl.TrackCount > 0 {
		meta = append(meta, i18n.Songs(pl.TrackCount))
	}
	if pl.Owner != "" {
		meta = append(meta, pl.Owner)
	}
	return strings.Join(meta, " · ")
}

// coverPlayButton plays a playlist from its card, without opening it. It shows
// as the pointer comes onto the card.
func (a *app) coverPlayButton(p palette, play func()) core.Node {
	white := core.RGB(0xffffff)
	return core.View{Style: core.Style{Position: core.Absolute, Bottom: core.Pt(10), Right: core.Pt(10),
		Opacity: core.Alpha(0), Transform: core.Transform{Scale: 0.8, TranslateY: 6},
		Transition: core.Transition{Duration: 180 * time.Millisecond, Easing: core.EaseOut,
			Properties: core.TransitionTransform | core.TransitionOpacity},
		GroupStyle: &core.GroupStyle{Name: "card", Hover: &core.Style{Opacity: core.Alpha(1),
			Transform: core.Transform{Scale: 1}}}},
		Children: []core.Node{base.Button{Label: i18n.T("Play"), OnPress: func(core.PressEvent) { play() },
			Style: core.Style{Width: core.Pt(38), Height: core.Pt(38), Direction: core.Row, AlignItems: core.AlignCenter,
				JustifyContent: core.JustifyCenter, CornerRadius: 999, Background: p.accent,
				ShadowColor: core.RGBA(0x000000, 0.3), ShadowRadius: 12, ShadowOffset: core.Point{Y: 4},
				Hover: &core.Style{Background: blend(p.accent, white, 0.15)}},
			Children: []core.Node{icon(lucidePlay, 15, white)}}}}
}

// coverRound is an artist's picture, or a placeholder of the same size.
func (a *app) coverRound(p palette, url string, size core.Points) core.Node {
	if url == "" {
		return core.View{Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: size / 2, Background: p.sidebar,
			Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{icon(lucideUser, size*0.34, p.faint)}}
	}
	return a.sourceImage(core.Image{Source: imageSource(url), ResizeMode: core.Cover, FadeDuration: coverFadeDuration(url),
		Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: size / 2, Background: p.sidebar}})
}

// playPlaylist loads a playlist, if it isn't loaded, and plays it.
func (a *app) playPlaylist(id string) {
	if d := a.playlists[id]; d != nil && d.playlist != nil {
		a.playTracks(d.playlist.Tracks, firstPlayable(d.playlist.Tracks))
		return
	}
	src := a.source()
	go func() {
		pl, err := src.Playlist(id)
		a.post(func() {
			if err != nil {
				a.say(err.Error())
				return
			}
			if a.source() != src {
				return
			}
			d := a.playlists[id]
			if d == nil {
				d = &playlistData{}
				a.playlists[id] = d
			}
			d.playlist = pl
			a.bump()
			a.playTracks(pl.Tracks, firstPlayable(pl.Tracks))
		})
	}()
}

// artistsOf names a list of artists.
func artistsOf(list []music.Artist) string {
	names := make([]string, len(list))
	for i, ar := range list {
		names[i] = ar.Name
	}
	return strings.Join(names, ", ")
}

// Build the menu in its popup scope so library changes leave the song row mounted.
func (a *app) liveTrackMenu(tr music.Track, playlist string, index int) []core.Node {
	return []core.Node{core.Dynamic(func(*core.Scope) core.Node {
		a.rev.Get()
		a.diskRev.Get()
		return core.Group(a.trackMenu(tr, playlist, index))
	})}
}

// trackMenu is what a track's menu offers.
func (a *app) trackMenu(tr music.Track, playlist string, index int) []core.Node {
	items := a.storedMenu(tr)
	if !tr.Unavailable {
		items = append(items, ui.MenuItem{Text: i18n.T("Play Next"), Icon: lucide.ListStart, OnSelect: func() { a.playNextTrack(tr) }})
	}
	src := a.sourceByID(tr.Source)
	if tr.Source == "" {
		src = a.source()
	}
	if src == nil {
		items = append(items, ui.MenuItem{Text: i18n.T("Play"), OnSelect: func() { a.playTracks([]music.Track{tr}, 0) }},
			ui.MenuItem{Text: i18n.T("Copy Title"), OnSelect: func() { a.cx.SetClipboard(tr.Name) }})
		return append(items, a.playlistTrackMenu(tr, playlist, index)...)
	}
	if src.Can("comments") {
		items = append(items, ui.MenuItem{Text: i18n.T("Comments"), OnSelect: func() { a.openTrackPage(tr, pageComments, tr.ID) }})
	}
	name, names := tr.Name, tr.ArtistNames()
	items = append(items, ui.MenuItem{Text: i18n.T("Copy Title"), Icon: lucide.Copy, OnSelect: func() {
		a.cx.SetClipboard(name)
	}})
	if names != "" {
		items = append(items, ui.MenuItem{Text: i18n.T("Copy Title and Artists"), Icon: lucide.Copy, OnSelect: func() {
			a.cx.SetClipboard(name + " - " + names)
		}})
	}
	if tr.URL != "" {
		url := tr.URL
		items = append(items, ui.MenuItem{Text: i18n.T("Copy Link"), Icon: lucide.Link2, OnSelect: func() { a.cx.SetClipboard(url) }})
	}
	items = append(items, ui.MenuSeparator{}, ui.MenuItem{Text: i18n.T("Play"), Icon: lucide.Play, OnSelect: func() { a.playTracks([]music.Track{tr}, 0) }})
	if src == a.source() && src.Can("addToPlaylist") && len(a.mine) > 0 {
		var adds []core.Node
		for _, pl := range a.mine {
			id := pl.ID
			adds = append(adds, ui.MenuItem{Text: pl.Name, Icon: lucide.ListPlus, OnSelect: func() {
				a.addToPlaylist(id, []string{tr.ID})
			}})
		}
		items = append(items, ui.Submenu{Text: i18n.T("Add to Playlist"), Icon: lucide.ListPlus,
			Children: adds})
	}
	if src == a.source() && src.Can("createPlaylist") {
		items = append(items, ui.MenuItem{Text: i18n.T("New Playlist…"), Icon: lucide.Plus, OnSelect: func() {
			a.playlistForTrack(tr)
		}})
	}
	liked := a.isTrackLiked(tr)
	label := i18n.T("Like")
	if liked {
		label = i18n.T("Unlike")
	}
	if src.Can("like") || src.Can("likeEpisode") {
		items = append(items, ui.MenuSeparator{}, ui.MenuItem{Text: label, Icon: lucide.Heart, OnSelect: func() { a.toggleTrackLike(tr) }})
	}
	if tr.Album.ID != "" {
		id, album := tr.Album.ID, tr.Album.Name
		items = append(items, ui.MenuItem{Text: i18n.Tf("Go to Album: %s", album), Icon: lucide.Disc3, OnSelect: func() { a.openTrackPage(tr, pageAlbum, id) }})
	}
	for _, ar := range tr.Artists {
		if ar.ID == "" {
			continue
		}
		id, artist := ar.ID, ar.Name
		items = append(items, ui.MenuItem{Text: i18n.Tf("Go to Artist: %s", artist), Icon: lucide.User, OnSelect: func() {
			a.openTrackPage(tr, pageArtist, id)
		}})
	}
	return append(items, a.playlistTrackMenu(tr, playlist, index)...)
}

func playlistEntryID(tr music.Track) string {
	if tr.PlaylistEntryID != "" {
		return tr.PlaylistEntryID
	}
	return tr.ID
}

func (a *app) playlistTrackMenu(tr music.Track, playlist string, index int) []core.Node {
	var items []core.Node
	if playlist != "" && a.canEditPlaylistTracks(playlist) {
		id, at := playlistEntryID(tr), index
		canMove := a.canMovePlaylistSongs(playlist)
		if at > 0 && canMove {
			items = append(items, ui.MenuItem{Text: i18n.T("Move Up"), Icon: lucide.ArrowUp, OnSelect: func() {
				a.movePlaylistTrack(playlist, at, at-1)
			}})
		}
		if d := a.playlists[playlist]; at >= 0 && canMove && d != nil && d.playlist != nil && at+1 < len(d.playlist.Tracks) {
			items = append(items, ui.MenuItem{Text: i18n.T("Move Down"), Icon: lucide.ArrowDown, OnSelect: func() {
				a.movePlaylistTrack(playlist, at, at+1)
			}})
		}
		if a.can("removeFromPlaylist") {
			items = append(items, ui.MenuSeparator{}, ui.MenuItem{Text: i18n.T("Remove from Playlist"), Icon: lucide.Trash, Variant: ui.MenuItemDanger,
				OnSelect: func() { a.removeFromPlaylist(playlist, []string{id}) }})
		}
	}
	return items
}

// phoneDetailIconButton renders a compact, unemphasized secondary icon action
// beside the primary Play button in mobile detail headers.
func (a *app) phoneDetailIconButton(p palette, id, label string, svg *core.SVG, color core.Color, disabled func() bool, onPress func()) core.Node {
	return base.Button{
		TestID:   id,
		Label:    label,
		Disabled: disabled,
		OnPress: func(core.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Style: core.Style{
			Width:          core.Pt(38),
			Height:         core.Pt(38),
			FlexShrink:     core.NoShrink,
			CornerRadius:   19,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Active:         &core.Style{Background: p.hover},
		},
		Children: []core.Node{icon(svg, 18, color)},
	}
}

// playButtons are the Play and Shuffle buttons of a page.
func (a *app) playButtons(p palette, tracks func() []music.Track) core.Node {
	play := func() {
		if songs := tracks(); len(songs) > 0 {
			if a.pl.Shuffle() {
				a.setPlaybackMode(player.ModeListLoop)
			}
			a.playTracks(songs, firstPlayable(songs))
		}
	}
	shuffle := func() {
		if songs := tracks(); len(songs) > 0 {
			a.pl.PlayShuffled(songs)
			a.heartbeat()
		}
	}
	if a.phoneLayout(a.cx) {
		return core.View{TestID: "phone-play-actions", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
			base.Button{TestID: "phone-action-play", Label: i18n.T("Play"), Disabled: func() bool { return len(tracks()) == 0 }, OnPress: func(core.PressEvent) { play() }, Style: core.Style{FlexGrow: 1, Height: core.Pt(38), Padding: core.Symmetric(0, 18), Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6, CornerRadius: 19, Background: p.accent, Active: &core.Style{Opacity: core.Alpha(.8)}}, Children: []core.Node{icon(lucidePlay, 15, p.onAccent), text(i18n.T("Play"), 13, core.FontWeightSemibold, p.onAccent)}},
			a.phoneDetailIconButton(p, "phone-action-shuffle", i18n.T("Shuffle"), lucideShuffle, p.muted, func() bool { return len(tracks()) == 0 }, shuffle),
		}}
	}
	return core.View{Style: core.Style{Direction: core.Row, Gap: 10, Margin: core.Edges{Top: 10}}, Children: []core.Node{
		a.pillButton(p, lucidePlay, i18n.T("Play"), p.accent, p.onAccent, play),
		a.pillButton(p, lucideShuffle, i18n.T("Shuffle"), p.hover, p.text, shuffle),
	}}
}

// hero is a page's header: a large cover beside the title, what it is,
// and the buttons to play it.
func (a *app) hero(p palette, pic core.Node, kind, title, sub string, tracks func() []music.Track) core.Node {
	return a.heroNode(p, pic, kind, title, text(sub, 13, core.FontWeightNormal, p.muted), tracks)
}

// heroNode is hero with a line of the app's own under the title.
func (a *app) heroNode(p palette, pic core.Node, kind, title string, sub core.Node, tracks func() []music.Track) core.Node {
	if a.phoneLayout(a.cx) {
		return core.View{TestID: "phone-detail-header", Style: core.Style{Gap: 16, Margin: core.Edges{Top: 8, Bottom: 18}}, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16}, Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pt(112), Height: core.Pt(112), FlexShrink: core.NoShrink, CornerRadius: 14, Overflow: core.Hidden}, Children: []core.Node{pic}},
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 8}, Children: []core.Node{
					text(kind, 11, core.FontWeightMedium, p.muted), core.Text{Content: title, MaxLines: 3, Style: core.Style{FontSize: phoneFontTitle, FontWeight: core.FontWeightSemibold, LineHeightMultiple: 1.2, Color: p.text}}, sub,
				}},
			}}, core.Show{When: func() bool { return len(tracks()) > 0 }, Then: func(*core.Scope) core.Node { return a.playButtons(p, tracks) }},
		}}
	}

	return core.View{Style: core.Style{Direction: core.Row, Gap: 28, AlignItems: core.AlignEnd, Padding: core.Symmetric(0, 12),
		Margin: core.Edges{Bottom: 24}}, Children: []core.Node{
		core.View{Style: core.Style{Width: core.Pt(212), Height: core.Pt(212), CornerRadius: 14,
			ShadowColor: p.cardShade, ShadowRadius: 18, ShadowOffset: core.Point{Y: 8}}, Children: []core.Node{pic}},
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 8}, Children: []core.Node{
			text(kind, 12, core.FontWeightSemibold, p.accent),
			core.Text{Content: title, MaxLines: 2, Style: core.Style{FontSize: 30, FontWeight: core.FontWeightBold, LetterSpacing: -0.6, Color: p.text}},
			sub,
			core.Show{When: func() bool { return len(tracks()) > 0 }, Then: func(*core.Scope) core.Node { return a.playButtons(p, tracks) }},
		}},
	}}
}

func (a *app) likedCover(p palette, tracks []music.Track) core.Node {
	size := a.headingSize(212, 112)
	const radius = core.Points(14)
	if a.account != nil && a.account.ImageURL != "" {
		return core.View{TestID: "liked-cover", Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: radius, Overflow: core.Hidden},
			Children: []core.Node{a.cover(p, a.account.ImageURL, size, radius)}}
	}
	var covers []string
	seen := map[string]bool{}
	for _, tr := range tracks {
		u := tr.Album.ImageURL
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		covers = append(covers, u)
		if len(covers) == 4 {
			break
		}
	}
	if len(covers) == 4 {
		tile := size / 2
		row := func(urls []string) core.Node {
			return core.View{Style: core.Style{Direction: core.Row, Width: core.Pt(size), Height: core.Pt(tile)},
				Children: []core.Node{a.cover(p, urls[0], tile, 0), a.cover(p, urls[1], tile, 0)}}
		}
		return core.View{TestID: "liked-cover", Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: radius, Overflow: core.Hidden, Background: p.sidebar, Direction: core.Column},
			Children: []core.Node{row(covers[:2]), row(covers[2:])}}
	}
	if len(covers) > 0 {
		return core.View{TestID: "liked-cover", Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: radius, Overflow: core.Hidden},
			Children: []core.Node{a.cover(p, covers[0], size, radius)}}
	}
	return core.View{TestID: "liked-cover", Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: radius, Background: p.sidebar,
		BorderWidth: 0.5, BorderColor: p.hairline, Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		Children: []core.Node{icon(lucideNote, a.headingSize(56, 34), p.faint)}}
}

func (a *app) likedPage(cx *core.Scope, p palette) core.Node {
	title := a.builtinTitle("liked", "Liked Songs")
	tracks := a.liked
	pic := a.likedCover(p, tracks)
	if len(tracks) == 0 {
		return a.pageScroll(p,
			a.hero(p, pic, i18n.T("Playlist"), title, i18n.Songs(0), func() []music.Track { return nil }),
			core.View{Style: core.Style{Direction: core.Column, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(48, 0)}, Children: []core.Node{
				icon(lucideHeart, 32, p.faint),
				text(i18n.T("Songs you like will show here"), a.headingSize(20, 18), a.headingWeight(), p.text),
				text(i18n.T("Touch the heart of a song to keep it."), 13, core.FontWeightNormal, p.muted),
			}})
	}
	options := songListOptions{covers: true, newestFirst: a.source() == a.local || a.likedNewestFirst}
	if options.newestFirst || slices.ContainsFunc(tracks, func(track music.Track) bool { return track.AddedAt > 0 }) {
		options.defaultSort = songSortAdded
	}
	return a.songPageScroll(p,
		a.hero(p, pic, i18n.T("Playlist"), title, i18n.Songs(len(tracks)), a.visibleSongTracks(tracks, options)),
		a.trackList(p, tracks, options),
	)
}

func (a *app) playlistPage(cx *core.Scope, p palette, id string) core.Node {
	d := a.playlists[id]
	if d == nil || d.playlist == nil {
		if d != nil && d.err != "" {
			if a.phoneLayout(cx) {
				return a.pageScroll(p, a.phoneNotice(p, "phone-playlist-retry", i18n.T("Couldn't load this playlist"), d.err, func() { a.loadPlaylist(id, true); a.bump() }))
			}
			return a.emptyNote(p, i18n.T("Couldn't load this playlist"), d.err)
		}
		return a.loadingPage(p)
	}
	pl := d.playlist
	if len(pl.Tracks) == 0 {
		return a.playlistScroll(p, core.Group{
			a.playlistHero(p, pl, func() []music.Track { return nil }),
			a.emptyNote(p, i18n.T("This playlist is empty"), i18n.T("Add songs to it from their menus.")),
		})
	}
	options := a.playlistSongs(pl)
	return a.playlistScroll(p, core.Group{
		a.playlistHero(p, pl, a.visibleSongTracks(pl.Tracks, options)),
		a.trackList(p, pl.Tracks, options),
	})
}

func (a *app) albumPage(cx *core.Scope, p palette, id string) core.Node {
	d := a.albums[id]
	if d == nil || d.album == nil {
		if d != nil && d.err != "" {
			if a.phoneLayout(cx) {
				return a.pageScroll(p, a.phoneNotice(p, "phone-album-retry", i18n.T("Couldn't load this album"), d.err, func() { a.loadAlbum(id); a.bump() }))
			}
			return a.emptyNote(p, i18n.T("Couldn't load this album"), d.err)
		}
		return a.loadingPage(p)
	}
	al := &d.album.Album
	tracks := d.album.Tracks
	var spans []core.Span
	for i, ar := range al.Artists {
		if i > 0 {
			spans = append(spans, core.Span{Content: ", "})
		}
		span := core.Span{Content: ar.Name, Style: core.Style{Color: p.muted, Hover: &core.Style{Color: p.text}}}
		if ar.ID != "" {
			id := ar.ID
			span.OnPress = func(core.PressEvent) { a.open(route{page: pageArtist, id: id}) }
		}
		spans = append(spans, span)
	}
	var meta []string
	if al.Released != "" {
		meta = append(meta, al.Released)
	}
	meta = append(meta, i18n.Songs(len(tracks)))
	if len(spans) > 0 {
		spans = append(spans, core.Span{Content: " · "})
	}
	spans = append(spans, core.Span{Content: strings.Join(meta, " · ")})
	sub := core.Text{Spans: spans, Style: core.Style{FontSize: 13, Color: p.muted}}
	options := songListOptions{originalLabel: i18n.T("Album Order")}
	nodes := []core.Node{a.heroNode(p, a.cover(p, al.ImageURL, a.headingSize(212, 112), 14), i18n.T("Album"), al.Name, sub, a.visibleSongTracks(tracks, options))}
	if a.disk != nil && a.source() != a.local && len(tracks) > 0 {
		nodes = append(nodes, a.settingsAction(p, i18n.T("Keep Offline"), "album-keep-offline", false, func() { a.pinTracks(tracks, "") }))
	}
	if a.can("saveAlbum") {
		src := a.source()
		on := !al.Saved
		label := i18n.TC("Save", "library")
		if al.Saved {
			label = i18n.T("Remove from Saved")
		}
		nodes = append(nodes, a.settingsAction(p, label, "album-save", false, func() { a.sourceAction(src, func() error { return src.SaveAlbum(id, on) }, nil) }))
	}
	nodes = append(nodes, a.trackList(p, tracks, options))
	return a.songPageScroll(p, nodes...)
}

func (a *app) artistPage(cx *core.Scope, p palette, id string) core.Node {
	d := a.artists[id]
	if d == nil || d.page == nil {
		if d != nil && d.err != "" {
			if a.phoneLayout(cx) {
				return a.pageScroll(p, a.phoneNotice(p, "phone-artist-retry", i18n.T("Couldn't load this artist"), d.err, func() { a.loadArtist(id); a.bump() }))
			}
			return a.emptyNote(p, i18n.T("Couldn't load this artist"), d.err)
		}
		return a.loadingPage(p)
	}
	page := d.page

	// What the page lists follows what it has: songs only, albums only, or
	// the tab chosen when it has both.
	tab := d.tab
	switch {
	case len(page.Tracks) == 0:
		tab = 1
	case len(page.Albums) == 0:
		tab = 0
	}

	setTab := func(next int) func() {
		return func() {
			d.tab = next
			a.bump()
		}
	}

	var meta []string
	if len(page.Tracks) > 0 {
		meta = append(meta, i18n.Songs(len(page.Tracks)))
	}
	switch n := len(page.Albums); n {
	case 1:
		meta = append(meta, i18n.T("1 album"))
	case 0:
	default:
		meta = append(meta, i18n.Tf("%d albums", n))
	}

	options := songListOptions{covers: true, album: true}
	visible := a.visibleSongTracks(page.Tracks, options)
	header := core.View{Style: core.Style{Direction: core.Row, Gap: 28, AlignItems: core.AlignEnd, Padding: core.Symmetric(0, 12),
		Margin: core.Edges{Bottom: 8}}, Children: []core.Node{
		core.View{Style: core.Style{Width: core.Pt(212), Height: core.Pt(212), CornerRadius: 106,
			Shadows: []core.BoxShadow{{Offset: core.Point{Y: 18}, Blur: 40, Spread: -10, Color: p.cardShade}}},
			Children: []core.Node{a.coverRound(p, page.Artist.ImageURL, 212)}},
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 8}, Children: []core.Node{
			text(i18n.T("Artist"), 12, core.FontWeightSemibold, p.accent),
			core.Text{Content: page.Artist.Name, MaxLines: 2, Style: core.Style{FontSize: 30, FontWeight: core.FontWeight(800),
				LetterSpacing: -0.6, LineHeightMultiple: 1.2, Color: p.text}},
			text(strings.Join(meta, " · "), 13, core.FontWeightNormal, p.muted),
			core.Show{When: func() bool { return len(page.Tracks) > 0 }, Then: func(*core.Scope) core.Node {
				return a.playButtons(p, visible)
			}},
		}},
	}}
	if a.phoneLayout(cx) {
		header = a.heroNode(p, a.coverRound(p, page.Artist.ImageURL, 112), i18n.T("Artist"), page.Artist.Name, text(strings.Join(meta, " · "), 13, core.FontWeightNormal, p.muted), visible).(core.View)
	}

	tabs := core.View{Style: core.Style{Direction: core.Row, Gap: 2, Padding: core.All(2), Background: p.hover,
		CornerRadius: 8, AlignSelf: core.AlignEnd}, Children: func() []core.Node {
		var buttons []core.Node
		for i, label := range []string{i18n.T("Songs"), i18n.T("Albums")} {
			index := i
			selected := tab == index
			bg, fg := core.Color(0), p.muted
			if selected {
				bg, fg = p.bg, p.text
			}
			buttons = append(buttons, base.Button{Label: label, OnPress: func(core.PressEvent) { setTab(index)() },
				Style: core.Style{MinHeight: core.Pt(a.headingSize(0, 48)), JustifyContent: core.JustifyCenter, Padding: core.Symmetric(5, 12), CornerRadius: 7, Background: bg,
					Hover: &core.Style{Background: p.sidebar}},
				Children: []core.Node{text(label, 12.5, core.FontWeightMedium, fg)}})
		}
		return buttons
	}()}
	var body []core.Node
	body = append(body, header)
	if a.can("followArtist") {
		src := a.source()
		on := !page.Artist.Following
		label := i18n.T("Follow")
		if page.Artist.Following {
			label = i18n.T("Following")
		}
		body = append(body, a.settingsAction(p, label, "artist-follow", false, func() { a.sourceAction(src, func() error { return src.FollowArtist(id, on) }, nil) }))
	}
	if len(page.Tracks) > 0 && len(page.Albums) > 0 {
		label := i18n.T("Songs")
		if tab == 1 {
			label = i18n.T("Albums")
		}
		body = append(body, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 12), Margin: core.Edges{Top: a.headingSize(34, 20), Bottom: 14}},
			Children: []core.Node{
				core.Text{Content: label, Style: core.Style{FlexGrow: 1, FontSize: a.headingSize(19, phoneFontSection), FontWeight: a.headingWeight(),
					LetterSpacing: -0.3, Color: p.text}},
				tabs,
			}})
	} else {
		section := i18n.T("Songs")
		if tab == 1 {
			section = i18n.T("Albums")
		}
		body = append(body, core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{a.sectionHeader(p, section, "")}})
	}
	if tab == 1 {
		body = append(body, a.cardGrid(p, len(page.Albums), func(i int) core.Node { return a.albumCard(p, page.Albums[i]) }))
		if len(page.Albums) == 0 {
			body = append(body, a.emptyNote(p, i18n.T("No albums"), ""))
		}
	} else {
		body = append(body, a.trackList(p, page.Tracks, options))
		return a.songPageScroll(p, body...)
	}
	return a.pageScroll(p, body...)
}

func (a *app) browsePage(cx *core.Scope, p palette, id string) core.Node {
	d := a.browses[id]
	if d == nil || d.browse == nil {
		if d != nil && d.err != "" {
			if a.phoneLayout(cx) {
				return a.pageScroll(p, a.phoneNotice(p, "phone-page-retry", i18n.T("Couldn't load this page"), d.err, func() { a.loadBrowse(id, true); a.bump() }))
			}
			return a.emptyNote(p, i18n.T("Couldn't load this page"), d.err)
		}
		return a.loadingPage(p)
	}
	b := d.browse
	var body []core.Node
	if b.ImageURL != "" {
		body = append(body, a.coverRound(p, b.ImageURL, 96))
	}
	if b.Description != "" {
		body = append(body, text(b.Description, 14, core.FontWeightNormal, p.muted))
	}
	title := b.Title
	if id == "recent" && a.source() != a.local {
		title = a.accountPlayHistoryTitle()
	}
	if title != "" && !a.phoneLayout(cx) {
		body = append(body, a.titleBlock(p, title, b.Subtitle))
	} else if b.Subtitle != "" {
		body = append(body, core.Text{Content: b.Subtitle, Style: core.Style{FontSize: 12, Color: p.muted, Margin: core.Edges{Bottom: 12}}})
	}
	longSongs := false
	for i, sec := range b.Sections {
		body = append(body, a.browseSection(p, sec, id, i, i == 0)...)
		longSongs = longSongs || len(sec.Tracks) >= minSongBrowseCount
	}
	if longSongs && !songBrowsePreview(id) {
		return a.songPageScroll(p, body...)
	}
	return a.pageScroll(p, body...)
}

func (a *app) loadingPage(p palette) core.Node {
	if a.phoneLayout(a.cx) {
		return a.phoneSkeleton(p, false)
	}
	return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		Children: []core.Node{text(i18n.T("Loading…"), 13, core.FontWeightNormal, p.muted)}}
}

// searchPage is a search's results, by kind.
func (a *app) searchPage(cx *core.Scope, p palette, r route) core.Node {
	if r.query == "" {
		return a.searchHistoryPage(p)
	}
	d := a.searches[r]
	if d != nil && a.phoneLayout(cx) {
		return a.phoneSearchResults(cx, p, r, d)
	}
	if d != nil && d.revision != nil {
		d.revision.Get()
	}
	if d == nil || d.loading && !d.loaded {
		if a.phoneLayout(cx) {
			return a.pageScroll(p, a.searchHeader(p, r), a.phoneSkeletonRows(p, 5))
		}
		return a.pageScroll(p, a.searchHeader(p, r), a.loadingPage(p))
	}
	if d.err != "" && !d.loaded {
		if a.phoneLayout(cx) {
			return a.pageScroll(p, a.searchHeader(p, r), a.phoneNotice(p, "phone-search-retry", i18n.T("The search failed"), d.err, func() { a.loadSearch(r, false) }))
		}
		return a.pageScroll(p, a.searchHeader(p, r), a.emptyNote(p, i18n.T("The search failed"), d.err))
	}
	var body []core.Node
	switch r.kind {
	case music.SearchTracks:
		if len(d.res.Tracks) == 0 {
			body = append(body, a.emptyNote(p, i18n.T("No songs found"), i18n.T("Try another search.")))
		} else {
			body = append(body, a.trackList(p, d.res.Tracks, songListOptions{covers: true, album: true, compact: true}))
		}
	case music.SearchAlbums:
		if len(d.res.Albums) == 0 {
			body = append(body, a.emptyNote(p, i18n.T("No albums found"), i18n.T("Try another search.")))
		} else {
			body = append(body, a.cardGrid(p, len(d.res.Albums), func(i int) core.Node { return a.albumCard(p, d.res.Albums[i]) }))
		}
	case music.SearchArtists:
		if len(d.res.Artists) == 0 {
			body = append(body, a.emptyNote(p, i18n.T("No artists found"), i18n.T("Try another search.")))
		} else {
			body = append(body, a.cardGrid(p, len(d.res.Artists), func(i int) core.Node { return a.artistCard(p, d.res.Artists[i]) }))
		}
	case music.SearchShows:
		body = append(body, a.cardGrid(p, len(d.res.Shows), func(i int) core.Node { return a.showCard(p, d.res.Shows[i]) }))
	case music.SearchPlaylists:
		if len(d.res.Playlists) == 0 {
			body = append(body, a.emptyNote(p, i18n.T("No playlists found"), i18n.T("Try another search.")))
		} else {
			body = append(body, a.cardGrid(p, len(d.res.Playlists), func(i int) core.Node { return a.playlistCard(p, d.res.Playlists[i]) }))
		}
	}
	if d.err != "" {
		body = append(body, a.emptyNote(p, i18n.T("The search failed"), d.err))
	}
	if d.more {
		label := i18n.T("Load More")
		if d.loading {
			label = i18n.T("Loading…")
		}
		body = append(body, base.Button{TestID: "search-load-more", Label: label,
			Disabled: func() bool { return d.loading }, OnPress: func(core.PressEvent) { a.loadMoreSearch(r) },
			Style:    core.Style{Padding: core.Symmetric(10, 16), Margin: core.Edges{Top: 16}, CornerRadius: 8, Background: p.hover},
			Children: []core.Node{text(label, 13, core.FontWeightMedium, p.text)}})
	}
	body = append([]core.Node{a.searchHeader(p, r)}, body...)
	return a.pageScroll(p, body...)
}

// searchKinds are the kinds of search and their tabs.
var searchKinds = []struct {
	kind  music.SearchKind
	label string
}{
	{music.SearchTracks, i18n.N("Songs")},
	{music.SearchArtists, i18n.N("Artists")},
	{music.SearchAlbums, i18n.N("Albums")},
	{music.SearchPlaylists, i18n.N("Playlists")},
	{music.SearchShows, i18n.N("Podcasts")},
}

func (a *app) searchHeader(p palette, r route) core.Node {
	minHeight := core.Points(0)
	if a.phoneLayout(a.cx) {
		minHeight = 48
	}
	var tabs []core.Node
	for _, k := range searchKinds {
		if k.kind == music.SearchShows && a.source() == a.local {
			continue
		}
		kind := k.kind
		selected := r.kind == kind
		fg := p.muted
		bg := core.Color(0)
		if selected {
			fg, bg = p.text, p.hover
		}
		tabStyle := core.Style{MinHeight: core.Pt(minHeight), JustifyContent: core.JustifyCenter, Padding: core.Symmetric(6, 14), CornerRadius: 999, Background: bg, Hover: &core.Style{Background: p.sidebar}}
		if a.phoneLayout(a.cx) {
			tabStyle = core.Style{MinHeight: core.Pt(48), JustifyContent: core.JustifyCenter, Padding: core.Symmetric(6, 12), BorderColor: p.accent}
			if selected {
				fg = p.accent
				tabStyle.Borders = core.Edges{Bottom: 2}
			}
		}
		tabs = append(tabs, base.Button{TestID: "search-tab-" + string(kind), Label: i18n.T(k.label), OnPress: func(core.PressEvent) {
			a.showSearchRoute(route{page: pageSearch, query: r.query, kind: kind})
		}, Style: tabStyle,
			Children: []core.Node{text(i18n.T(k.label), 13, core.FontWeightSemibold, fg)}})
	}
	if a.phoneLayout(a.cx) {
		return core.Scroll{Horizontal: true, HideIndicator: true, Style: core.Style{FlexShrink: core.NoShrink, Margin: core.Edges{Bottom: 16}}, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Height: core.Pt(48), Gap: 4}, Children: tabs},
		}}
	}
	return core.View{Style: core.Style{Padding: core.Symmetric(0, 12), Gap: 14, Margin: core.Edges{Bottom: 18}}, Children: []core.Node{
		core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
			text(i18n.T("Search"), 12, core.FontWeightSemibold, p.muted),
			text("“"+r.query+"”", 30, core.FontWeightBold, p.text),
		}},
		core.View{Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter}, Children: tabs},
	}}
}

func (a *app) searchHistoryPage(p palette) core.Node {
	if a.phoneLayout(a.cx) {
		return a.phoneSearchHistory(p)
	}
	height := core.Points(38)
	if a.phoneLayout(a.cx) {
		height = 48
	}
	var body []core.Node
	body = append(body, a.titleBlock(p, i18n.T("Search"), ""))
	if len(a.set.SearchHistory) == 0 {
		return a.pageScroll(p, append(body, a.emptyNote(p, i18n.T("Search your library"), i18n.T("Find songs, albums and artists.")))...)
	}
	var rows []core.Node
	rows = append(rows, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 12)}, Children: []core.Node{
		text(i18n.T("Recent Searches"), 14, core.FontWeightSemibold, p.text),
		core.View{Style: core.Style{FlexGrow: 1}},
		a.footerRow(p, "clear-history", lucideTrash, i18n.T("Clear"), func() {
			a.set.SearchHistory = nil
			a.set.save()
			a.bump()
		}),
	}})
	for _, q := range a.set.SearchHistory {
		query := q
		rows = append(rows, base.Button{Label: query, OnPress: func(core.PressEvent) {
			a.search(query)
		}, StyleFunc: func() core.Style {
			return core.Style{Height: core.Pt(height), Padding: core.Symmetric(0, 12), Gap: 10, Direction: core.Row, AlignItems: core.AlignCenter,
				CornerRadius: 8, Hover: &core.Style{Background: p.sidebar}}
		}, Children: []core.Node{icon(lucideSearch, 14, p.faint), text(query, 13, core.FontWeightNormal, p.text)}})
	}
	return a.pageScroll(p, body[0], core.View{Style: core.Style{Gap: 2}, Children: rows})
}

// currentID is the ID of the track playing, "" for none.
func (a *app) currentID() string {
	if t := a.pl.Current(); t != nil {
		return t.ID
	}
	return ""
}
