package app

import (
	"slices"

	"github.com/HengWh/woodwind-music/internal/i18n"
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
	for _, item := range a.phoneNavigationItems() {
		if item.Page == "recent" {
			return true
		}
	}
	return false
}

func (a *app) mergePhoneRecentTracks(device []music.Track, account *browseData) []music.Track {
	tracks := slices.Clone(device)
	if account == nil || account.browse == nil {
		return tracks
	}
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
		tracks := a.recentTracks(1, "")
		if len(tracks) == 0 {
			return card
		}
		tr := tracks[0]
		card.key, card.name, card.artist, card.cover = historyKey(tr), tr.Name, tr.ArtistNames(), tr.Album.ImageURL
		if card.cover == "" {
			a.playRev.Get()
			if current := a.pl.Current(); current != nil && historyKey(*current) == card.key {
				card.cover = current.Album.ImageURL
			}
		}
		if card.cover == "" && a.disk != nil {
			a.diskRev.Get()
			card.cover = a.disk.Cover(tr)
		}
		return card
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

func (a *app) recentPage(cx *core.Scope, p palette) core.Node {
	tracks := a.recentTracks(0, "")
	var body []core.Node
	if a.phoneLayout(cx) {
		var account *browseData
		accountLoading := false
		if a.hasAccountPlayHistory() {
			cx.Effect(func() {
				if a.browses["recent"] == nil {
					a.loadBrowse("recent", false)
				}
			})
			account = a.browses["recent"]
			accountLoading = account == nil || account.loading
			tracks = a.mergePhoneRecentTracks(tracks, account)
		}
		if len(tracks) == 0 {
			if accountLoading {
				return a.pageScroll(p, a.phoneSkeletonRows(p, 4))
			}
			if account != nil && account.err != "" && a.account != nil {
				return a.pageScroll(p, a.phoneNotice(p, "phone-recent-retry", i18n.T("Couldn't load this page"), account.err, func() {
					a.loadBrowse("recent", true)
					a.bump()
				}))
			}
			return a.emptyNote(p, i18n.T("No playback history yet"), "")
		}
		body = append(body, a.trackList(p, tracks, songListOptions{covers: true, album: true, compact: true}))
		if account != nil && account.loading {
			body = append(body, a.phoneSkeletonRows(p, 2))
		}
		return a.pageScroll(p, body...)
	}
	if len(tracks) == 0 {
		return a.emptyNote(p, i18n.T("No playback history yet"), "")
	}
	body = append(body, a.titleBlock(p, i18n.T("Recently Played"), i18n.Songs(len(tracks))))
	body = append(body, a.trackList(p, tracks, songListOptions{covers: true, album: true, compact: true}))
	return a.pageScroll(p, body...)
}
