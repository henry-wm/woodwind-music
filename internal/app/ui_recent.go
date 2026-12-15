package app

import (
	"reflect"
	"slices"
	"strings"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/local"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

func (a *app) openRecent() { a.open(route{page: pageRecent}) }

func (a *app) accountPlayHistoryTitle() string {
	return i18n.Tf("%s Account Play History", a.sourceName())
}

func (a *app) hasAccountPlayHistory() bool {
	if a.source() == a.local || !a.can("browse") {
		return false
	}
	for _, item := range a.source().Info().Navigation {
		if item.Page == "recent" {
			return true
		}
	}
	return false
}

func (a *app) resolvedTrackCover(tr music.Track) string {
	if tr.Album.ImageURL != "" {
		return tr.Album.ImageURL
	}
	if a.disk != nil {
		if a.diskRev != nil {
			a.diskRev.Get()
		}
		if cover := a.disk.Cover(tr); cover != "" {
			return cover
		}
		if rec, ok := a.disk.Get(tr); ok && rec.CoverURL != "" {
			return rec.CoverURL
		}
	}
	if a.recentCoverRev != nil {
		a.recentCoverRev.Get()
	}
	key := historyKey(tr)
	if cover := a.recentTrackCovers[key]; cover != "" {
		return cover
	}
	if tr.Album.ID != "" {
		if cover := a.recentAlbumCovers[[2]string{key[0], tr.Album.ID}]; cover != "" {
			return cover
		}
	}
	return ""
}

func (a *app) knownCoverMaps() (map[[2]string]string, map[[2]string]string) {
	trackCovers := map[[2]string]string{}
	albumCovers := map[[2]string]string{}
	recordTrack := func(tr music.Track) {
		if tr.Album.ImageURL == "" {
			return
		}
		key := historyKey(tr)
		if trackCovers[key] == "" {
			trackCovers[key] = tr.Album.ImageURL
		}
		if tr.Album.ID != "" {
			albumKey := [2]string{key[0], tr.Album.ID}
			if albumCovers[albumKey] == "" {
				albumCovers[albumKey] = tr.Album.ImageURL
			}
		}
	}
	recordAlbum := func(srcID string, al music.Album) {
		if al.ID == "" || al.ImageURL == "" {
			return
		}
		if srcID == "" {
			srcID = local.ID
		}
		albumKey := [2]string{srcID, al.ID}
		if albumCovers[albumKey] == "" {
			albumCovers[albumKey] = al.ImageURL
		}
	}
	recordBrowse := func(srcID string, b *music.Browse) {
		if b == nil {
			return
		}
		for _, sec := range b.Sections {
			for _, tr := range sec.Tracks {
				if tr.Source == "" && srcID != "" {
					tr.Source = srcID
				}
				recordTrack(tr)
			}
			for _, al := range sec.Albums {
				recordAlbum(srcID, al)
			}
			for _, pl := range sec.Playlists {
				for _, tr := range pl.Tracks {
					if tr.Source == "" && srcID != "" {
						tr.Source = srcID
					}
					recordTrack(tr)
				}
			}
		}
	}

	activeID := ""
	if a.active != nil {
		activeID = a.active.Info().ID
	} else if a.local != nil {
		activeID = local.ID
	}
	if a.pl != nil {
		if current := a.pl.Current(); current != nil {
			recordTrack(*current)
		}
		for _, tr := range a.pl.Queue() {
			recordTrack(tr)
		}
	}
	for _, tr := range a.liked {
		recordTrack(tr)
	}
	for _, pl := range a.mine {
		for _, tr := range pl.Tracks {
			recordTrack(tr)
		}
	}
	recordBrowse(activeID, a.home)
	for _, d := range a.browses {
		if d != nil {
			recordBrowse(activeID, d.browse)
		}
	}
	for _, d := range a.playlists {
		if d != nil && d.playlist != nil {
			for _, tr := range d.playlist.Tracks {
				recordTrack(tr)
			}
		}
	}
	for _, d := range a.albums {
		if d != nil && d.album != nil {
			recordAlbum(activeID, d.album.Album)
			for _, tr := range d.album.Tracks {
				recordTrack(tr)
			}
		}
	}
	for _, d := range a.artists {
		if d != nil && d.page != nil {
			for _, tr := range d.page.Tracks {
				recordTrack(tr)
			}
			for _, al := range d.page.Albums {
				recordAlbum(activeID, al)
			}
		}
	}
	for r, d := range a.searches {
		if d == nil {
			continue
		}
		srcID := r.src
		if srcID == "" {
			srcID = activeID
		}
		for _, tr := range d.res.Tracks {
			recordTrack(tr)
		}
		for _, al := range d.res.Albums {
			recordAlbum(srcID, al)
		}
	}
	return trackCovers, albumCovers
}

func (a *app) enrichRecentTracks(tracks []music.Track) []music.Track {
	if len(tracks) == 0 {
		return tracks
	}
	out := slices.Clone(tracks)
	var trackCovers, albumCovers map[[2]string]string
	for i := range out {
		if out[i].Album.ImageURL != "" {
			continue
		}
		if cover := a.resolvedTrackCover(out[i]); cover != "" {
			out[i].Album.ImageURL = cover
			continue
		}
		if trackCovers == nil {
			trackCovers, albumCovers = a.knownCoverMaps()
		}
		key := historyKey(out[i])
		if cover := trackCovers[key]; cover != "" {
			out[i].Album.ImageURL = cover
			continue
		}
		if out[i].Album.ID != "" {
			if cover := albumCovers[[2]string{key[0], out[i].Album.ID}]; cover != "" {
				out[i].Album.ImageURL = cover
			}
		}
	}
	return out
}

func (a *app) cacheKnownRecentCovers(tracks []music.Track) {
	if a.recentTrackCovers == nil {
		a.recentTrackCovers = map[[2]string]string{}
	}
	if a.recentAlbumCovers == nil {
		a.recentAlbumCovers = map[[2]string]string{}
	}
	changed := false
	for _, tr := range tracks {
		if tr.Album.ImageURL == "" {
			continue
		}
		key := historyKey(tr)
		if a.recentTrackCovers[key] == "" {
			a.recentTrackCovers[key] = tr.Album.ImageURL
			changed = true
		}
		if tr.Album.ID != "" {
			albumKey := [2]string{key[0], tr.Album.ID}
			if a.recentAlbumCovers[albumKey] == "" {
				a.recentAlbumCovers[albumKey] = tr.Album.ImageURL
				changed = true
			}
		}
	}
	if changed && a.recentCoverRev != nil {
		a.recentCoverRev.Update(func(n int) int { return n + 1 })
	}
}

func (a *app) prefetchRecentCovers(tracks []music.Track) {
	if len(tracks) == 0 {
		return
	}
	if a.recentTrackCovers == nil {
		a.recentTrackCovers = map[[2]string]string{}
	}
	if a.recentAlbumCovers == nil {
		a.recentAlbumCovers = map[[2]string]string{}
	}
	if a.recentCoverTried == nil {
		a.recentCoverTried = map[[2]string]bool{}
	}
	if a.recentCoverSem == nil {
		a.recentCoverSem = make(chan struct{}, 2)
	}
	for _, tr := range tracks {
		if tr.Album.ImageURL != "" || a.resolvedTrackCover(tr) != "" {
			continue
		}
		key := historyKey(tr)
		srcID := key[0]
		if srcID == "" || srcID == local.ID || a.recentCoverTried[key] {
			continue
		}
		src := a.sourceByID(srcID)
		if src == nil || src == a.local {
			continue
		}
		canAlbum := tr.Album.ID != "" && src.Can("album")
		canSearch := tr.Name != "" && src.Can("search")
		if !canAlbum && !canSearch {
			continue
		}
		a.recentCoverTried[key] = true
		sem := a.recentCoverSem
		go func(src music.Source, tr music.Track, key [2]string) {
			sem <- struct{}{}
			defer func() { <-sem }()
			cover, extras := lookupTrackCover(src, tr)
			if cover == "" && len(extras) == 0 {
				return
			}
			a.post(func() {
				changed := false
				if cover != "" {
					if a.recentTrackCovers[key] != cover {
						a.recentTrackCovers[key] = cover
						changed = true
					}
					if tr.Album.ID != "" {
						albumKey := [2]string{key[0], tr.Album.ID}
						if a.recentAlbumCovers[albumKey] != cover {
							a.recentAlbumCovers[albumKey] = cover
							changed = true
						}
					}
				}
				for extraKey, extraURL := range extras {
					if extraURL != "" && a.recentTrackCovers[extraKey] == "" {
						a.recentTrackCovers[extraKey] = extraURL
						changed = true
					}
				}
				if changed && a.recentCoverRev != nil {
					a.recentCoverRev.Update(func(n int) int { return n + 1 })
				}
			})
		}(src, tr, key)
	}
}

func lookupTrackCover(src music.Source, tr music.Track) (string, map[[2]string]string) {
	srcID := historyKey(tr)[0]
	var extras map[[2]string]string
	if tr.Album.ID != "" && src.Can("album") {
		if al, err := src.Album(tr.Album.ID); err == nil && al != nil {
			cover := al.Album.ImageURL
			for _, item := range al.Tracks {
				if item.Source == "" {
					item.Source = srcID
				}
				if item.Album.ImageURL == "" {
					item.Album.ImageURL = cover
				}
				if item.Album.ImageURL != "" {
					if extras == nil {
						extras = map[[2]string]string{}
					}
					extras[historyKey(item)] = item.Album.ImageURL
					if cover == "" && item.ID == tr.ID {
						cover = item.Album.ImageURL
					}
				}
			}
			if cover == "" {
				for _, item := range al.Tracks {
					if item.Album.ImageURL != "" {
						cover = item.Album.ImageURL
						break
					}
				}
			}
			if cover != "" {
				return cover, extras
			}
		}
	}
	if tr.Name != "" && src.Can("search") {
		query := strings.TrimSpace(tr.Name)
		if len(tr.Artists) > 0 && strings.TrimSpace(tr.Artists[0].Name) != "" {
			query += " " + strings.TrimSpace(tr.Artists[0].Name)
		}
		if res, err := src.Search(query, music.SearchTracks, 0); err == nil && res != nil {
			for _, cand := range res.Tracks {
				if cand.ID == tr.ID && cand.Album.ImageURL != "" {
					return cand.Album.ImageURL, extras
				}
			}
			wantName := strings.TrimSpace(tr.Name)
			wantArtist := strings.TrimSpace(tr.ArtistNames())
			for _, cand := range res.Tracks {
				if cand.Album.ImageURL == "" || !strings.EqualFold(strings.TrimSpace(cand.Name), wantName) {
					continue
				}
				if wantArtist == "" || strings.EqualFold(strings.TrimSpace(cand.ArtistNames()), wantArtist) || samePrimaryArtist(cand.Artists, tr.Artists) {
					return cand.Album.ImageURL, extras
				}
			}
		}
	}
	return "", extras
}

func samePrimaryArtist(a, b []music.Artist) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	left, right := strings.TrimSpace(a[0].Name), strings.TrimSpace(b[0].Name)
	return left != "" && strings.EqualFold(left, right)
}

func (a *app) mergeRecentTracks(device []music.Track, account *browseData) []music.Track {
	if account == nil || account.browse == nil {
		return device
	}
	tracks := slices.Clone(device)
	srcID := ""
	if src := a.source(); src != a.local {
		srcID = src.Info().ID
	}
	index := make(map[[2]string]int, len(tracks))
	for i, tr := range tracks {
		index[historyKey(tr)] = i
	}
	for _, sec := range account.browse.Sections {
		for _, tr := range sec.Tracks {
			if tr.Source == "" && srcID != "" {
				tr.Source = srcID
			}
			if tr.Name == "" {
				continue
			}
			key := historyKey(tr)
			if existing, ok := index[key]; ok {
				if tracks[existing].Album.ImageURL == "" && tr.Album.ImageURL != "" {
					tracks[existing].Album.ImageURL = tr.Album.ImageURL
				}
				continue
			}
			index[key] = len(tracks)
			tracks = append(tracks, tr)
		}
	}
	return tracks
}

func (a *app) phoneRecentCard(cx *core.Scope, p palette) core.Node {
	latest := core.NewMemo(cx, func() (card struct {
		key                 [2]string
		name, artist, cover string
	}) {
		a.homeRev.Get() // An imported local track can recover its artwork.
		a.playRev.Get()
		tracks := a.enrichRecentTracks(a.recentTracks(1, ""))
		if len(tracks) == 0 {
			return card
		}
		tr := tracks[0]
		card.key, card.name, card.artist, card.cover = historyKey(tr), tr.Name, tr.ArtistNames(), tr.Album.ImageURL
		return card
	})
	cx.Effect(func() {
		card := latest.Get()
		if card.name != "" && card.cover == "" {
			a.prefetchRecentCovers(a.recentTracks(1, ""))
		}
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		track := latest.Get()
		background, border := phoneSettingsCardSurface(p)
		style := core.Style{Direction: core.Row, AlignItems: core.AlignCenter,
			MinHeight: core.Pt(88), Margin: core.Edges{Top: 12}, CornerRadius: 16, Background: background,
			BorderWidth: 0.75, BorderColor: border, BackdropFilters: p.frostFilters(14)}
		color := core.NewMemo(cx, func() core.Color {
			if track.cover != "" {
				a.artRev.Get()
				return a.coverTint(track.cover)
			}
			return 0
		})

		title := i18n.T("Recently Played")
		name := track.name
		var cover core.Node = core.View{Style: core.Style{
			Width: core.Pt(52), Height: core.Pt(52), FlexShrink: core.NoShrink, CornerRadius: 10,
			Background: p.accentSoft, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		}, Children: []core.Node{icon(lucide.ClockArrowLeft(), 22, p.accent)}}
		if name == "" {
			name = i18n.T("No playback history yet")
		}
		if track.cover != "" {
			cover = a.cover(p, track.cover, 52, 10)
		}
		labels := []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: []core.Node{
				core.Text{Content: title, MaxLines: 1, Style: core.Style{FontSize: phoneFontSection, FontWeight: core.FontWeightSemibold, Color: p.text}},
				icon(lucideChevronRight, 14, p.muted),
			}},
			core.Text{Content: name, MaxLines: 1, Style: core.Style{FontSize: phoneFontSong, Color: p.muted}},
		}
		if track.artist != "" {
			labels = append(labels, core.Text{Content: track.artist, MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, Color: p.muted}})
		}
		open := base.Button{TestID: "phone-recent", Label: title, OnPress: func(core.PressEvent) { a.openRecent() },
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexGrow: 1, FlexShrink: core.Shrink(1),
				MinWidth: core.Pt(0), MinHeight: core.Pt(86), Gap: 12, Padding: core.Symmetric(10, 14),
				Active: &core.Style{Opacity: core.Alpha(.78)}},
			Children: []core.Node{
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 4}, Children: labels},
				core.View{Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{cover}},
			}}

		return core.View{TestID: "phone-recent-card", Style: style, StyleFunc: func() core.Style {
			tint := color.Get()
			if tint == 0 {
				return core.Style{}
			}
			return core.Style{Gradients: []core.Gradient{core.LinearGradient(115, tint.Faded(.06), tint.Faded(.25))}}
		}, Children: []core.Node{open}}
	})
}

type recentPageState struct {
	tracks         []music.Track
	accountLoading bool
	accountErr     string
	hasAccount     bool
}

func (a *app) recentPage(cx *core.Scope, p palette) core.Node {
	phone := a.phoneLayout(cx)
	state := core.NewMemoFunc(cx, func() (view recentPageState) {
		a.rev.Get()
		tracks := a.recentTracks(0, "")
		if a.hasAccountPlayHistory() {
			account := a.browses["recent"]
			view.accountLoading = account == nil || account.loading
			if account != nil {
				view.accountErr = account.err
			}
			view.hasAccount = a.account != nil
			tracks = a.mergeRecentTracks(tracks, account)
		}
		view.tracks = a.enrichRecentTracks(tracks)
		return view
	}, func(previous, next recentPageState) bool {
		return reflect.DeepEqual(previous, next)
	})
	cx.Effect(func() {
		tracks := state.Get().tracks
		a.cacheKnownRecentCovers(tracks)
		a.prefetchRecentCovers(tracks)
	})
	hasTracks := core.NewMemo(cx, func() bool {
		return len(state.Get().tracks) > 0
	})
	rows := core.NewMemoFunc(cx, func() *songRows {
		return &songRows{tracks: state.Get().tracks}
	}, func(previous, next *songRows) bool {
		return reflect.DeepEqual(previous.tracks, next.tracks)
	})
	return core.Show{
		When: hasTracks.Get,
		Then: func(*core.Scope) core.Node {
			var body []core.Node
			if !phone {
				body = append(body, core.Dynamic(func(*core.Scope) core.Node {
					return a.titleBlock(p, i18n.T("Recently Played"), i18n.Songs(len(state.Get().tracks)))
				}))
			}
			list := a.trackRows(p, rows.Get, songListOptions{covers: true, album: true, compact: true, doublePressPlay: true})
			list.Viewport = core.ListViewportParent
			body = append(body, list)
			if phone {
				body = append(body, core.Show{When: func() bool { return state.Get().accountLoading }, Then: func(*core.Scope) core.Node {
					return a.phoneSkeletonRows(p, 2)
				}})
			}
			return a.pageScroll(p, body...)
		},
		Else: func(*core.Scope) core.Node {
			return core.Dynamic(func(*core.Scope) core.Node {
				view := state.Get()
				if view.accountLoading {
					if phone {
						return a.pageScroll(p, a.phoneSkeletonRows(p, 4))
					}
					return a.loadingPage(p)
				}
				if view.accountErr != "" {
					retry := func() {
						a.loadBrowse("recent", true)
						a.bump()
					}
					if !phone {
						return a.pageScroll(p, a.titleBlock(p, i18n.T("Recently Played"), ""),
							core.View{Style: core.Style{AlignItems: core.AlignStart, Gap: 8}, Children: []core.Node{
								text(i18n.T("Couldn't load this page"), 14, core.FontWeightMedium, p.text),
								text(view.accountErr, 13, core.FontWeightNormal, p.muted),
								a.settingsAction(p, i18n.T("Retry"), "recent-retry", false, retry),
							}})
					}
					if view.hasAccount {
						return a.pageScroll(p, a.phoneNotice(p, "phone-recent-retry", i18n.T("Couldn't load this page"), view.accountErr, retry))
					}
				}
				return a.emptyNote(p, i18n.T("No playback history yet"), "")
			})
		},
	}
}
