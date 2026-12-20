package app

import (
	"cmp"
	"encoding/json"
	"slices"
	"strconv"
	"time"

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

type songSort string

const (
	songSortOriginal   songSort = "original"
	songSortAdded      songSort = "added"
	songSortManual     songSort = "manual"
	songSortPinyin     songSort = "pinyin"
	songSortPinyinDesc songSort = "pinyin-desc"
)

func normalizeSongSort(sort songSort) songSort {
	if sort == songSortManual {
		return songSortOriginal
	}
	return sort
}

func isPinyinSongSort(sort songSort) bool {
	return sort == songSortPinyin || sort == songSortPinyinDesc
}

type songListOptions struct {
	covers, album   bool
	compact         bool
	doublePressPlay bool
	playlist        string
	section         int
	defaultSort     songSort
	originalLabel   string
	recentlyAdded   bool
	originalOrder   bool
	newestFirst     bool
}

const doublePressPlayWindow = 450 * time.Millisecond

func (a *app) shouldPlayTrackOnPress(tr music.Track, e core.PressEvent, doublePress bool) bool {
	if !doublePress {
		return true
	}
	key := historyKey(tr)
	now := time.Now()
	if e.Clicks >= 2 {
		a.lastTrackTapKey = [2]string{}
		a.lastTrackTapTime = time.Time{}
		return e.Clicks%2 == 0
	}
	if a.lastTrackTapKey == key && !a.lastTrackTapTime.IsZero() && now.Sub(a.lastTrackTapTime) <= doublePressPlayWindow {
		a.lastTrackTapKey = [2]string{}
		a.lastTrackTapTime = time.Time{}
		return true
	}
	a.lastTrackTapKey = key
	a.lastTrackTapTime = now
	return false
}

func (o songListOptions) sortOptions() []songSort {
	first := normalizeSongSort(o.defaultSort)
	if first == "" {
		first = songSortOriginal
	}
	options := []songSort{first}
	if o.recentlyAdded && first != songSortAdded {
		options = append(options, songSortAdded)
	}
	if o.originalOrder && first != songSortOriginal {
		options = append(options, songSortOriginal)
	}
	return append(options, songSortPinyin, songSortPinyinDesc)
}

func (o songListOptions) sortLabel(sort songSort) string {
	switch normalizeSongSort(sort) {
	case songSortAdded:
		return i18n.T("Recently Added")
	case songSortPinyin:
		return i18n.T("Pinyin (A–Z)")
	case songSortPinyinDesc:
		return i18n.T("Pinyin (Z–A)")
	default:
		if o.originalLabel != "" {
			return o.originalLabel
		}
		return i18n.T("Source Order")
	}
}

func (k songListKey) preferenceKey() string {
	// Search queries have separate filter text and share one sort preference.
	key, _ := json.Marshal([]string{k.src, strconv.Itoa(int(k.page)), k.id, string(k.kind), strconv.Itoa(k.section)})
	return string(key)
}

func (a *app) songKey(r route, options songListOptions) songListKey {
	if r.src == "" {
		r.src = a.source().Info().ID
	}
	if options.playlist != "" {
		r = route{src: r.src, page: pagePlaylist, id: options.playlist}
	}
	return songListKey{route: r, section: options.section}
}

func (a *app) chosenSongSort(key string, options songListOptions) songSort {
	modes := options.sortOptions()
	if sort := normalizeSongSort(a.set.SongSorts[key]); slices.Contains(modes, sort) {
		return sort
	}
	return modes[0]
}

func (a *app) saveSongSort(key string, sort songSort) {
	if a.set.SongSorts == nil {
		a.set.SongSorts = make(map[string]songSort)
	}
	a.set.SongSorts[key] = normalizeSongSort(sort)
	a.set.save()
}

func (a *app) playlistSongs(pl *music.Playlist) songListOptions {
	options := songListOptions{covers: true, album: true, playlist: pl.ID}
	if a.source() == a.local {
		options.recentlyAdded = true
		options.originalOrder = true
		options.defaultSort = songSortOriginal
		if pl.DefaultRecentlyAdded {
			options.defaultSort = songSortAdded
		}
	}
	return options
}

func (a *app) canMovePlaylistSongs(id string) bool {
	d := a.playlists[id]
	if !a.can("movePlaylistTrack") || !a.canEditPlaylistTracks(id) || d == nil || d.playlist == nil {
		return false
	}
	options := a.playlistSongs(d.playlist)
	key := a.songKey(a.route.GetUntracked(), options).preferenceKey()
	return a.chosenSongSort(key, options) == songSortOriginal
}

func (a *app) visibleSongTracks(tracks []music.Track, options songListOptions) func() []music.Track {
	key := a.songKey(a.route.GetUntracked(), options)
	return func() []music.Track {
		if options.compact {
			return tracks
		}
		query := ""
		if filter := a.songQueries[key]; filter != nil {
			query = filter.GetUntracked()
		}
		data := songListData{tracks: tracks}
		return data.project(query, a.chosenSongSort(key.preferenceKey(), options), options.newestFirst).tracks
	}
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
	tracks          []music.Track
	search          []music.SongSearch
	titles          []music.SongTitle
	pinyinOrder     []int
	pinyinDescOrder []int
	addedOrder      []int
}

func (d *songListData) ensureTitles() {
	if d.titles == nil {
		d.titles = make([]music.SongTitle, len(d.tracks))
		for i, track := range d.tracks {
			d.titles[i] = music.PinyinTitle(track.Name)
		}
	}
}

func (d *songListData) order(sort songSort, newestFirst bool) []int {
	switch normalizeSongSort(sort) {
	case songSortPinyin:
		if d.pinyinOrder == nil {
			d.ensureTitles()
			d.pinyinOrder = make([]int, len(d.tracks))
			for i := range d.tracks {
				d.pinyinOrder[i] = i
			}
			slices.SortStableFunc(d.pinyinOrder, func(a, b int) int { return d.titles[a].Compare(d.titles[b]) })
		}
		return d.pinyinOrder
	case songSortPinyinDesc:
		if d.pinyinDescOrder == nil {
			d.ensureTitles()
			d.pinyinDescOrder = make([]int, len(d.tracks))
			for i := range d.tracks {
				d.pinyinDescOrder[i] = i
			}
			slices.SortStableFunc(d.pinyinDescOrder, func(a, b int) int { return d.titles[a].CompareDesc(d.titles[b]) })
		}
		return d.pinyinDescOrder
	case songSortAdded:
		if !newestFirst {
			if d.addedOrder == nil {
				d.addedOrder = make([]int, len(d.tracks))
				for i := range d.tracks {
					d.addedOrder[i] = i
				}
				slices.SortStableFunc(d.addedOrder, func(a, b int) int {
					return cmp.Compare(max(0, d.tracks[b].AddedAt), max(0, d.tracks[a].AddedAt))
				})
			}
			return d.addedOrder
		}
		return nil
	default:
		return nil
	}
}

func (d *songListData) project(text string, sort songSort, newestFirst bool) *songRows {
	order := d.order(sort, newestFirst)
	query := music.NewSongQuery(text)
	if order == nil && query.Empty() {
		return &songRows{tracks: d.tracks}
	}
	if !query.Empty() && d.search == nil {
		d.search = make([]music.SongSearch, len(d.tracks))
		for i, track := range d.tracks {
			d.search[i] = track.SongSearch()
		}
	}
	rows := &songRows{
		tracks:   make([]music.Track, 0, len(d.tracks)),
		original: make([]int, 0, len(d.tracks)),
	}
	for i := range d.tracks {
		if order != nil {
			i = order[i]
		}
		if query.Empty() || query.Matches(d.search[i]) {
			rows.tracks = append(rows.tracks, d.tracks[i])
			rows.original = append(rows.original, i)
		}
	}
	if isPinyinSongSort(normalizeSongSort(sort)) && len(d.tracks) >= minSongBrowseCount {
		rows.jumps = songJumps(len(rows.tracks), func(i int) string { return d.titles[rows.original[i]].Letter })
	}
	return rows
}

type songBrowser struct {
	query       *core.Signal[string]
	sort        *core.Signal[songSort]
	saveSort    func(songSort)
	rows        *core.Memo[*songRows]
	listRef     *core.Ref
	controlsRef *core.Ref
}

func (a *app) newSongBrowser(cx *core.Scope, key songListKey, tracks func() []music.Track, options songListOptions) songBrowser {
	if a.songQueries == nil {
		a.songQueries = map[songListKey]*core.Signal[string]{}
	}
	query := a.songQueries[key]
	if query == nil {
		query = core.NewSignal(a.cx, "")
		a.songQueries[key] = query
	}
	preference := key.preferenceKey()
	sort := core.NewSignal(cx, a.chosenSongSort(preference, options))
	data := core.NewMemo(cx, func() *songListData { return &songListData{tracks: tracks()} })
	return songBrowser{query: query, sort: sort, saveSort: func(sort songSort) { a.saveSongSort(preference, sort) },
		listRef: new(core.Ref), controlsRef: new(core.Ref),
		rows: core.NewMemo(cx, func() *songRows { return data.Get().project(query.Get(), sort.Get(), options.newestFirst) })}
}

func songBrowsePreview(pageID string) bool {
	return pageID == "" || pageID == "daily" || pageID == "discover"
}

func (a *app) trackList(p palette, tracks []music.Track, options songListOptions) core.Node {
	if len(tracks) == 0 {
		return core.Group{}
	}
	if options.compact {
		rows := &songRows{tracks: tracks}
		list := a.trackRows(p, func() *songRows { return rows }, options)
		list.Viewport = core.ListViewportParent
		return list
	}
	key := a.songKey(a.route.GetUntracked(), options)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		b := a.newSongBrowser(cx, key, func() []music.Track { return tracks }, options)
		list := a.trackRows(p, b.rows.Get, options)
		list.Ref = b.listRef
		list.Empty = a.emptyNote(p, i18n.T("No songs found"), i18n.T("Try another search."))
		list.Viewport = core.ListViewportParent
		v := songIndexViewportKey.Use(cx)
		b.registerIndex(cx, v, true)
		return core.View{Children: []core.Node{b.controls(p, v, true, options), list}}
	})
}

func (a *app) trackRows(p palette, rows func() *songRows, options songListOptions) core.List {
	tracks := func() []music.Track { return rows().tracks }
	return core.List{
		Count: func() int { return len(tracks()) }, EstimatedSize: a.trackRowHeight(),
		Key: func(i int) any {
			tr := tracks()[i]
			return [3]string{tr.Source, tr.ID, tr.PlaylistEntryID}
		},
		Row: func(cx *core.Scope, row core.ListRow) core.Node {
			originalIndex := func(i int) int { return rows().originalIndex(i) }
			if a.phoneLayout(cx) {
				return a.phoneTrackCell(cx, p, tracks, row, options.playlist, originalIndex, options.doublePressPlay)
			}
			return core.Dynamic(func(cx *core.Scope) core.Node {
				list, i := tracks(), row.Index()
				if i < 0 || i >= len(list) {
					return core.Group{}
				}
				r := a.trackRow(cx, p, list, i, options.covers, options.album, false, options.doublePressPlay)
				return ui.ContextMenu{Trigger: r, Children: a.liveTrackMenu(list[i], options.playlist, originalIndex(i))}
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

func (b songBrowser) controls(p palette, v *songIndexViewport, sticky bool, options songListOptions) core.Node {
	ref := new(core.Ref)
	resetList := func() {
		if v != nil {
			v.reset()
		}
		b.jump(0, sticky)
	}
	setQuery := func(q string) {
		if b.query.GetUntracked() != q {
			b.query.Set(q)
			resetList()
		}
	}
	choices := options.sortOptions()
	items := make([]base.SelectItem, len(choices))
	for i, sort := range choices {
		items[i] = base.SelectItem{Value: string(sort), Title: options.sortLabel(sort)}
	}
	title := func() string { return options.sortLabel(b.sort.Get()) }
	style := core.Style{Width: core.Pct(100), MaxWidth: core.Pt(500), Padding: core.Symmetric(6, 0),
		Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}
	if sticky {
		style.Position, style.Top = core.Sticky, core.Pt(0)
	}
	return core.View{Ref: b.controlsRef, TestID: "song-list-controls", Style: style, PointerEvents: core.PointerEventsBoxNone, Children: []core.Node{
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
			musicSearchField{p: p, testID: "song-list-search-box", clearID: "song-list-search-clear",
				onClear: func() { setQuery(""); ref.Focus() },
				input: core.Input{Ref: ref, TestID: "song-list-search", Label: i18n.T("Filter songs"), Placeholder: i18n.T("Name, pinyin or initials"),
					Value: b.query.Get, OnChange: setQuery}},
		}},
		anchoredSelect{
			TestID: "song-list-sort", LabelFunc: func() string { return i18n.T("Sort") + " · " + title() },
			Align: core.AlignEnd,
			Items: func() []base.SelectItem { return items },
			Value: func() *string {
				v := string(b.sort.Get())
				return &v
			},
			OnChange: func(v *string) {
				if v == nil {
					return
				}
				sort := normalizeSongSort(songSort(*v))
				if slices.Contains(choices, sort) && b.sort.GetUntracked() != sort {
					b.saveSort(sort)
					b.sort.Set(sort)
					resetList()
				}
			},
			RootStyle: core.Style{FlexShrink: core.NoShrink},
			Style: core.Style{Height: core.Pt(36), JustifyContent: core.JustifyCenter,
				BorderWidth: 1, BorderColor: p.hairline, CornerRadius: 9, Background: p.sidebar,
				Hover: &core.Style{Background: p.press}, FocusVisible: &core.Style{OutlineWidth: 3, OutlineColor: ui.Alpha(p.accent, .25)}},
			Trigger: core.View{Style: core.Style{FlexGrow: 1, Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 9), Gap: 6}, Children: []core.Node{
				core.Text{TestID: "song-list-sort-label", ContentFunc: title,
					Style: core.Style{FontSize: 13, FontWeight: core.FontWeightMedium, Color: p.text}},
				icon(lucideChevronDown, 11, p.muted),
			}},
			PopupStyle: dropdownPopupStyle(p).Merge(core.Style{MinWidth: core.Pt(150)}),
			ListStyle:  core.Style{MaxHeight: core.Pt(240)},
			ItemStyle: core.Style{MinHeight: core.Pt(40), JustifyContent: core.JustifyCenter, Padding: core.Symmetric(4, 8), CornerRadius: 6,
				Focus: &core.Style{Background: p.accent, Color: p.onAccent}, Color: p.text},
			RenderItem: func(e base.SelectEntry) core.Node {
				sort := choices[e.Index]
				return core.View{TestID: "song-list-sort-" + string(sort),
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7}, Children: []core.Node{
						core.View{Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), FlexShrink: core.NoShrink}, Children: []core.Node{
							core.Show{When: func() bool { return b.sort.Get() == sort }, Then: func(*core.Scope) core.Node {
								return core.Icon{SVG: lucideCheck, Style: core.Style{Width: core.Pt(12), Height: core.Pt(12)}}
							}},
						}},
						core.Text{Content: e.Title, MaxLines: 1, Style: core.Style{FontSize: 13}},
					}}
			},
		},
	}}
}
