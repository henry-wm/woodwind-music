package app

import (
	"reflect"
	"strings"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

type homeLinkKind int

const (
	homeLinkOther homeLinkKind = iota
	homeLinkFM
	homeLinkDiscover
	homeLinkCharts
	homeLinkAudiobook
)

const maxHomeExpandedCards = 10

func classifyHomeLink(l music.Link) homeLinkKind {
	if strings.TrimSpace(l.ImageURL) != "" {
		return homeLinkOther
	}
	page := strings.ToLower(strings.TrimSpace(l.Page))
	switch {
	case page == "fm" || page == "radio" || page == "stations" ||
		page == "private-fm" || page == "personal-fm" || page == "private_fm" || page == "personal_fm" ||
		strings.HasPrefix(page, "fm/") || strings.HasPrefix(page, "radio/") || strings.HasPrefix(page, "stations/"):
		return homeLinkFM
	case page == "discover" || page == "explore" || page == "discover-music" || page == "music-discover":
		return homeLinkDiscover
	case page == "charts" || page == "chart" || page == "rank" || page == "ranks" ||
		page == "ranking" || page == "toplist" || page == "toplists" ||
		strings.HasPrefix(page, "charts/") || strings.HasPrefix(page, "rank/"):
		return homeLinkCharts
	case page == "audiobook" || page == "audiobooks" || page == "book" || page == "books" ||
		page == "ting" || page == "novel" || page == "story" || page == "audio-book" || page == "audio_book" ||
		strings.HasPrefix(page, "audiobook/") || strings.HasPrefix(page, "audiobooks/") || strings.HasPrefix(page, "books/"):
		return homeLinkAudiobook
	}
	switch i18n.MatchHomeLinkTitle(l.Title) {
	case "fm":
		return homeLinkFM
	case "discover":
		return homeLinkDiscover
	case "charts":
		return homeLinkCharts
	case "audiobook":
		return homeLinkAudiobook
	default:
		return homeLinkOther
	}
}

func homeLinkIcon(l music.Link) *core.SVG {
	switch classifyHomeLink(l) {
	case homeLinkCharts:
		return lucide.ChartNoAxesCombined()
	case homeLinkFM:
		return lucide.Radio()
	case homeLinkDiscover:
		return lucide.Compass()
	case homeLinkAudiobook:
		return lucide.BookHeadphones()
	}
	page := strings.ToLower(strings.TrimSpace(l.Page))
	switch {
	case strings.Contains(page, "chart") || strings.Contains(page, "rank"):
		return lucide.ChartNoAxesCombined()
	case strings.Contains(page, "radio") || strings.Contains(page, "fm"):
		return lucide.Radio()
	case strings.Contains(page, "book") || strings.Contains(page, "audio"):
		return lucide.BookHeadphones()
	case strings.Contains(page, "podcast") || strings.Contains(page, "show"):
		return lucide.Rss()
	case strings.Contains(page, "discover") || strings.Contains(page, "explore"):
		return lucide.Compass()
	case strings.Contains(page, "playlist"):
		return lucideList
	case strings.Contains(page, "album"):
		return lucideDisc
	case strings.Contains(page, "artist"):
		return lucideUser
	}
	switch i18n.MatchHomeLinkTitle(l.Title) {
	case "charts":
		return lucide.ChartNoAxesCombined()
	case "fm":
		return lucide.Radio()
	case "audiobook":
		return lucide.BookHeadphones()
	case "podcast":
		return lucide.Rss()
	case "discover":
		return lucide.Compass()
	case "playlist":
		return lucideList
	case "album":
		return lucideDisc
	case "artist":
		return lucideUser
	default:
		return lucideNote
	}
}

func allLinksCoverless(links []music.Link) bool {
	if len(links) == 0 {
		return false
	}
	for _, l := range links {
		if strings.TrimSpace(l.ImageURL) != "" {
			return false
		}
	}
	return true
}

func phoneHomeFMLink(home *music.Browse) (music.Link, bool) {
	if home == nil {
		return music.Link{}, false
	}
	for _, sec := range home.Sections {
		for _, l := range sec.Links {
			if classifyHomeLink(l) == homeLinkFM {
				return l, true
			}
		}
	}
	return music.Link{}, false
}

func phoneHomeExpandablePages(home *music.Browse) []string {
	if home == nil {
		return nil
	}
	var pages []string
	seen := map[string]bool{}
	for _, sec := range home.Sections {
		for _, l := range sec.Links {
			kind := classifyHomeLink(l)
			if (kind == homeLinkCharts || kind == homeLinkAudiobook) && l.Page != "" && !seen[l.Page] {
				seen[l.Page] = true
				pages = append(pages, l.Page)
			}
		}
	}
	return pages
}

func (a *app) phoneHomeUsesBrowse(id string) bool {
	for _, page := range phoneHomeExpandablePages(a.home) {
		if page == id {
			return true
		}
	}
	return false
}

func (a *app) prefetchPhoneHomeBrowses() {
	if a.source() == a.local || !a.can("browse") {
		return
	}
	for _, page := range phoneHomeExpandablePages(a.home) {
		if d := a.browses[page]; d != nil && (d.loading || d.browse != nil || d.err != "") {
			continue
		}
		a.loadBrowse(page, false)
	}
}

func expandedPhoneHomeSection(link music.Link, browse *music.Browse) music.Section {
	title := link.Title
	if title == "" && browse != nil {
		title = browse.Title
	}
	out := music.Section{Title: title, MorePage: link.Page}
	if browse == nil {
		return out
	}
	count := 0
	for _, sec := range browse.Sections {
		for _, v := range sec.Shows {
			if count >= maxHomeExpandedCards {
				break
			}
			out.Shows = append(out.Shows, v)
			count++
		}
		for _, v := range sec.Playlists {
			if count >= maxHomeExpandedCards {
				break
			}
			out.Playlists = append(out.Playlists, v)
			count++
		}
		for _, v := range sec.Albums {
			if count >= maxHomeExpandedCards {
				break
			}
			out.Albums = append(out.Albums, v)
			count++
		}
		for _, v := range sec.Links {
			if count >= maxHomeExpandedCards {
				break
			}
			if strings.TrimSpace(v.ImageURL) != "" {
				out.Links = append(out.Links, v)
				count++
			}
		}
		if count >= maxHomeExpandedCards {
			break
		}
	}
	if count == 0 {
		for _, sec := range browse.Sections {
			for _, v := range sec.Artists {
				if count >= maxHomeExpandedCards {
					break
				}
				out.Artists = append(out.Artists, v)
				count++
			}
			for _, v := range sec.Stations {
				if count >= maxHomeExpandedCards {
					break
				}
				out.Stations = append(out.Stations, v)
				count++
			}
			for _, v := range sec.Links {
				if count >= maxHomeExpandedCards {
					break
				}
				out.Links = append(out.Links, v)
				count++
			}
			if count >= maxHomeExpandedCards {
				break
			}
		}
	}
	if count == 0 {
		for _, sec := range browse.Sections {
			for _, v := range sec.Tracks {
				if len(out.Tracks) >= 3 {
					break
				}
				out.Tracks = append(out.Tracks, v)
			}
			if len(out.Tracks) >= 3 {
				break
			}
		}
	}
	return out
}

func sectionHasItems(sec music.Section) bool {
	return len(sec.Tracks)+len(sec.Albums)+len(sec.Artists)+len(sec.Playlists)+len(sec.Shows)+len(sec.Stations)+len(sec.Links) > 0
}

func (a *app) pageBody(p palette) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		r := a.route.Get()
		switch r.page {
		case pageHome:
			a.navigationRev.Get()
			return a.homeView(p)
		case pageStored:
			a.navigationRev.Get()
			return a.storedPage(cx, p)
		case pageRecent:
			a.navigationRev.Get()
			return a.recentPage(cx, p)
		}
		return core.Dynamic(func(cx *core.Scope) core.Node {
			a.rev.Get()
			if r.page == pageSection && r.id == "" {
				a.homeRev.Get()
			}
			return a.page(cx, p)
		})
	})
}

func (a *app) homeView(p palette) core.Node {
	return core.Show{
		When: func() bool { a.homeRev.Get(); return hasHome(a.home) },
		Then: func(cx *core.Scope) core.Node {
			if a.phoneLayout(cx) {
				return a.phoneHome(cx, p)
			}
			return a.homePage(cx, p)
		},
		Else: func(*core.Scope) core.Node {
			return core.Dynamic(func(cx *core.Scope) core.Node {
				a.homeRev.Get()
				if a.homeBusy && a.homeErr == "" {
					if a.phoneLayout(cx) {
						return a.phoneSkeleton(p, true)
					}
					return a.emptyNote(p, i18n.T("Looking for music…"), i18n.T("Songs will show here as they're found."))
				}
				if a.homeErr != "" && a.phoneLayout(cx) {
					return a.pageScroll(p, a.phoneNotice(p, "phone-home-retry", i18n.T("Couldn't refresh your music"), a.homeErr, a.reloadHome))
				}
				return a.emptyHome(p)
			})
		},
	}
}

type homeSectionKey struct {
	page, title string
	occurrence  int
}

type homeSectionRow struct {
	key           homeSectionKey
	section       music.Section
	index         int
	first         bool
	expandLink    music.Link
	expandLoading bool
	expandErr     string
}

func sameHomeRow(a, b homeSectionRow) bool {
	return a.index == b.index && a.first == b.first && reflect.DeepEqual(a.section, b.section)
}

func samePhoneHomeRow(a, b homeSectionRow) bool {
	// Named destinations still open the same page when sections move.
	return (a.index == b.index || a.section.MorePage != "" || a.expandLink.Page != "") &&
		a.expandLink == b.expandLink && a.expandLoading == b.expandLoading && a.expandErr == b.expandErr &&
		reflect.DeepEqual(a.section, b.section)
}

func (a *app) homeRows(phone bool, build func(*core.Scope, homeSectionRow) core.Node) core.Node {
	equal := sameHomeRow
	if phone {
		equal = samePhoneHomeRow
	}
	return core.Each(func() []homeSectionRow {
		a.homeRev.Get()
		if !hasHome(a.home) {
			return nil
		}
		featured := -1
		if phone {
			featured = phoneFeaturedSection(a.home, a.source() == a.local)
		}
		var rows []homeSectionRow
		keys := map[homeSectionKey]int{}
		nextKey := func(page, title string) homeSectionKey {
			key := homeSectionKey{page: page, title: title}
			occurrence := keys[key]
			keys[key]++
			key.occurrence = occurrence
			return key
		}
		for i, sec := range a.home.Sections {
			if !phone {
				if sec.MorePage == "recent" {
					limit := 10
					if a.source() == a.local {
						limit = 12
					}
					tracks := a.recentTracks(limit, "")
					if len(tracks) == 0 {
						continue
					}
					if a.disk != nil {
						a.diskRev.Get()
						for i := range tracks {
							if tracks[i].Album.ImageURL == "" {
								tracks[i].Album.ImageURL = a.disk.Cover(tracks[i])
							}
						}
					}
					sec.Title, sec.Tracks = i18n.T("Recently Played"), tracks
				}
				row := homeSectionRow{
					key: nextKey(sec.MorePage, sec.Title), section: sec, index: i, first: len(rows) == 0,
				}
				rows = append(rows, row)
				continue
			}
			if sec.MorePage == "recent" || sec.MorePage == "new" {
				continue
			}
			var expanded []music.Link
			if len(sec.Links) > 0 {
				var kept []music.Link
				for _, l := range sec.Links {
					if l.Page == "new" {
						continue
					}
					switch classifyHomeLink(l) {
					case homeLinkFM, homeLinkDiscover:
						continue
					case homeLinkCharts, homeLinkAudiobook:
						if l.Page != "" {
							expanded = append(expanded, l)
							continue
						}
						kept = append(kept, l)
					default:
						kept = append(kept, l)
					}
				}
				sec.Links = kept
			}
			if sectionHasItems(sec) || (len(expanded) == 0 && sec.Empty != "") {
				row := homeSectionRow{key: nextKey(sec.MorePage, sec.Title), section: sec, index: i}
				if i == featured {
					rows = append([]homeSectionRow{row}, rows...)
				} else {
					rows = append(rows, row)
				}
			}
			for _, link := range expanded {
				d := a.browses[link.Page]
				loading := a.can("browse") && (d == nil || d.loading)
				errMsg := ""
				var browse *music.Browse
				if d != nil {
					errMsg = d.err
					browse = d.browse
				}
				rows = append(rows, homeSectionRow{
					key:           nextKey("expanded:"+link.Page, link.Title),
					section:       expandedPhoneHomeSection(link, browse),
					index:         -1,
					expandLink:    link,
					expandLoading: loading,
					expandErr:     errMsg,
				})
			}
		}
		return rows
	}, func(r homeSectionRow) homeSectionKey { return r.key },
		func(cx *core.Scope, item func() homeSectionRow, _ func() int) core.Node {
			row := core.NewMemoFunc(cx, item, equal)
			return core.Dynamic(func(cx *core.Scope) core.Node { return build(cx, row.Get()) })
		})
}

func phoneFeaturedSection(home *music.Browse, local bool) int {
	first := -1
	if home != nil {
		for i, sec := range home.Sections {
			if len(sec.Tracks) == 0 || sec.MorePage == "recent" || sec.MorePage == "new" {
				continue
			}
			if sec.MorePage == "daily" {
				return i
			}
			if local && first < 0 {
				first = i
			}
		}
	}
	return first
}
