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

type songListPrefs struct {
	query  string
	pinyin bool
}

type songListOptions struct {
	covers, album bool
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
}

func (d *songListData) project(prefs songListPrefs) *songRows {
	tracks := d.tracks
	query := music.NewSongQuery(prefs.query)
	if query.Empty() && !prefs.pinyin {
		return &songRows{tracks: tracks}
	}
	var keys []music.SongSearch
	if !query.Empty() {
		if d.search == nil {
			d.search = make([]music.SongSearch, len(tracks))
			for i := range tracks {
				d.search[i] = tracks[i].SongSearch()
			}
		}
		keys = d.search
	}
	indices := make([]int, 0, len(tracks))
	for i := range tracks {
		if keys == nil || query.Matches(keys[i]) {
			indices = append(indices, i)
		}
	}
	rows := &songRows{tracks: make([]music.Track, len(indices)), original: indices}
	if prefs.pinyin {
		if d.titles == nil {
			d.titles = make([]music.SongTitle, len(tracks))
			for i := range tracks {
				d.titles[i] = music.PinyinTitle(tracks[i].Name)
			}
		}
		slices.SortStableFunc(indices, func(a, b int) int { return d.titles[a].Compare(d.titles[b]) })
		rows.jumps = songJumps(len(indices), func(i int) string { return d.titles[indices[i]].Letter })
	}
	for i, original := range indices {
		rows.tracks[i] = tracks[original]
	}
	return rows
}

type songBrowser struct {
	prefs       *core.Signal[songListPrefs]
	rows        *core.Memo[*songRows]
	listRef     *core.Ref
	controlsRef *core.Ref
}

func (a *app) newSongBrowser(cx *core.Scope, key songListKey, tracks func() []music.Track) songBrowser {
	if a.songLists == nil {
		a.songLists = map[songListKey]*core.Signal[songListPrefs]{}
	}
	prefs := a.songLists[key]
	if prefs == nil {
		prefs = core.NewSignal(a.cx, songListPrefs{})
		a.songLists[key] = prefs
	}
	data := core.NewMemo(cx, func() *songListData { return &songListData{tracks: tracks()} })
	return songBrowser{prefs: prefs, listRef: new(core.Ref), controlsRef: new(core.Ref),
		rows: core.NewMemo(cx, func() *songRows { return data.Get().project(prefs.Get()) })}
}

func (a *app) trackList(p palette, tracks []music.Track, options songListOptions) core.Node {
	if len(tracks) == 0 {
		return core.Group{}
	}
	key := songListKey{route: a.route.GetUntracked(), section: options.section}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		b := a.newSongBrowser(cx, key, func() []music.Track { return tracks })
		list := a.trackRows(p, b.rows.Get, options)
		list.Ref = b.listRef
		list.Empty = a.emptyNote(p, i18n.T("No songs found"), i18n.T("Try another search."))
		list.Viewport = core.ListViewportParent
		return core.View{Children: []core.Node{b.controls(p, true), list}}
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

func (b songBrowser) controls(p palette, sticky bool) core.Node {
	ref := new(core.Ref)
	jump := func(i int) {
		if sticky {
			jumpToSong(b.listRef, b.controlsRef, i)
		} else {
			b.listRef.ScrollToIndex(i, false)
		}
	}
	setQuery := func(q string) {
		prefs := b.prefs.GetUntracked()
		if prefs.query != q {
			prefs.query = q
			b.prefs.Set(prefs)
			jump(0)
		}
	}
	label := i18n.T("Filter songs")
	style := core.Style{Gap: 4, Padding: core.Symmetric(6, 0)}
	if sticky {
		style.Position, style.Top, style.Background = core.Sticky, core.Pt(0), p.sidebar
	}
	return core.View{Ref: b.controlsRef, TestID: "song-list-controls", Style: style, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), Height: core.Pt(36),
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: core.Symmetric(0, 8), CornerRadius: 8,
				Background: p.hover, BorderWidth: 1, BorderColor: p.hairline}, Children: []core.Node{
				icon(lucideSearch, 15, p.muted),
				core.Input{Ref: ref, TestID: "song-list-search", Label: label, Placeholder: i18n.T("Name, pinyin or initials"), NoAutoCorrect: true,
					Value: func() string { return b.prefs.Get().query }, OnChange: setQuery,
					Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), Height: core.Pt(30), FontSize: 13,
						Color: p.text, PlaceholderColor: p.faint, BorderWidth: 0, OutlineWidth: 0}},
				core.Show{When: func() bool { return b.prefs.Get().query != "" }, Then: func(*core.Scope) core.Node {
					return base.Button{TestID: "song-list-search-clear", Label: i18n.T("Clear Search"), NoFocus: true,
						OnPress:  func(core.PressEvent) { setQuery(""); ref.Focus() },
						Style:    core.Style{Width: core.Pt(24), Height: core.Pt(28), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
						Children: []core.Node{icon(lucideX, 14, p.muted)}}
				}},
			}},
			base.Button{TestID: "song-list-pinyin", Label: i18n.T("Pinyin (A–Z)"), Selected: func() bool { return b.prefs.Get().pinyin },
				OnPress: func(core.PressEvent) {
					prefs := b.prefs.GetUntracked()
					prefs.pinyin = !prefs.pinyin
					b.prefs.Set(prefs)
					jump(0)
				},
				Style: core.Style{Height: core.Pt(36), Padding: core.Symmetric(0, 10), JustifyContent: core.JustifyCenter,
					CornerRadius: 8, BorderWidth: 1, BorderColor: p.hairline},
				StyleFunc: func() core.Style {
					if b.prefs.Get().pinyin {
						return core.Style{Background: p.accent.Faded(.14), BorderColor: p.accent.Faded(.48), Color: p.accent}
					}
					return core.Style{Background: p.hover, Color: p.text}
				},
				Children: []core.Node{core.Text{Content: i18n.T("Pinyin (A–Z)"), MaxLines: 1, Style: core.Style{FontSize: 13}}}},
		}},
		core.Dynamic(func(*core.Scope) core.Node {
			return songIndex(p, b.rows.Get().jumps, jump)
		}),
	}}
}

func jumpToSong(list, index *core.Ref, i int) {
	frame, _ := index.Frame()
	list.ScrollToIndexAt(i, 0, frame.Size.Height, false)
}

func songIndex(p palette, jumps []songJump, jump func(int)) core.Node {
	if len(jumps) == 0 {
		return core.Group{}
	}
	letters := make([]core.Node, 0, len(jumps))
	for _, to := range jumps {
		letters = append(letters, base.Button{TestID: "song-index-" + to.letter, Label: i18n.Tf("Jump to %s", to.letter),
			OnPress: func(core.PressEvent) { jump(to.index) },
			Style: core.Style{Width: core.Pt(34), Height: core.Pt(34), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				CornerRadius: 7, Hover: &core.Style{Background: p.hover}, Active: &core.Style{Background: p.press}},
			Children: []core.Node{text(to.letter, 13, core.FontWeightMedium, p.accent)}})
	}
	return core.View{TestID: "song-index", Style: core.Style{Direction: core.Row, Wrap: core.Wrap}, Children: letters}
}
