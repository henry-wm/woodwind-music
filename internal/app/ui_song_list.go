package app

import (
	"slices"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type songListKey struct {
	route
	section int
}

type songListOptions struct {
	covers, album bool
	compact       bool
	playlist      string
	section       int
}

type songRows struct {
	tracks   []music.Track
	original []int
	jumps    []songJump
}

func (r *songRows) originalIndex(i int) int {
	if r.original == nil {
		return i
	}
	return r.original[i]
}

type songJump struct {
	letter string
	index  int
}

func songJumps(count int, letterAt func(int) string) []songJump {
	var jumps []songJump
	for i := range count {
		letter := letterAt(i)
		if len(jumps) == 0 || jumps[len(jumps)-1].letter != letter {
			jumps = append(jumps, songJump{letter, i})
		}
	}
	return jumps
}

type songListData struct {
	tracks []music.Track
	search []music.SongSearch
	titles []music.SongTitle
	order  []int
}

func (d *songListData) project(text string) *songRows {
	tracks := d.tracks
	if d.order == nil {
		d.order = make([]int, len(tracks))
		d.titles = make([]music.SongTitle, len(tracks))
		for i, track := range tracks {
			d.order[i] = i
			d.titles[i] = music.PinyinTitle(track.Name)
		}
		slices.SortStableFunc(d.order, func(a, b int) int { return d.titles[a].Compare(d.titles[b]) })
	}
	indices := d.order
	query := music.NewSongQuery(text)
	if !query.Empty() {
		if d.search == nil {
			d.search = make([]music.SongSearch, len(tracks))
			for i := range tracks {
				d.search[i] = tracks[i].SongSearch()
			}
		}
		indices = make([]int, 0, len(tracks))
		for _, i := range d.order {
			if query.Matches(d.search[i]) {
				indices = append(indices, i)
			}
		}
	}
	rows := &songRows{
		tracks:   make([]music.Track, len(indices)),
		original: indices,
		jumps:    songJumps(len(indices), func(i int) string { return d.titles[indices[i]].Letter }),
	}
	for i, original := range indices {
		rows.tracks[i] = tracks[original]
	}
	return rows
}

type songBrowser struct {
	query       *core.Signal[string]
	rows        *core.Memo[*songRows]
	listRef     *core.Ref
	controlsRef *core.Ref
}

func (a *app) newSongBrowser(cx *core.Scope, key songListKey, tracks func() []music.Track) songBrowser {
	if a.songQueries == nil {
		a.songQueries = map[songListKey]*core.Signal[string]{}
	}
	query := a.songQueries[key]
	if query == nil {
		query = core.NewSignal(a.cx, "")
		a.songQueries[key] = query
	}
	data := core.NewMemo(cx, func() *songListData { return &songListData{tracks: tracks()} })
	return songBrowser{query: query, listRef: new(core.Ref), controlsRef: new(core.Ref),
		rows: core.NewMemo(cx, func() *songRows {
			d := data.Get()
			if len(d.tracks) < minSongBrowseCount {
				return &songRows{tracks: d.tracks}
			}
			return d.project(query.Get())
		})}
}

func songBrowsePreview(pageID string) bool {
	return pageID == "" || pageID == "daily" || pageID == "discover"
}

func (a *app) trackList(p palette, tracks []music.Track, options songListOptions) core.Node {
	if len(tracks) == 0 {
		return core.Group{}
	}
	if options.compact || len(tracks) < minSongBrowseCount {
		rows := &songRows{tracks: tracks}
		list := a.trackRows(p, func() *songRows { return rows }, options)
		list.Viewport = core.ListViewportParent
		return list
	}
	key := songListKey{route: a.route.GetUntracked(), section: options.section}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		b := a.newSongBrowser(cx, key, func() []music.Track { return tracks })
		list := a.trackRows(p, b.rows.Get, options)
		list.Ref = b.listRef
		list.Empty = a.emptyNote(p, i18n.T("No songs found"), i18n.T("Try another search."))
		list.Viewport = core.ListViewportParent
		v := songIndexViewportKey.Use(cx)
		b.registerIndex(cx, v, true)
		return core.View{Children: []core.Node{b.controls(p, v, true), list}}
	})
}

func (a *app) trackRows(p palette, rows func() *songRows, options songListOptions) core.List {
	tracks := func() []music.Track { return rows().tracks }
	return core.List{
		Count: func() int { return len(tracks()) }, EstimatedSize: a.trackRowHeight(),
		Key: func(i int) any {
			tr := tracks()[i]
			return [2]string{tr.Source, tr.ID}
		},
		Row: func(cx *core.Scope, row core.ListRow) core.Node {
			originalIndex := func(i int) int { return rows().originalIndex(i) }
			if a.phoneLayout(cx) {
				return a.phoneTrackCell(cx, p, tracks, row, options.playlist, originalIndex)
			}
			return core.Dynamic(func(*core.Scope) core.Node {
				list, i := tracks(), row.Index()
				if i < 0 || i >= len(list) {
					return core.Group{}
				}
				r := a.trackRow(p, list, i, options.covers, options.album, false, false)
				return ui.ContextMenu{Trigger: r, Children: a.trackMenu(list[i], options.playlist, originalIndex(i))}
			})
		},
	}
}

func (b songBrowser) registerIndex(cx *core.Scope, v *songIndexViewport, sticky bool) {
	if v != nil {
		v.add(cx, &songIndexTarget{list: b.listRef, jumps: func() []songJump { return b.rows.Get().jumps },
			jump: func(i int) { b.jump(i, sticky) }})
	}
}

func (b songBrowser) jump(i int, sticky bool) {
	if sticky {
		frame, _ := b.controlsRef.Frame()
		b.listRef.ScrollToIndexAt(i, 0, frame.Size.Height, false)
	} else {
		b.listRef.ScrollToIndex(i, false)
	}
}

func (b songBrowser) controls(p palette, v *songIndexViewport, sticky bool) core.Node {
	ref := new(core.Ref)
	setQuery := func(q string) {
		if b.query.GetUntracked() == q {
			return
		}
		b.query.Set(q)
		if v != nil {
			v.reset()
		}
		b.jump(0, sticky)
	}
	label := i18n.T("Filter songs")
	style := core.Style{Padding: core.Symmetric(6, 0)}
	if sticky {
		style.Position, style.Top = core.Sticky, core.Pt(0)
	}
	fill := blend(p.bg, p.text, .055)
	if p.hasBackdrop() {
		fill = p.surface
	}
	return core.View{Ref: b.controlsRef, TestID: "song-list-controls", Style: style, PointerEvents: core.PointerEventsBoxNone, Children: []core.Node{
		core.View{TestID: "song-list-search-box", OnPress: func(core.PressEvent) { ref.Focus() },
			Style: core.Style{
				Width: core.Pct(100), MaxWidth: core.Pt(360), Height: core.Pt(36), Direction: core.Row, AlignItems: core.AlignCenter,
				Gap: 8, Padding: core.Symmetric(0, 10), CornerRadius: 9, Background: fill, BackdropFilters: p.frostFilters(14),
				BorderWidth: 1, BorderColor: p.hairline, FocusWithin: &core.Style{BorderColor: p.accent},
			},
			Children: []core.Node{
				icon(lucideSearch, 15, p.muted),
				core.Input{Ref: ref, TestID: "song-list-search", Label: label, Placeholder: i18n.T("Name, pinyin or initials"), NoAutoCorrect: true,
					Value: b.query.Get, OnChange: setQuery,
					Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), Height: core.Pt(30), FontSize: 13,
						Background: core.Transparent, Color: p.text, PlaceholderColor: p.faint, BorderWidth: 0, OutlineWidth: 0}},
				core.Show{When: func() bool { return b.query.Get() != "" }, Then: func(*core.Scope) core.Node {
					return base.Button{TestID: "song-list-search-clear", Label: i18n.T("Clear Search"), NoFocus: true,
						OnPress:  func(core.PressEvent) { setQuery(""); ref.Focus() },
						Style:    core.Style{Width: core.Pt(24), Height: core.Pt(28), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
						Children: []core.Node{icon(lucideX, 14, p.muted)}}
				}},
			}},
	}}
}
