package app

import (
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/local"
	"github.com/HengWh/woodwind-music/internal/player"
)

// settingsRowDef is a row of the settings: what it is, what it means, and
// the control that sets it.
type settingsRowDef struct {
	label, sub string
	// icon leads the row, for a folder.
	icon *core.SVG
	// small sets the row's name in the smaller type, as a path's.
	small   bool
	control func(p palette) core.Node
}

// settingsBlockDef is a rich block inside a settings card (such as a plugin's
// MyGo-style configuration section), searchable by searchText.
type settingsBlockDef struct {
	searchText string
	render     func(p palette) core.Node
}

// settingsGroupDef is related rows or blocks under a title.
type settingsGroupDef struct {
	title  string
	rows   []settingsRowDef
	blocks []settingsBlockDef
}

// settingsCatDef is a page of the settings, in the sidebar.
type settingsCatDef struct {
	id, label    string
	icon         *core.SVG
	badge        string
	headerAction func(p palette) core.Node
	groups       []settingsGroupDef
}

// qualityLevels are what can be asked of sources, by what they sound like.
var qualityLevels = []struct{ level, label string }{
	{"standard", i18n.N("Standard")},
	{"high", i18n.N("High")},
	{"lossless", i18n.N("Lossless")},
}

// cacheSizes are the sizes the song cache may take, in megabytes.
var cacheSizes = []int{0, 1024, 2048, 5120, 10240}

const desktopSettingsSearchScrollKey = "settings-desktop:search"

func (a *app) settingsDialog(*core.Scope) core.Node {
	return base.Dialog{
		TestID: "settings-dialog", LabelFunc: func() string { return i18n.T("Settings") },
		DefaultOpen: true,
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				a.closeSettings()
			}
		},
		NoCloseOnBackdropPress: true,
		BackdropStyle:          core.Style{Background: core.RGB(0x000000).Faded(0.48)},
		LayerStyle:             core.Style{Padding: core.Edges{Top: 40, Right: 24, Bottom: 24, Left: 24}},
		PopupStyle: core.Style{
			Width: core.Pct(100), Height: core.Pct(100), MaxWidth: core.Pt(880), MaxHeight: core.Pt(680),
			CornerRadius: 16, Overflow: core.Hidden,
		},
		Children: []core.Node{core.Func(a.settingsView), a.pluginDialogs()},
	}
}

func (a *app) fullscreenSettings() core.Node {
	return core.Show{When: func() bool { a.rev.Get(); return a.settingsInMain }, Then: func(cx *core.Scope) core.Node {
		return core.View{TestID: "settings-in-main", Style: core.Style{Position: core.Absolute,
			Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0), ZIndex: 20},
			Children: []core.Node{a.settingsView(cx)},
		}
	}}
}

// settingsView renders the shared settings content inside its presentation.
func (a *app) settingsView(cx *core.Scope) core.Node {
	if a.cacheUsed < 0 {
		a.measureCache()
	}
	cx.OnKey("mod+w", a.closeSettings)
	cx.OnKey("mod+f", func() { a.settingsRef.Focus() })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		a.rev.Get()
		if a.themeRev != nil {
			a.themeRev.Get()
		}
		p := a.palette(cx)
		return a.settingsLayout(cx, p, a.settingsCategories(p))
	})
}

func (a *app) settingsLayout(cx *core.Scope, p palette, cats []settingsCatDef) core.Node {
	if a.settingsInMain && a.phoneLayout(cx) {
		return a.phoneSettings(cx, p, cats)
	}
	const headerHeight = 48
	if a.settingsPage == "" {
		a.settingsPage = cats[0].id
	}
	current := cats[0]
	for _, c := range cats {
		if c.id == a.settingsPage {
			current = c
		}
	}
	side := core.View{Style: core.Style{Width: core.Pt(200), FlexShrink: core.NoShrink, Background: p.sidebar, Direction: core.Column,
		Padding: core.Edges{Top: headerHeight + 4, Right: 12, Bottom: 14, Left: 12}, Gap: 2},
		Children: []core.Node{
			a.settingsSearchField(p),
			core.Dynamic(func(cx *core.Scope) core.Node {
				a.settingsQueryRev.Get()
				p := a.palette(cx)
				query := strings.ToLower(strings.TrimSpace(a.settingsQuery))
				var rows []core.Node
				for _, c := range cats {
					rows = append(rows, a.settingsNavItem(p, c, query == "" && c.id == current.id))
				}
				return core.View{Style: core.Style{Direction: core.Column, Gap: 2}, Children: rows}
			}),
		}}

	main := core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(0), MinHeight: core.Pt(0), Direction: core.Column, Background: p.bg},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			a.settingsQueryRev.Get()
			p := a.palette(cx)
			query := strings.ToLower(strings.TrimSpace(a.settingsQuery))
			var page []core.Node
			switch {
			case query != "":
				page = append(page, a.settingsResults(p, cats, query)...)
			default:
				for _, g := range current.groups {
					if len(g.rows) > 0 || len(g.blocks) > 0 {
						page = append(page, a.settingsGroupCard(p, g))
					}
				}
			}
			if len(page) == 0 {
				page = append(page, core.View{Style: core.Style{Padding: core.Edges{Top: 4, Right: 4, Bottom: 4, Left: 4}}, Children: []core.Node{
					text(i18n.T("No settings found"), 13.5, core.FontWeightNormal, p.muted)}})
			}
			title := current.label
			if query != "" {
				title = i18n.T("Search Results")
			}
			headerChildren := []core.Node{
				core.Text{Content: title, MaxLines: 1, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: 15, FontWeight: core.FontWeightBold, Color: p.text}},
			}
			if query == "" && current.headerAction != nil {
				headerChildren = append(headerChildren, current.headerAction(p))
			}
			headerChildren = append(headerChildren, base.Button{
				Label: i18n.T("Close"), TestID: "settings-close", OnPress: func(core.PressEvent) { a.closeSettings() },
				Style: core.Style{Width: core.Pt(32), Height: core.Pt(32), FlexShrink: core.NoShrink, CornerRadius: 8,
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					Hover: &core.Style{Background: p.hover}, Active: &core.Style{Background: p.press}},
				Children: []core.Node{icon(lucideX, 17, p.muted)},
			})
			scrollKey := "settings-desktop:" + current.id
			if query != "" {
				scrollKey = desktopSettingsSearchScrollKey
			}
			offset := a.scroll[scrollKey]
			under := core.NewSignal(cx, offset > 6)
			return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinHeight: core.Pt(0), Direction: core.Column}, Children: []core.Node{
				core.Scroll{TestID: "settings-content", ContentOffset: core.Point{Y: offset},
					Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinHeight: core.Pt(0)},
					OnScroll: func(e core.ScrollEvent) {
						a.scroll[scrollKey] = e.Offset.Y
						under.Set(e.Offset.Y > 6)
					}, Children: []core.Node{
						core.View{Style: core.Style{Direction: core.Column, Padding: core.Edges{Top: headerHeight + 6, Right: 28, Bottom: 32, Left: 28}, Gap: 8},
							Children: page},
					}},
				core.View{StyleFunc: func() core.Style {
					s := core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Height: core.Pt(headerHeight),
						Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
						Padding: core.Edges{Left: 28, Right: 12}, Background: p.bg}
					if under.Get() {
						s.Borders, s.BorderColor = core.Edges{Bottom: 1}, p.hairline
					}
					return s
				}, Children: headerChildren},
			}}
		})}}
	divider := core.View{Style: core.Style{Width: core.Pt(1), FlexShrink: core.NoShrink, Background: p.hairline}}
	return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Direction: core.Row,
		Background: p.bg, Color: p.text}, Children: []core.Node{side, divider, main}}
}

// settingsSearchField finds rows across every page.
func (a *app) settingsSearchField(p palette) core.Node {
	return core.View{Style: core.Style{Height: core.Pt(30), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6,
		Padding: core.Symmetric(0, 8), CornerRadius: 8, Background: p.hover, BorderWidth: 1, BorderColor: p.hairline,
		Margin: core.Edges{Bottom: 10}, FocusWithin: &core.Style{Background: p.bg, BorderColor: p.accent,
			OutlineWidth: 3, OutlineColor: ui.Alpha(p.accent, 0.25)}}, OnPress: func(core.PressEvent) { a.settingsRef.Focus() }, Children: []core.Node{
		icon(lucideSearch, 13, p.muted),
		core.Input{Ref: a.settingsRef, TestID: "settings-search", Value: func() string { return a.settingsQuery },
			OnChange: func(v string) {
				a.settingsQuery = v
				delete(a.scroll, desktopSettingsSearchScrollKey)
				// Only the pages follow the query: the field keeps the
				// focus while it types.
				a.settingsQueryRev.Update(func(n int) int { return n + 1 })
			},
			Placeholder: i18n.T("Search"), Label: i18n.T("Search Settings"), Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0),
				Height: core.Pt(26), Background: core.Color(0), Color: p.text, PlaceholderColor: p.faint, FontSize: 13,
				BorderWidth: 0, OutlineWidth: 0}},
	}}
}

func (a *app) settingsNavItem(p palette, c settingsCatDef, selected bool) core.Node {
	bg := core.Color(0)
	fg := p.muted
	style := core.Style{Height: core.Pt(32), Padding: core.Symmetric(0, 9), Gap: 9, Direction: core.Row,
		AlignItems: core.AlignCenter, CornerRadius: 8}
	if selected {
		bg, fg = p.press, p.accent
		style.Background = bg
	} else {
		style.Hover = &core.Style{Background: p.hover}
	}
	children := []core.Node{
		icon(c.icon, 15, fg),
		core.Text{Content: c.label, MaxLines: 1, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: 13, FontWeight: core.FontWeightMedium, Color: p.text}},
	}
	if c.badge != "" {
		children = append(children, settingsBadge(p, "settings-badge-"+c.id, c.badge))
	}
	return base.Button{Label: c.label, TestID: "settings-nav-" + c.id, OnPress: func(core.PressEvent) {
		a.settingsPage, a.settingsQuery = c.id, ""
		delete(a.scroll, "settings-desktop:"+c.id)
		a.bump()
	}, Selected: func() bool { return selected }, Style: style, Children: children}
}

func settingsBadge(p palette, testID, label string) core.Node {
	return core.View{Style: core.Style{MinWidth: core.Pt(18), Height: core.Pt(18), Padding: core.Symmetric(0, 6),
		CornerRadius: 9, Background: p.accent, FlexShrink: core.NoShrink, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		Children: []core.Node{core.Text{TestID: testID, Content: label, Style: core.Style{FontSize: 11, FontWeight: core.FontWeightSemibold, Color: p.onAccent}}}}
}

// settingsResults shows the rows a search finds, under their page's name.
func (a *app) settingsResults(p palette, cats []settingsCatDef, query string) []core.Node {
	var out []core.Node
	for _, c := range cats {
		all := settingsMatch(query, c.label)
		for _, g := range c.groups {
			var rows []settingsRowDef
			for _, r := range g.rows {
				if all || settingsMatch(query, r.label, r.sub) {
					rows = append(rows, r)
				}
			}
			var blocks []settingsBlockDef
			for _, b := range g.blocks {
				if all || settingsMatch(query, b.searchText) {
					blocks = append(blocks, b)
				}
			}
			if len(rows) == 0 && len(blocks) == 0 {
				continue
			}
			out = append(out, a.settingsGroupCard(p, settingsGroupDef{title: c.label, rows: rows, blocks: blocks}))
		}
	}
	return out
}

func settingsMatch(query string, texts ...string) bool {
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), query) {
			return true
		}
	}
	return false
}

// settingsGroupCard draws rows under a title, in the app's card.
func (a *app) settingsGroupCard(p palette, g settingsGroupDef) core.Node {
	var children []core.Node
	if g.title != "" {
		children = append(children, core.View{Style: core.Style{Margin: core.Edges{Top: 14, Right: 4, Bottom: 4, Left: 4}},
			Children: []core.Node{text(g.title, 12, core.FontWeightSemibold, p.muted)}})
	}
	var items []core.Node
	total := len(g.blocks) + len(g.rows)
	idx := 0
	for _, b := range g.blocks {
		item := core.View{Style: core.Style{Direction: core.Column}, Children: []core.Node{b.render(p)}}
		if idx < total-1 {
			item.Style.Borders = core.Edges{Bottom: 1}
			item.Style.BorderColor = p.hairline
		}
		items = append(items, item)
		idx++
	}
	for _, r := range g.rows {
		var children []core.Node
		if r.control != nil {
			children = append(children, r.control(p))
		}
		info := r.info(p)
		if r.icon != nil {
			info = core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Direction: core.Row,
				AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{icon(r.icon, 15, p.muted), info}}
		}
		// The control follows what the row says, at the card's end.
		children = append([]core.Node{info}, children...)
		row := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16,
			MinHeight: core.Pt(48), Padding: core.Symmetric(12, 16)}, Children: children}
		if a.settingsInMain && a.phoneLayout(a.cx) {
			row.Style.Direction = core.Column
			row.Style.AlignItems = core.AlignStretch
			row.Style.Gap = 8
			row.Style.Padding = core.Symmetric(10, 12)
			// Short choices and switches stay beside their labels. Compound
			// plugin controls and folder actions can use the whole next line.
			switch control := children[len(children)-1].(type) {
			case settingsSwitch:
				row.Style.Direction = core.Row
				row.Style.AlignItems = core.AlignCenter
			case settingsChoice[string]:
				control.Style = core.Style{Width: core.Pct(52), MaxWidth: core.Pt(190), FlexShrink: core.Shrink(1)}
				row.Children[len(row.Children)-1] = control
				row.Style.Direction = core.Row
				row.Style.AlignItems = core.AlignCenter
			case settingsChoice[int]:
				control.Style = core.Style{Width: core.Pct(52), MaxWidth: core.Pt(190), FlexShrink: core.Shrink(1)}
				row.Children[len(row.Children)-1] = control
				row.Style.Direction = core.Row
				row.Style.AlignItems = core.AlignCenter
			}
		}
		if idx < total-1 {
			row.Style.Borders = core.Edges{Bottom: 1}
			row.Style.BorderColor = p.hairline
		}
		items = append(items, row)
		idx++
	}
	cardStyle := core.Style{Direction: core.Column, Background: p.bg, CornerRadius: 12,
		BorderWidth: 1, BorderColor: p.hairline, Overflow: core.Hidden}
	if a.settingsInMain && a.phoneLayout(a.cx) {
		cardBg, cardBorder := phoneSettingsCardSurface(p)
		cardStyle.Background = cardBg
		cardStyle.BorderWidth = 0.75
		cardStyle.BorderColor = cardBorder
		cardStyle.CornerRadius = 16
		cardStyle.BackdropFilters = p.frostFilters(16)
	}
	children = append(children, core.View{Style: cardStyle, Children: items})
	return core.View{Style: core.Style{Direction: core.Column}, Children: children}
}

// info is what a row says: its name, and what it means.
func (r settingsRowDef) info(p palette) core.Node {
	label := text(r.label, 13.5, core.FontWeightMedium, p.text)
	if r.small {
		label = text(r.label, 12.5, core.FontWeightNormal, p.text)
	}
	children := []core.Node{label}
	if r.sub != "" {
		children = append(children, core.Text{Content: r.sub, Style: core.Style{FontSize: 12, Color: p.muted, LineHeightMultiple: 1.4}})
	}
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Direction: core.Column, Gap: 3},
		Children: children}
}

// settingsCategories are the pages of the settings.
func (a *app) settingsCategories(p palette) []settingsCatDef {
	general := settingsCatDef{id: "general", label: i18n.T("General"), icon: lucide.Settings(),
		groups: []settingsGroupDef{{rows: a.generalRows()}, a.themeSettingsGroup()}}

	playbackRows := []settingsRowDef{
		{label: i18n.T("Quality"), sub: i18n.T("What's asked of plugins that have a choice, from the next song on"),
			control: a.qualityControl},
		{label: i18n.T("Even Out Loudness"), sub: i18n.T("Use track or album loudness tags and limit gain to prevent clipping"),
			control: a.normalizeControl},
		{label: i18n.T("Crossfade"), sub: i18n.T("Overlap consecutive songs by up to 12 seconds"), control: a.crossfadeControl},
	}
	if !(a.settingsInMain && a.phoneLayout(a.cx)) {
		playbackRows = append(playbackRows, settingsRowDef{
			label:   i18n.T("Top Comments in Quiet Parts"),
			sub:     i18n.T("In intros, breaks and outros, a song's top comments show in place of the lyrics"),
			control: a.hotCommentsControl,
		})
	}
	playback := settingsCatDef{id: "playback", label: i18n.T("Playback"), icon: lucide.Volume2(),
		groups: []settingsGroupDef{{rows: playbackRows}, a.equalizerSettings()}}

	if a.supportsDesktopLyrics() && !(a.settingsInMain && a.phoneLayout(a.cx)) {
		playback.groups = append(playback.groups, settingsGroupDef{title: i18n.T("Desktop Lyrics"), rows: a.desktopLyricsRows()})
	}

	library := settingsCatDef{id: "library", label: i18n.T("Library"), icon: lucide.Folder(),
		groups: []settingsGroupDef{{rows: a.libraryRows()}}}

	cache := settingsCatDef{id: "cache", label: i18n.T("Cache"), icon: lucide.Database(),
		groups: []settingsGroupDef{{rows: a.cacheRows()}}}

	experiments := settingsCatDef{id: "experiments", label: i18n.T("Experiments"), icon: lucide.FlaskConical(),
		groups: []settingsGroupDef{{rows: []settingsRowDef{
			{label: i18n.T("Fog Backdrop"), sub: i18n.T("Now Playing's backdrop turns into drifting fog in the cover's colors. Uses a little more power."),
				control: a.fogControl},
		}}}}

	cats := []settingsCatDef{general, playback, library, a.pluginCategories(), cache}
	if !(a.settingsInMain && a.phoneLayout(a.cx)) {
		cats = append(cats, experiments)
	}
	return cats
}

// generalRows are the language, the appearance, and on macOS where the
// app's icon shows.
func (a *app) generalRows() []settingsRowDef {
	rows := []settingsRowDef{
		{label: i18n.T("Language"), control: a.languageControl},
		{label: i18n.T("Appearance"), control: a.appearanceControl},
	}
	if runtime.GOOS == "darwin" && a.cx.Env().OS() != core.OSAndroid && !(a.settingsInMain && a.phoneLayout(a.cx)) {
		rows = append(rows, settingsRowDef{label: i18n.T("App Icon"),
			sub:     i18n.T("Shown in the menu bar, it opens the window again after you close it"),
			control: a.appIconControl})
	}
	return rows
}

// libraryRows are the built-in source and the folders it reads.
func (a *app) libraryRows() []settingsRowDef {
	desc := i18n.T("Add the folders where your music lives")
	folders := a.local.Folders()
	if a.local.Scanning() {
		desc = i18n.T("Looking for music…")
	} else if len(folders) > 0 {
		desc = i18n.Tf("%d songs found", a.local.TrackCount())
	}
	rows := []settingsRowDef{{label: i18n.T("Local Files"), sub: i18n.T("Built-in") + " · " + desc,
		control: a.localFilesControl}}
	for _, f := range folders {
		path := f
		sub := ""
		if err := a.local.FolderError(path); err != nil {
			if errors.Is(err, local.ErrPermissionLost) {
				sub = i18n.T("Folder access lost. Remove and add it again.")
			} else {
				sub = err.Error()
			}
		}
		rows = append(rows, settingsRowDef{label: a.local.FolderLabel(path), sub: sub, icon: lucide.Folder(), small: true,
			control: func(p palette) core.Node {
				return a.settingsAction(p, i18n.T("Remove"), "settings-remove-folder", false, func() {
					a.removeFolder(path)
					a.bump()
				})
			}})
	}
	return rows
}

// cacheRows are the songs kept on disk, and clearing them.
func (a *app) cacheRows() []settingsRowDef {
	rows := []settingsRowDef{{label: i18n.T("Automatic Cache"), sub: i18n.T("Keep recently played songs; saved offline copies are never automatically removed"), control: func(p palette) core.Node {
		return settingsSwitch{palette: p, Touch: a.phoneLayout(a.cx), Label: i18n.T("Automatic Cache"), TestID: "settings-auto-cache", Checked: func() bool { return !a.set.CacheDisabled }, OnChange: func(v bool) {
			a.set.CacheDisabled = !v
			a.set.save()
			if a.disk != nil {
				go a.disk.Configure(int64(a.set.CacheMB)<<20, v)
			}
			a.bump()
		}}
	}},
		{label: i18n.T("Automatic Cache Limit"), control: a.cacheControl},
		{label: i18n.T("Downloaded Music"), sub: a.storedUsage(), control: func(p palette) core.Node {
			return a.settingsAction(p, i18n.T("Manage"), "settings-stored", false, func() {
				a.closeSettings()
				a.openStored()
			})
		}},
		{label: i18n.T("Clear Automatic Cache"), sub: i18n.T("Offline copies are kept"), control: a.clearCacheControl}}
	if a.cx.Env().OS() == core.OSAndroid {
		rows = append(rows, settingsRowDef{label: i18n.T("Allow Mobile Data"), sub: i18n.T("Otherwise new offline downloads wait for Wi-Fi"), control: func(p palette) core.Node {
			return settingsSwitch{palette: p, Touch: true, Label: i18n.T("Allow Mobile Data"), TestID: "settings-offline-mobile", Checked: func() bool { return a.set.OfflineMobile }, OnChange: func(v bool) {
				a.set.OfflineMobile = v
				a.set.save()
				a.configureOfflineNetwork()
				if a.disk != nil {
					go a.disk.ResumeWaiting()
				}
				a.bump()
			}}
		}})
	}
	return rows
}

func (a *app) storedUsage() string {
	if a.diskRev != nil {
		a.diskRev.Get()
	}
	if a.disk == nil {
		return a.diskErr
	}
	u := a.disk.Usage()
	return i18n.Tf("Cache %s · Offline %s · Total %s", bytesLabel(u.Automatic), bytesLabel(u.Pinned), bytesLabel(u.Total))
}

// cacheUsage says how much the cache takes, once measured.
func (a *app) cacheUsage() string {
	switch n := a.cacheUsed; {
	case n < 0:
		return i18n.T("Measuring the space used…")
	case n >= 1<<30:
		return i18n.Tf("%.1f GB used", float64(n)/(1<<30))
	default:
		return i18n.Tf("%d MB used", n>>20)
	}
}

// measureCache finds how much the cache takes, on a goroutine, for the
// settings to show.
func (a *app) measureCache() {
	if a.disk != nil {
		go func() { n := a.disk.Usage().Automatic; a.post(func() { a.cacheUsed = n; a.bump() }) }()
		return
	}
	a.cacheUsed = 0
}

// clearCache deletes the songs kept, and measures the cache again.
func (a *app) clearCache() {
	if a.disk != nil {
		a.storedWork(func() error { err := a.disk.ClearAutomatic(); a.post(a.measureCache); return err })
	}
}

func (a *app) languageControl(p palette) core.Node {
	options := []ui.Option[string]{{Value: i18n.System, Label: i18n.T("Follow System")}}
	for _, l := range i18n.Languages {
		options = append(options, ui.Option[string]{Value: l.Code, Label: l.Name})
	}
	return settingsChoice[string]{palette: p, Touch: a.settingsInMain && a.phoneLayout(a.cx), Options: options, Value: func() string {
		if a.set.Language == "" {
			return i18n.System
		}
		return a.set.Language
	}, OnChange: func(v string) {
		a.set.Language = v
		a.set.save()
		if v == i18n.System {
			a.cx.SetLocale("")
		} else {
			a.cx.SetLocale(v)
		}
		a.applyLanguage()
		a.reloadHome()
		a.menu(a.cx)
		a.bump()
	}, TestID: "settings-language", Label: i18n.T("Language"), Style: core.Style{Width: core.Pt(170)}}
}

func (a *app) appearanceControl(p palette) core.Node {
	if a.settingsInMain && a.phoneLayout(a.cx) {
		return settingsChoice[string]{palette: p, Touch: true, Label: i18n.T("Appearance"), TestID: "settings-appearance",
			Options: []ui.Option[string]{{Value: "system", Label: i18n.T("System")}, {Value: "light", Label: i18n.T("Light")}, {Value: "dark", Label: i18n.T("Dark")}},
			Value:   func() string { return a.set.Appearance }, OnChange: func(v string) {
				a.set.Appearance = v
				a.set.save()
				switch v {
				case "light":
					a.cx.SetAppearance(core.AppearanceLight)
				case "dark":
					a.cx.SetAppearance(core.AppearanceDark)
				default:
					a.cx.SetAppearance(core.AppearanceSystem)
				}
				a.notifyThemeChanged()
			}}
	}
	var buttons []core.Node
	width := core.Points(70)
	if i18n.Language() == i18n.Chinese {
		width = 78
	}
	for _, o := range []struct{ value, label string }{
		{"system", i18n.T("System")}, {"light", i18n.T("Light")}, {"dark", i18n.T("Dark")},
	} {
		value := o.value
		selected := a.set.Appearance == value
		bg := core.Transparent
		fg := p.text
		if selected {
			bg = p.white
			if p.dark {
				bg = core.RGBA(0xffffff, 0.24)
			}
		}
		style := core.Style{Width: core.Pt(width), Height: core.Pt(20), CornerRadius: 5, Background: bg,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Active: &core.Style{Background: p.press}}
		if a.settingsInMain && a.phoneLayout(a.cx) {
			style.Height = core.Pt(48)
			style.Width = core.Pct(33.333)
		}
		if selected && !p.dark {
			style.ShadowColor, style.ShadowRadius, style.ShadowOffset = core.RGBA(0x000000, 0.15), 2, core.Point{Y: 1}
		}
		buttons = append(buttons, base.Button{Label: o.label, TestID: "settings-appearance-" + value, Selected: func() bool { return selected }, OnPress: func(core.PressEvent) {
			a.set.Appearance = value
			a.set.save()
			switch value {
			case "light":
				a.cx.SetAppearance(core.AppearanceLight)
			case "dark":
				a.cx.SetAppearance(core.AppearanceDark)
			default:
				a.cx.SetAppearance(core.AppearanceSystem)
			}
			a.notifyThemeChanged()
		}, Style: style, Children: []core.Node{text(o.label, 13, core.FontWeightNormal, fg)}})
	}
	height := core.Points(24)
	if a.settingsInMain && a.phoneLayout(a.cx) {
		height = 52
	}
	return core.View{Style: core.Style{Direction: core.Row, Height: core.Pt(height), FlexShrink: core.NoShrink,
		Background: p.hover, Padding: core.All(2), CornerRadius: 6}, Children: buttons}
}

func (a *app) appIconControl(p palette) core.Node {
	var options []ui.Option[string]
	for _, ic := range appIcons {
		options = append(options, ui.Option[string]{Value: ic.id, Label: i18n.T(ic.label)})
	}
	return settingsChoice[string]{palette: p, Touch: a.settingsInMain && a.phoneLayout(a.cx), Options: options, Value: func() string {
		if a.set.AppIcon == "" {
			return "dock-and-menubar"
		}
		return a.set.AppIcon
	}, OnChange: func(v string) {
		a.set.AppIcon = v
		a.set.save()
		a.applyAppIcon()
		a.bump()
	}, TestID: "settings-app-icon", Label: i18n.T("App Icon"), Style: core.Style{Width: core.Pt(170)}}
}

func (a *app) qualityControl(p palette) core.Node {
	var options []ui.Option[string]
	for _, q := range qualityLevels {
		options = append(options, ui.Option[string]{Value: q.level, Label: i18n.T(q.label)})
	}
	return settingsChoice[string]{palette: p, Touch: a.settingsInMain && a.phoneLayout(a.cx), Options: options, Value: func() string { return a.set.Quality }, OnChange: func(v string) {
		a.set.Quality = v
		a.pl.RefreshTransitions()
		a.set.save()
		a.bump()
	}, TestID: "settings-quality", Label: i18n.T("Quality"), Style: core.Style{Width: core.Pt(140)}}
}

func (a *app) normalizeControl(p palette) core.Node {
	options := []ui.Option[string]{
		{Value: string(player.ReplayGainOff), Label: i18n.T("Off")},
		{Value: string(player.ReplayGainTrack), Label: i18n.T("Per Track")},
		{Value: string(player.ReplayGainAlbum), Label: i18n.T("Per Album")},
	}
	return settingsChoice[string]{palette: p, Touch: a.settingsInMain && a.phoneLayout(a.cx), Options: options,
		Value: func() string { return string(a.set.ReplayGain) }, OnChange: func(mode string) {
			a.set.ReplayGain = player.ReplayGainMode(mode)
			a.set.save()
			a.pl.RefreshReplayGain()
			a.bump()
		}, TestID: "settings-normalize", Label: i18n.T("Even Out Loudness"), Style: core.Style{Width: core.Pt(140)}}
}

func (a *app) hotCommentsControl(p palette) core.Node {
	return settingsSwitch{palette: p, Touch: a.settingsInMain && a.phoneLayout(a.cx), Checked: func() bool { return a.set.HotComments }, OnChange: func(on bool) {
		a.set.HotComments = on
		a.set.save()
		a.bump()
	}, TestID: "settings-hot-comments", Label: i18n.T("Top Comments in Quiet Parts")}
}

func (a *app) fogControl(p palette) core.Node {
	return settingsSwitch{palette: p, Touch: a.settingsInMain && a.phoneLayout(a.cx), Checked: func() bool { return a.set.Fog }, OnChange: func(on bool) {
		a.set.Fog = on
		a.set.save()
		a.bump()
	}, TestID: "settings-fog", Label: i18n.T("Fog Backdrop")}
}

// localFilesControl rescans the folders, or adds another.
func (a *app) localFilesControl(p palette) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
		a.settingsAction(p, i18n.T("Rescan"), "settings-rescan", a.local.Scanning(), func() {
			a.local.Rescan()
			a.bump()
		}),
		a.settingsAction(p, i18n.T("Add Folder…"), "settings-add-folder", false, func() {
			a.pickFolders()
			a.bump()
		}),
	}}
}

func (a *app) cacheControl(p palette) core.Node {
	var options []ui.Option[int]
	for _, mb := range []int{1024, 2048, 5120, 10240} {
		options = append(options, ui.Option[int]{Value: mb, Label: cacheLabel(mb)})
	}
	return settingsChoice[int]{palette: p, Touch: a.phoneLayout(a.cx), Options: options, Value: func() int { return a.set.CacheMB }, OnChange: func(v int) {
		a.set.CacheMB = v
		a.set.save()
		if a.disk != nil {
			go a.disk.Configure(int64(v)<<20, !a.set.CacheDisabled)
		}
		a.bump()
	}, TestID: "settings-cache", Label: i18n.T("Automatic Cache Limit"), Style: core.Style{Width: core.Pt(130)}}
}

func (a *app) clearCacheControl(p palette) core.Node {
	empty := a.disk == nil
	return a.settingsAction(p, i18n.T("Clear"), "settings-clear-cache", empty, a.clearCache)
}

// settingsAction is a small button at the end of a row, muted when it
// has nothing to do.
func (a *app) settingsAction(p palette, label, testID string, disabled bool, onPress func()) core.Node {
	fg := p.text
	style := core.Style{Padding: core.Symmetric(4, 10), CornerRadius: 7, Background: p.hover}
	fontSize := core.Points(12)
	if a.phoneLayout(a.cx) {
		style.MinHeight = core.Pt(48)
		style.AlignItems = core.AlignCenter
		style.JustifyContent = core.JustifyCenter
		fontSize = phoneFontBody
	}
	if disabled {
		fg = p.faint
		style.Background = core.Color(0)
	} else {
		style.Hover = &core.Style{Background: p.press}
	}
	return base.Button{Label: label, TestID: testID, Disabled: func() bool { return disabled },
		OnPress: func(core.PressEvent) {
			if !disabled && onPress != nil {
				onPress()
			}
		}, Style: style, Children: []core.Node{text(label, fontSize, core.FontWeightMedium, fg)}}
}

// cacheLabel names a size of the cache.
func cacheLabel(mb int) string {
	switch {
	case mb == 0:
		return i18n.T("Off")
	case mb%1024 == 0:
		return i18n.T(fmt.Sprintf("%d GB", mb/1024))
	default:
		return i18n.Tf("%.1f GB", float64(mb)/1024)
	}
}
