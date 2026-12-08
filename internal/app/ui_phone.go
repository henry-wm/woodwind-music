package app

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
)

// Layout follows the available window, independently of the playback backend.
func (a *app) phoneLayout(cx *core.Scope) bool {
	width := cx.Env().Window().Width
	return width > 0 && width < 720
}

const (
	phoneTabDiscover = iota
	phoneTabLibrary
	phoneTabCount
)

type phoneTabState struct {
	route            route
	history, forward []route
}

func phoneRootTabs(source string) [phoneTabCount]phoneTabState {
	return [phoneTabCount]phoneTabState{
		phoneTabDiscover: {route: route{page: pageHome, src: source}},
		phoneTabLibrary:  {route: route{page: pageLibrary, src: source}},
	}
}

// Each primary destination retains its own detail stack and scroll positions.
func (a *app) selectPhoneTab(tab int) {
	if tab == a.phoneTab {
		return
	}
	a.cx.DismissKeyboard()
	a.phoneTabs[a.phoneTab] = phoneTabState{a.route.GetUntracked(), a.history, a.forward}
	a.phoneTab = tab
	saved := a.phoneTabs[tab]
	a.history, a.forward = saved.history, saved.forward
	a.show(saved.route)
}

func (a *app) phoneView(cx *core.Scope, p palette) core.Node {
	return core.View{TestID: "app-root", Style: core.Style{Width: core.Pct(100), Height: core.Pct(100),
		Direction: core.Column, Background: p.bg, Color: p.text, FontSize: phoneFontBody, PaddingEnv: core.EnvAll(core.EnvSafeArea)}, Children: []core.Node{
		a.themeBackdropLayer(p),
		a.phoneHeader(cx, p),
		core.View{TestID: "app-content", Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), MinWidth: core.Pt(0), Background: p.contentSurfaceBg(), ZIndex: 1, Overflow: core.Hidden}, Children: []core.Node{
			a.pageBody(p),
		}},
		core.Show{When: func() bool { return cx.Env().KeyboardHeight() == 0 }, Then: func(cx *core.Scope) core.Node {
			return a.phoneNavigation(cx, p)
		}},
		core.Show{When: a.np.Get, Then: func(cx *core.Scope) core.Node { return a.phoneNowPlaying(cx, p) }},
		a.fullscreenSettings(),
		a.phoneSheets(cx, p), a.nameDialog(cx, p), a.deleteDialog(cx, p), a.storedDeleteDialog(cx, p), a.sleepDialog(cx, p), a.playbackAdjustmentDialog(p),
		core.Show{When: func() bool { return a.toast.Get() != "" }, Then: a.toastView},
	}}
}

func (a *app) phoneIcon(p palette, id, label string, svg *core.SVG, color core.Color, action func()) core.Node {
	return base.Button{TestID: id, Label: label, OnPress: func(core.PressEvent) { action() },
		Style: core.Style{Width: core.Pt(48), Height: core.Pt(48), FlexShrink: core.NoShrink, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			CornerRadius: 24, Active: &core.Style{Background: p.press}}, Children: []core.Node{icon(svg, 23, color)}}
}

func (a *app) phoneSourceButton(cx *core.Scope, p palette, id string) core.Node {
	isPlugin := a.source() != a.local
	width := core.Points(118)
	if isPlugin {
		width = 142
	}
	page := a.route.GetUntracked().page
	safe := cx.Env().SafeArea()
	narrow := cx.Env().Window().Width-safe.Left-safe.Right <= 350
	if narrow {
		width = 84
		if isPlugin {
			width = 104
		}
	} else if page != pageHome && page != pageLibrary {
		width = 96
		if isPlugin {
			width = 116
		}
	}
	pillBg := p.surface
	if pillBg == 0 {
		pillBg = p.sidebar
	}
	borderColor := p.hairline
	if p.themed && p.trayBorder != 0 {
		borderColor = p.trayBorder
	}
	var pillChildren []core.Node
	pillPadding := core.Symmetric(7, 10)
	if isPlugin {
		pillPadding = core.Edges{Top: 5, Right: 10, Bottom: 5, Left: 5}
		var avatar core.Node = core.View{Style: core.Style{
			Width: core.Pt(24), Height: core.Pt(24), FlexShrink: core.NoShrink, CornerRadius: 12,
			Background: p.accentSoft, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		}, Children: []core.Node{icon(lucideUser, 13, p.accent)}}
		if a.account != nil {
			avatar = a.accountAvatar(p, a.account, 24)
			if a.account.ImageURL != "" {
				avatar = a.sourceImage(core.Image{TestID: "phone-account-avatar", Source: imageSource(a.account.ImageURL), ResizeMode: core.Cover,
					Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), FlexShrink: core.NoShrink, CornerRadius: 12, Overflow: core.Hidden, Background: p.sidebar}})
			}
		}
		pillChildren = append(pillChildren, avatar)
	}
	textColor := p.muted
	if isPlugin {
		textColor = p.text
	}
	pillChildren = append(pillChildren,
		core.Text{Content: a.sourceName(), MaxLines: 1, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: 11, FontWeight: core.FontWeightMedium, Color: textColor}},
		icon(lucideChevronDown, 12, p.muted),
	)
	return base.Button{TestID: id, Label: a.sourceName(), OnPress: func(core.PressEvent) { a.openPhoneSheet("sources") },
		Style: core.Style{Height: core.Pt(48), Width: core.Pt(width), MaxWidth: core.Pt(width), FlexShrink: core.Shrink(1), MinWidth: core.Pt(74), JustifyContent: core.JustifyCenter, Active: &core.Style{Opacity: core.Alpha(0.75)}}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pct(100), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: pillPadding, CornerRadius: 18, Background: pillBg, BorderWidth: 0.75, BorderColor: borderColor, BackdropFilters: p.frostFilters(14)}, Children: pillChildren},
		}}
}

func (a *app) phoneHeader(cx *core.Scope, p palette) core.Node {
	const searchBackWidth = 48
	safe := cx.Env().SafeArea()
	padding := core.Points(16)
	if cx.Env().Window().Width-safe.Left-safe.Right <= 350 {
		padding = 12
	}
	return core.View{TestID: "phone-header", Style: core.Style{FlexShrink: core.NoShrink, ZIndex: 2, Background: p.contentSurfaceBg(), Padding: core.Symmetric(4, padding)}, Children: []core.Node{
		core.Show{When: func() bool { return a.route.Get().page == pageSearch }, Then: func(cx *core.Scope) core.Node {
			// Search keeps the same input mounted as its result route changes.
			fieldWidth := cx.Env().Window().Width - safe.Left - safe.Right - padding*2
			return core.View{Style: core.Style{MinHeight: core.Pt(52), Direction: core.Row, AlignItems: core.AlignCenter}, Children: []core.Node{
				core.Show{When: func() bool { a.route.Get(); return len(a.history) > 0 }, Then: func(*core.Scope) core.Node {
					return a.phoneIcon(p, "phone-search-back", i18n.T("Back"), lucideChevronLeft, p.text, a.back)
				}},
				core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
					phoneSearchBox{a: a, p: p, suggestionWidth: fieldWidth - searchBackWidth},
				}},
			}}
		}, Else: func(cx *core.Scope) core.Node {
			return core.Dynamic(func(cx *core.Scope) core.Node {
				a.rev.Get()
				r := a.route.Get()
				title := i18n.T("Discover")
				if a.phoneTab == phoneTabLibrary || r.page == pageLibrary {
					title = i18n.T("Music Library")
				}
				switch r.page {
				case pageStored:
					title = i18n.T("Downloaded Music")
				case pageRecent:
					title = i18n.T("Recently Played")
				case pageAlbum:
					title = i18n.T("Album")
				case pageArtist:
					title = i18n.T("Artist")
				case pagePlaylist:
					title = i18n.T("Playlist")
				case pageLiked:
					title = a.builtinTitle("liked", "Liked Songs")
				case pageShows:
					title = a.builtinTitle("shows", "Podcasts")
				case pageComments:
					title = i18n.T("Comments")
				case pageSavedAlbums:
					title = a.builtinTitle("savedAlbums", "Saved Albums")
				case pageStations:
					title = a.stationsTitle()
				case pageBrowse:
					if r.id == "recent" && a.source() != a.local {
						title = a.accountPlayHistoryTitle()
					} else if d := a.browses[r.id]; d != nil && d.browse != nil {
						title = d.browse.Title
					}
				}
				var children []core.Node
				if len(a.history) > 0 {
					children = append(children, a.phoneIcon(p, "phone-back", i18n.T("Back"), lucideChevronLeft, p.text, a.back))
				}
				children = append(children, core.Text{Content: title, MaxLines: 2, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: phoneFontHeader, FontWeight: core.FontWeightSemibold, Color: p.text}})
				id := "phone-source-switcher"
				if r.page == pageLibrary {
					id = "phone-sources"
				}
				children = append(children, a.phoneSourceButton(cx, p, id))
				if r.page == pageHome || r.page == pageLibrary {
					children = append(children, a.phoneIcon(p, "phone-search", i18n.T("Search"), lucideSearch, p.muted, a.openPhoneSearch))
				}
				if a.source() == a.local && r.page == pageHome {
					children = append(children, a.phoneIcon(p, "phone-add-folder", i18n.T("Add Folder…"), lucideFolder, p.muted, a.pickFolders))
				}
				if r.page == pageLibrary {
					children = append(children, a.phoneIcon(p, "open-settings", i18n.T("Settings"), lucideSettings, p.muted, a.openSettings))
				}
				return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinHeight: core.Pt(52), Gap: 6}, Children: children}
			})
		}},
		core.Show{When: func() bool { a.rev.Get(); return a.importing }, Then: func(*core.Scope) core.Node {
			return core.Text{TestID: "phone-import-status", Content: i18n.T("Importing music…"),
				Style: core.Style{FontSize: phoneFontCaption, Color: p.muted, Padding: core.Symmetric(4, 0)}}
		}},
	}}
}

func (a *app) openPhoneSearch() {
	if a.route.GetUntracked().page != pageSearch {
		a.open(route{page: pageSearch})
	}
}

type phoneSearchBox struct {
	a               *app
	p               palette
	suggestionWidth core.Points
}

func (s phoneSearchBox) Render(cx *core.Scope) core.Node {
	a, p := s.a, s.p
	anchor := new(core.Ref)
	focused, composing := core.NewSignal(cx, false), core.NewSignal(cx, false)
	close := func() { a.searchOpen.Set(false) }
	submit := func(q string) {
		if composing.GetUntracked() {
			return
		}
		a.search(q)
		a.searchRef.Blur()
		a.cx.DismissKeyboard()
	}
	return core.Group{
		musicSearchField{p: p, anchor: anchor, testID: "search-box", clearID: "clear-search",
			onClear: func() {
				a.query.Set("")
				a.showSearchRoute(route{page: pageSearch})
				a.searchRef.Focus()
				a.searchOpen.Set(true)
			},
			input: core.Input{Ref: a.searchRef, TestID: "search-input", Label: i18n.T("Search"), Placeholder: i18n.T("Songs, artists, albums"), Value: a.query.Get,
				ReturnKeyType: core.ReturnKeySearch, SubmitBehavior: core.SubmitBehaviorSubmit,
				OnFocus: func() { focused.Set(true); a.searchOpen.Set(true); a.requestSuggestions(a.query.GetUntracked()) }, OnBlur: func() { focused.Set(false); close(); a.dismissSuggestions() },
				OnCompositionChange: func(c core.Composition) { composing.Set(c.Composing) },
				OnChange:            func(q string) { a.query.Set(q); a.searchOpen.Set(true); a.requestSuggestions(q) }, OnSubmit: submit}},
		core.Show{When: func() bool {
			return focused.Get() && !composing.Get() && a.searchOpen.Get() && len(a.searchSuggestions()) > 0
		}, Then: func(cx *core.Scope) core.Node {
			return core.Overlay{Anchor: anchor, TestID: "phone-search-suggestions", Placement: core.PlaceBottom, Align: core.AlignStart, Offset: 6, Margin: 8, OnCancel: close, OnPressOutside: func(core.Point) { close() },
				Style: core.Style{Width: core.Pt(s.suggestionWidth), Background: p.bg, CornerRadius: 14, Padding: core.All(6), ShadowColor: p.cardShade, ShadowRadius: 12},
				Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node {
					var rows []core.Node
					for i, item := range a.searchSuggestions() {
						if i >= 10 {
							break
						}
						suggestion := item
						rows = append(rows, base.Button{TestID: fmt.Sprintf("phone-suggestion-%d", i), Label: item.title, NoFocus: true, OnPress: func(core.PressEvent) {
							if suggestion.clear {
								a.set.SearchHistory = nil
								a.set.save()
								close()
								a.bump()
							} else {
								submit(suggestion.query)
							}
						},
							Style: core.Style{MinHeight: core.Pt(48), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, Padding: core.Symmetric(8, 10), CornerRadius: 8, Active: &core.Style{Background: p.hover}}, Children: []core.Node{icon(lucideSearch, 17, p.muted), core.Text{Content: item.title, MaxLines: 2, Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: phoneFontBody, Color: p.text}}}})
					}
					return core.Scroll{Behavior: core.ScrollBehavior{KeyboardShouldPersistTaps: core.KeyboardTapsHandled}, Style: core.Style{MaxHeight: core.Pt(min(320, max(96, cx.Env().Window().Height-cx.Env().KeyboardHeight()-cx.Env().SafeArea().Top-88)))}, Children: rows}
				})},
			}
		}},
	}
}

func (a *app) phonePlayButton(p palette, id string, iconSize core.Points) core.Node {
	return base.Button{TestID: id, Label: i18n.T("Play/Pause"), Disabled: func() bool { return a.pl.Current() == nil }, OnPress: func(core.PressEvent) { a.toggle() },
		Style: core.Style{Width: core.Pt(68), Height: core.Pt(68), FlexShrink: core.NoShrink, CornerRadius: 34, Background: p.text,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Active: &core.Style{Opacity: core.Alpha(0.6)}}, Children: []core.Node{core.Icon{SVGFunc: func() *core.SVG {
			a.playRev.Get()
			if a.pl.Playing() {
				return lucidePause
			}
			return lucidePlay
		}, Style: core.Style{Width: core.Pt(iconSize), Height: core.Pt(iconSize), Color: p.bg}}}}
}

func (a *app) phoneTrackRow(p palette, tracks []music.Track, i int, playlist string) core.Node {
	tr := tracks[i]
	return core.View{TestID: "phone-row-" + tr.ID, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinWidth: core.Pt(0), Height: core.Pt(a.trackRowHeight()), CornerRadius: 12}, StyleFunc: func() core.Style {
		a.playRev.Get()
		if a.isCurrentTrack(tr) {
			return core.Style{Background: p.accentSoft}
		}
		return core.Style{}
	}, Children: []core.Node{
		base.Button{TestID: "track-" + tr.ID, Label: tr.Name, Disabled: func() bool { return tr.Unavailable }, OnPress: func(core.PressEvent) { a.playTracks(tracks, i) },
			Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Height: core.Pt(a.trackRowHeight()), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12,
				Padding: core.Symmetric(8, 4), CornerRadius: 10, Active: &core.Style{Background: p.hover}}, Children: []core.Node{
				a.cover(p, tr.Album.ImageURL, 44, 9),
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 5}, Children: []core.Node{
					core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5, MinWidth: core.Pt(0)}, Children: []core.Node{
						core.Show{When: func() bool { a.playRev.Get(); return a.isCurrentTrack(tr) }, Then: func(*core.Scope) core.Node {
							return core.View{TestID: "phone-row-playing-" + tr.ID, Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{icon(lucideMic, 13, p.accent)}}
						}},
						core.Text{Content: tr.Name, MaxLines: 1, StyleFunc: func() core.Style {
							a.playRev.Get()
							color := p.text
							weight := core.FontWeightNormal
							if a.isCurrentTrack(tr) {
								color = p.accent
								weight = core.FontWeightMedium
							}
							if tr.Unavailable {
								color = p.faint
							}
							return core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: phoneFontSong, FontWeight: weight, Color: color}
						}},
					}},
					core.Text{Content: phoneTrackSubtitle(tr), MaxLines: 1, Style: core.Style{FontSize: phoneFontCaption, Color: p.muted}},
				}},
			}},
		a.trackMVButton(p, func() music.Track { return tr }, "track-mv-"+tr.ID, true),
		a.phoneIcon(p, "track-more-"+tr.ID, i18n.T("More"), lucideMore, p.muted, func() { a.openPhoneTrack(tr, playlist, i) }),
	}}
}

func phoneScrollKey(r route) string {
	return fmt.Sprintf("phone:%d:%s:%s:%s", r.page, r.id, r.query, r.kind)
}

func (a *app) trackRowHeight() core.Points {
	if a.phoneLayout(a.cx) {
		return phoneTwoLineHeight(a.cx, phoneFontSong)
	}
	return 54
}

func phoneTrackSubtitle(tr music.Track) string {
	if tr.Unavailable {
		return i18n.T("Playback unavailable") + " · " + tr.ArtistNames()
	}
	return tr.ArtistNames()
}

func (a *app) isCurrentTrack(tr music.Track) bool {
	current := a.pl.Current()
	if current == nil || current.ID != tr.ID {
		return false
	}
	src, playing := tr.Source, current.Source
	if src == "" {
		src = a.source().Info().ID
	}
	if playing == "" {
		playing = a.source().Info().ID
	}
	return src == playing
}
