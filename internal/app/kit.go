package app

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
)

// palette holds the app's colors and active theme presentation tokens.
type palette struct {
	dark            bool
	bg              core.Color
	sidebar         core.Color
	surface         core.Color
	playerBar       core.Color
	popupBg         core.Color
	popupBorder     core.Color
	navActive       core.Color
	navActiveBorder core.Color
	text            core.Color
	muted           core.Color
	faint           core.Color
	hairline        core.Color
	hover           core.Color
	press           core.Color
	accent          core.Color
	accentEnd       core.Color
	accentSoft      core.Color
	onAccent        core.Color
	cardShade       core.Color
	white           core.Color
	trayBg          core.Color
	trayBorder      core.Color
	textShadow      core.Color

	themeID            themeID
	season             themeSeason
	themed             bool
	frostLevel         int
	thumbSVG           *core.SVG
	crestSVG           *core.SVG
	backdropBytes      []byte
	backdropForeground []byte
	backdropPosition   core.ObjectPosition
	backdropURL        string
	scrimGradients     []core.Gradient
}

var (
	lucideChevronLeft  = lucide.ChevronLeft()
	lucideChevronRight = lucide.ChevronRight()
	lucideChevronDown  = lucide.ChevronDown()
	lucideNote         = lucide.Music()
	lucideFolder       = lucide.FolderPlus()
	lucideSearch       = lucide.Search()
	lucideHeart        = lucide.Heart()
	lucideHome         = lucide.House()
	lucideList         = lucide.ListMusic()
	lucideDisc         = lucide.Disc3()
	lucideUser         = lucide.User()
	lucidePlay         = lucide.Play()
	mvPlayIcon         = core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 18"><rect x="1.25" y="1.25" width="21.5" height="15.5" rx="3.8" fill="none" stroke="currentColor" stroke-width="1.8"/><path d="M9.3 5.9v6.2q0 .8.69.4l5.42-3.1q.69-.4 0-.8L9.99 5.5q-.69-.4-.69.4Z" fill="currentColor"/></svg>`))
	lucidePause        = lucide.Pause()
	lucidePrev         = lucide.SkipBack()
	lucideNext         = lucide.SkipForward()
	lucideShuffle      = lucide.Shuffle()
	lucideRepeat       = lucide.Repeat()
	lucideRepeatOne    = lucide.Repeat1()
	lucideVolume       = lucide.Volume2()
	lucideVolumeMute   = lucide.VolumeX()
	lucideSettings     = lucide.Settings()
	lucidePlus         = lucide.Plus()
	lucideCheck        = lucide.Check()
	lucideMore         = lucide.Ellipsis()
	lucideX            = lucide.X()
	lucideTrash        = lucide.Trash()
	lucidePencil       = lucide.Pencil()
	lucideListPlus     = lucide.ListPlus()
	lucideMic          = lucide.AudioLines()
	lucideTimer        = lucide.Timer()
	lucideArrowUp      = lucide.ArrowUp()
	lucideArrowDown    = lucide.ArrowDown()
	lucideDownload     = lucide.Download()
	lucideListChecks   = lucide.ListChecks()
	lucideSquare       = lucide.Square()
	lucideSquareCheck  = lucide.SquareCheck()
	lucidePin           = lucide.Pin()
	lucideRotateCcw     = lucide.RotateCcw()
	lucideMessageCircle = lucide.MessageCircle()
	lucideThumbsUp      = lucide.ThumbsUp()
	lucideLayoutGrid    = lucide.LayoutGrid()
	lucideListRows      = lucide.List()
	lucideImage         = lucide.Image()
	lucideCamera        = lucide.Camera()
	lucideRefreshCw     = lucide.RefreshCw()
	lucideBookmark      = lucide.Bookmark()
	lucideBookmarkCheck = lucide.BookmarkCheck()
)

func (a *app) palette(cx *core.Scope) palette {
	if a.themeRev != nil {
		a.themeRev.Get()
	}
	win := cx.Env().Window()
	portrait := a.phoneLayout(cx) || (win.Width > 0 && win.Height > win.Width)
	customURL, customAccent := a.customThemeInfo()
	p := resolveThemePalette(
		normalizeThemeID(a.set.Theme),
		cx.Dark(),
		portrait,
		a.set.UseCustomBackdrop,
		customURL,
		customAccent,
		a.set.frostLevel(),
	)
	os := cx.Env().OS()
	if os == core.OSMacOS || os == core.OSWindows {
		applyDesktopSeasonBackdrop(&p, portrait)
	}
	return p
}

// text is a run of the app's type.
func text(s string, size core.Points, weight core.FontWeight, color core.Color) core.Text {
	return core.Text{Content: s, Style: core.Style{FontSize: size, FontWeight: weight, Color: color}}
}

func textf(s string, size core.Points, weight core.FontWeight, color core.Color) core.Text {
	t := text(s, size, weight, color)
	return t
}

// icon is an icon in a color.
func icon(svg *core.SVG, size core.Points, color core.Color) core.Node {
	return core.Icon{SVG: svg, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), Color: color}}
}

// roundButton is a borderless button showing an icon, which a soft circle
// marks under the pointer and which gives a little as it is pressed.
func (a *app) roundButton(cx *core.Scope, p palette, size core.Points, color core.Color, label string, svg *core.SVG, onPress func()) core.Node {
	return base.Button{Label: label, OnPress: func(core.PressEvent) {
		if onPress != nil {
			onPress()
		}
	}, StyleFunc: func() core.Style {
		return core.Style{Width: core.Pt(size + 16), Height: core.Pt(size + 16), Direction: core.Row, AlignItems: core.AlignCenter,
			JustifyContent: core.JustifyCenter, CornerRadius: 999, Color: color,
			Hover: &core.Style{Background: p.hover}, Active: &core.Style{Background: p.press}}
	}, Children: []core.Node{icon(svg, size, color)}}
}

// pillButton is a rounded button with an icon and a label.
func (a *app) pillButton(p palette, svg *core.SVG, label string, bg, fg core.Color, onPress func()) core.Node {
	height := core.Points(36)
	if a.phoneLayout(a.cx) {
		height = 48
	}
	var children []core.Node
	if svg != nil {
		children = append(children, icon(svg, 14, fg))
	}
	children = append(children, text(label, 14, core.FontWeightSemibold, fg))
	return base.Button{Label: label, OnPress: func(core.PressEvent) {
		if onPress != nil {
			onPress()
		}
	}, StyleFunc: func() core.Style {
		return core.Style{Height: core.Pt(height), Padding: core.Symmetric(0, 18), Gap: 8, Direction: core.Row, AlignItems: core.AlignCenter,
			CornerRadius: 999, Background: bg, Color: fg, Hover: &core.Style{Background: blend(bg, core.RGB(0xffffff), 0.12)},
			Active: &core.Style{Background: blend(bg, core.RGB(0x000000), 0.12)}}
	}, Children: children}
}

func blend(a, b core.Color, t float32) core.Color {
	ar, ag, ab, aa := a.Components()
	br, bg, bb, ba := b.Components()
	m := func(x, y float64) uint32 { return uint32((x+(y-x)*float64(t))*255 + 0.5) }
	return core.RGBA(m(ar, br)<<16|m(ag, bg)<<8|m(ab, bb), float32(aa+(ba-aa)*float64(t)))
}

// cover shows an artwork, or a placeholder of the same size while it
// loads, or when there is none.
func (a *app) cover(p palette, url string, size core.Points, radius core.Points) core.Node {
	if url == "" {
		return core.View{Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: radius,
			Background: p.sidebar, Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			Children: []core.Node{icon(lucideNote, size*0.32, p.faint)}}
	}
	url = music.SizedImage(url, int(float32(size)*a.cx.Env().PixelRatio()))
	return a.sourceImage(core.Image{Source: imageSource(url), ResizeMode: core.Cover, FadeDuration: coverFadeDuration(url),
		Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: radius, Overflow: core.Hidden, Background: p.sidebar}})
}

// clock says a length as m:ss, or h:mm:ss when it takes an hour.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// trackRowGroup is the style group of a track's row, which the row's own
// hover shows its play button and heart by, as Music does.
const trackRowGroup = "track-row"

// trackRow is a row of a track list: its number, cover, title, artist, album
// and length.
func (a *app) trackRow(cx *core.Scope, p palette, tracks []music.Track, i int, showCover bool, showAlbum bool, playing bool, doublePress bool) core.Node {
	if a.phoneLayout(a.cx) {
		return a.phoneTrackRow(p, tracks, i, "")
	}
	tr := tracks[i]
	showAlbum = showAlbum && a.cx.Env().Window().Width-sidebarWidth > 820
	isCurrent := func() bool {
		if t := a.pl.Current(); t != nil {
			return t.ID == tr.ID && t.Source == tr.Source
		}
		return false
	}
	row := base.Button{Label: tr.Name, TestID: "track-" + tr.ID, OnPress: func(e core.PressEvent) {
		if a.shouldPlayTrackOnPress(tr, e, doublePress) {
			a.playTracks(tracks, i)
		}
	},
		StyleFunc: func() core.Style {
			s := core.Style{Height: core.Pt(54), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14,
				Padding: core.Symmetric(4, 12), CornerRadius: 10, Color: p.text, Group: trackRowGroup,
				Hover: &core.Style{Background: p.hover}}
			a.playRev.Get()
			if isCurrent() {
				// The song playing keeps its tint, under the pointer too.
				s.Background = ui.Alpha(p.accent, 0.09)
				s.Hover = &core.Style{Background: s.Background}
			}
			if tr.Unavailable {
				s.Opacity = core.Alpha(0.42)
			}
			return s
		}}
	// The number says where it is in the list, or, under the pointer, a play
	// button; the song playing shows the bars of its sound instead.
	number := func() core.Style {
		a.playRev.Get()
		hovered := core.DisplayNone
		if isCurrent() {
			hovered = core.DisplayFlex
		}
		return core.Style{Display: core.DisplayFlex,
			GroupStyle: &core.GroupStyle{Name: trackRowGroup, Hover: &core.Style{Display: hovered}}}
	}
	play := func() core.Style {
		a.playRev.Get()
		hovered := core.DisplayFlex
		if isCurrent() {
			hovered = core.DisplayNone
		}
		return core.Style{Display: core.DisplayNone,
			GroupStyle: &core.GroupStyle{Name: trackRowGroup, Hover: &core.Style{Display: hovered}}}
	}
	children := []core.Node{core.View{Style: core.Style{Width: core.Pt(26), Direction: core.Row, AlignItems: core.AlignCenter,
		JustifyContent: core.JustifyCenter}, Children: []core.Node{
		core.View{StyleFunc: number, Children: []core.Node{core.Show{When: func() bool { a.playRev.Get(); return isCurrent() },
			Then: func(*core.Scope) core.Node { return icon(lucideVolume, 14, p.accent) },
			Else: func(*core.Scope) core.Node { return text(fmt.Sprint(i+1), 13, core.FontWeightNormal, p.faint) }}}},
		core.View{StyleFunc: play, Children: []core.Node{icon(lucidePlay, 13, p.text)}},
	}}}
	if showCover {
		artwork := core.NewMemo(cx, func() string { return a.resolvedTrackCover(tr) })
		children = append(children, core.View{Style: core.Style{Width: core.Pt(38), FlexShrink: core.NoShrink}, Children: []core.Node{
			core.Dynamic(func(*core.Scope) core.Node { return a.cover(p, artwork.Get(), 38, 6) }),
		}})
	}
	children = append(children, core.View{Style: core.Style{FlexGrow: 3, FlexBasis: core.Pt(0), FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Direction: core.Column, Gap: 3}, Children: []core.Node{
		core.Text{Content: tr.Name, MaxLines: 1, StyleFunc: func() core.Style {
			a.playRev.Get()
			c := p.text
			if isCurrent() {
				c = p.accent
			}
			return core.Style{FontSize: 14, FontWeight: core.FontWeightMedium, Color: c}
		}},
		a.artistLine(p, tr, 12.5, p.muted),
	}})
	if showAlbum {
		album := core.Text{TestID: "track-album-" + tr.ID, Content: tr.Album.Name, MaxLines: 1,
			Style: core.Style{FlexGrow: 2, FlexBasis: core.Pt(0), FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: 12.5, Color: p.muted}}
		if tr.Album.ID != "" {
			album.Spans = []core.Span{{Content: tr.Album.Name, Style: core.Style{Color: p.muted, Hover: &core.Style{Color: p.text}},
				OnPress: func(core.PressEvent) { a.openTrackPage(tr, pageAlbum, tr.Album.ID) }}}
			album.Content = ""
		}
		children = append(children, album)
	}
	// A liked song's heart shows; the others' as the pointer is on them,
	// in a cell the row keeps whether or not it shows, as Music does.
	heart := core.DisplayNone
	if a.isTrackLiked(tr) {
		heart = core.DisplayFlex
	}
	children = append(children, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, FlexShrink: core.NoShrink}, Children: []core.Node{
		core.View{TestID: "track-like-cell-" + tr.ID, Style: core.Style{Width: core.Pt(32), Height: core.Pt(32), Direction: core.Row,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{
			core.View{Style: core.Style{Display: heart,
				GroupStyle: &core.GroupStyle{Name: trackRowGroup, Hover: &core.Style{Display: core.DisplayFlex}}},
				Children: []core.Node{a.likeButton(p, tr, 15, p.muted)}}}},
		a.trackMVButton(p, func() music.Track { return tr }, "track-mv-"+tr.ID, false),
	}},
		core.Text{Content: clock(tr.Length()), Style: core.Style{Width: core.Pt(44), TextAlign: core.TextAlignEnd, FontSize: 12.5, Color: p.faint}})
	row.Children = children
	return row
}

// artistLine names a track's artists, each a link to its page.
func (a *app) artistLine(p palette, tr music.Track, size core.Points, color core.Color) core.Text {
	spans := make([]core.Span, 0, max(0, len(tr.Artists)*2-1))
	for i, ar := range tr.Artists {
		if i > 0 {
			spans = append(spans, core.Span{Content: ", "})
		}
		if ar.ID == "" {
			spans = append(spans, core.Span{Content: ar.Name})
			continue
		}
		id := ar.ID
		spans = append(spans, core.Span{Content: ar.Name, Style: core.Style{Color: color},
			OnPress: func(core.PressEvent) { a.open(route{page: pageArtist, id: id}) }})
	}
	if len(spans) == 0 {
		return text("", size, core.FontWeightNormal, color)
	}
	return core.Text{Spans: spans, MaxLines: 1, Style: core.Style{FontSize: size, Color: color}}
}

// likeButton is the heart of a track.
func (a *app) likeButton(p palette, tr music.Track, size core.Points, color core.Color) core.Node {
	liked := a.isTrackLiked(tr)
	fill := p.accent
	if liked {
		color = fill
	}
	return base.Button{Label: i18n.T("Like"), OnPress: func(core.PressEvent) { a.toggleTrackLike(tr) },
		StyleFunc: func() core.Style {
			return core.Style{Width: core.Pt(size + 14), Height: core.Pt(size + 14), Direction: core.Row, AlignItems: core.AlignCenter,
				JustifyContent: core.JustifyCenter, CornerRadius: size / 2, Hover: &core.Style{Background: p.sidebar}}
		}, Children: []core.Node{icon(lucideHeart, size, color)}}
}

// sectionTitle is the heading of a row of cards.
func (a *app) sectionTitle(p palette, title string) core.Node {
	return core.Text{Content: title, Style: core.Style{FontSize: a.headingSize(19, phoneFontSection), FontWeight: a.headingWeight(), LetterSpacing: -0.3,
		Color: p.text, Margin: core.Edges{Top: a.headingSize(34, 20), Bottom: a.headingSize(14, 10)}}}
}

// sectionHeader is a section's title, with See All at its end when the
// section has a page of its own.
func (a *app) sectionHeader(p palette, title, more string) core.Node {
	return a.sectionHeaderAt(p, title, more, false)
}

// sectionHeaderAt is a section's title, the first of its page with no room
// above it, and See All at its end when the section has a page of its own.
func (a *app) sectionHeaderAt(p palette, title, more string, first bool) core.Node {
	var seeAll func()
	if more != "" {
		seeAll = func() { a.open(route{page: pageBrowse, id: more}) }
	}
	return a.sectionHeaderAction(p, title, first, seeAll)
}

func (a *app) sectionHeaderAction(p palette, title string, first bool, seeAll func()) core.Node {
	top := a.headingSize(34, 20)
	if first {
		top = 0
	}
	var children []core.Node
	if title != "" {
		children = append(children, core.Text{Content: title, Style: core.Style{FontSize: a.headingSize(19, phoneFontSection), FontWeight: a.headingWeight(),
			LetterSpacing: -0.3, Color: p.text, FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}})
	} else {
		children = append(children, core.View{Style: core.Style{FlexGrow: 1}})
	}
	if seeAll != nil {
		children = append(children, base.Button{Label: i18n.T("See All"), OnPress: func(core.PressEvent) { seeAll() },
			Style: core.Style{MinHeight: core.Pt(a.headingSize(0, 48)), Padding: core.Symmetric(2, 8), Direction: core.Row, AlignItems: core.AlignCenter,
				CornerRadius: 6, Hover: &core.Style{Background: p.hover}},
			Children: []core.Node{text(i18n.T("See All"), 13, core.FontWeightNormal, p.muted)}})
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Margin: core.Edges{Top: top, Bottom: 14}},
		Children: children}
}

// pageTitle is the heading of a page.
func (a *app) pageTitle(p palette, title, sub string) core.Node {
	var children []core.Node
	if sub != "" {
		children = append(children, text(sub, 12, core.FontWeightSemibold, p.muted))
	}
	children = append(children, text(title, a.headingSize(30, phoneFontDisplay), a.headingWeight(), p.text))
	return core.View{Style: core.Style{Gap: 4, Margin: core.Edges{Bottom: 18}}, Children: []core.Node{core.Group(children)}}
}

// emptyNote is a page with nothing to show.
func (a *app) emptyNote(p palette, big, small string) core.Node {
	return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.All(a.headingSize(40, 24)), Gap: 8},
		Children: []core.Node{
			text(big, a.headingSize(22, 18), a.headingWeight(), p.text),
			text(small, 13.5, core.FontWeightNormal, p.muted),
		}}
}
