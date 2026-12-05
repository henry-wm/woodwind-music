package app

import (
	"reflect"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/nsgo-dev/nsgo/core"
)

func (a *app) pageBody(p palette) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		r := a.route.Get()
		if r.page == pageHome {
			a.navigationRev.Get()
			return a.homeView(p)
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
	key        homeSectionKey
	section    music.Section
	index      int
	recentRail bool
}

func sameHomeRow(a, b homeSectionRow) bool {
	return a.index == b.index && a.recentRail == b.recentRail && reflect.DeepEqual(a.section, b.section)
}

func samePhoneHomeRow(a, b homeSectionRow) bool {
	// Named destinations still open the same page when sections move.
	return (a.index == b.index || a.section.MorePage != "") &&
		a.recentRail == b.recentRail && reflect.DeepEqual(a.section, b.section)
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
			featured = phoneFeaturedSection(a.home)
		}
		var rows, recent []homeSectionRow
		keys := map[homeSectionKey]int{}
		for i, sec := range a.home.Sections {
			key := homeSectionKey{page: sec.MorePage, title: sec.Title}
			occurrence := keys[key]
			keys[key]++
			key.occurrence = occurrence
			row := homeSectionRow{key: key, section: sec, index: i}
			switch {
			case i == featured:
				rows = append([]homeSectionRow{row}, rows...)
			case phone && sec.MorePage == "recent":
				row.recentRail = true
				recent = append(recent, row)
			default:
				rows = append(rows, row)
			}
		}
		return append(rows, recent...)
	}, func(r homeSectionRow) homeSectionKey { return r.key },
		func(cx *core.Scope, item func() homeSectionRow, _ func() int) core.Node {
			row := core.NewMemoFunc(cx, item, equal)
			return core.Dynamic(func(cx *core.Scope) core.Node { return build(cx, row.Get()) })
		})
}

func phoneFeaturedSection(home *music.Browse) int {
	first := -1
	if home != nil {
		for i, sec := range home.Sections {
			if len(sec.Tracks) == 0 {
				continue
			}
			if sec.MorePage == "daily" {
				return i
			}
			if first < 0 {
				first = i
			}
		}
	}
	return first
}
