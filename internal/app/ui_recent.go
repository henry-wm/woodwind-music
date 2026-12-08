package app

import (
	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
)

func (a *app) openRecent() { a.open(route{page: pageRecent}) }

func (a *app) accountPlayHistoryTitle() string {
	return i18n.Tf("%s Account Play History", a.sourceName())
}

func (a *app) recentPreview(p palette) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		tracks := a.recentTracks(5, "")
		if len(tracks) == 0 {
			return core.Group{}
		}
		return core.View{TestID: "recent-preview", Children: []core.Node{
			core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{
				a.sectionHeaderAction(p, i18n.T("Recently Played"), true, a.openRecent),
			}},
			a.trackList(p, tracks, songListOptions{covers: true, compact: true}),
		}}
	})
}

func (a *app) recentPage(cx *core.Scope, p palette) core.Node {
	tracks := a.recentTracks(0, "")
	if len(tracks) == 0 {
		return a.emptyNote(p, i18n.T("No playback history yet"), "")
	}
	var body []core.Node
	if !a.phoneLayout(cx) {
		body = append(body, a.titleBlock(p, i18n.T("Recently Played"), i18n.Songs(len(tracks))))
	}
	body = append(body, a.trackList(p, tracks, songListOptions{covers: true, album: true, compact: true}))
	return a.pageScroll(p, body...)
}
