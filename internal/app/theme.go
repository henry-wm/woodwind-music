package app

import (
	"embed"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/i18n"
)

//go:embed themes/*.jpg themes/*/*.jpg themes/*/*.png
var embeddedThemeBackdrops embed.FS

var themeArtworkCache sync.Map // embedded path to stable []byte

type themeID string

const (
	themeDefault themeID = "default"
	themeSpring  themeID = "spring"
	themeSummer  themeID = "summer"
	themeAutumn  themeID = "autumn"
	themeWinter  themeID = "winter"

	defaultThemeFrost = 65
)

type themeSeason string

const (
	seasonNone   themeSeason = ""
	seasonSpring themeSeason = "spring"
	seasonSummer themeSeason = "summer"
	seasonAutumn themeSeason = "autumn"
	seasonWinter themeSeason = "winter"
	seasonCustom themeSeason = "custom"
)

type themePreset struct {
	id     themeID
	season themeSeason
	name   string // English i18n key
	desc   string // English i18n key
}

var (
	classicThemePreset = themePreset{
		id:     themeDefault,
		season: seasonNone,
		name:   i18n.N("Classic Default"),
		desc:   i18n.N("Clean solid surface"),
	}
	seasonPresets = []themePreset{
		{id: themeSpring, season: seasonSpring, name: i18n.N("Spring · Sprout"), desc: i18n.N("Soft sakura horizon")},
		{id: themeSummer, season: seasonSummer, name: i18n.N("Summer · Breeze"), desc: i18n.N("Clear sky and turquoise sea")},
		{id: themeAutumn, season: seasonAutumn, name: i18n.N("Autumn · Red Leaf"), desc: i18n.N("Warm sunset and crimson maple")},
		{id: themeWinter, season: seasonWinter, name: i18n.N("Winter · Frost"), desc: i18n.N("Snowy hill and quiet pine")},
	}
)

// Crafted multi-layer SVG ornaments for the progress seek thumb and active nav crest.
var (
	thumbSVGSpring = core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><defs><linearGradient id="sp" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#FFE6F0"/><stop offset="55%" stop-color="#FFA9CB"/><stop offset="100%" stop-color="#EC6E9F"/></linearGradient></defs><g transform="translate(16 16)"><path d="M0 0 C-4.2 -4.5 -5.8 -11 -2.4 -13.6 C-1.1 -14.5 -0.4 -12.6 0 -11.4 C0.4 -12.6 1.1 -14.5 2.4 -13.6 C5.8 -11 4.2 -4.5 0 0 Z" fill="url(#sp)" stroke="#FFF5F9" stroke-width="0.7"/><path d="M0 0 C-4.2 -4.5 -5.8 -11 -2.4 -13.6 C-1.1 -14.5 -0.4 -12.6 0 -11.4 C0.4 -12.6 1.1 -14.5 2.4 -13.6 C5.8 -11 4.2 -4.5 0 0 Z" fill="url(#sp)" stroke="#FFF5F9" stroke-width="0.7" transform="rotate(72)"/><path d="M0 0 C-4.2 -4.5 -5.8 -11 -2.4 -13.6 C-1.1 -14.5 -0.4 -12.6 0 -11.4 C0.4 -12.6 1.1 -14.5 2.4 -13.6 C5.8 -11 4.2 -4.5 0 0 Z" fill="url(#sp)" stroke="#FFF5F9" stroke-width="0.7" transform="rotate(144)"/><path d="M0 0 C-4.2 -4.5 -5.8 -11 -2.4 -13.6 C-1.1 -14.5 -0.4 -12.6 0 -11.4 C0.4 -12.6 1.1 -14.5 2.4 -13.6 C5.8 -11 4.2 -4.5 0 0 Z" fill="url(#sp)" stroke="#FFF5F9" stroke-width="0.7" transform="rotate(216)"/><path d="M0 0 C-4.2 -4.5 -5.8 -11 -2.4 -13.6 C-1.1 -14.5 -0.4 -12.6 0 -11.4 C0.4 -12.6 1.1 -14.5 2.4 -13.6 C5.8 -11 4.2 -4.5 0 0 Z" fill="url(#sp)" stroke="#FFF5F9" stroke-width="0.7" transform="rotate(288)"/><circle cx="0" cy="0" r="3.2" fill="#FFF3C4"/><circle cx="0" cy="0" r="1.8" fill="#EC6E9F"/></g></svg>`))

	thumbSVGSummer = core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><defs><radialGradient id="su" cx="36%" cy="32%" r="68%"><stop offset="0%" stop-color="#E6FFFF"/><stop offset="40%" stop-color="#4CE0F0"/><stop offset="84%" stop-color="#0A9EB8"/><stop offset="100%" stop-color="#076B8C"/></radialGradient></defs><path d="M16 3 C16 3 6.8 13.4 6.8 20.2 A9.2 9.2 0 0 0 25.2 20.2 C25.2 13.4 16 3 16 3 Z" fill="url(#su)" stroke="#E8FCFF" stroke-width="1.3"/><ellipse cx="12.8" cy="17.2" rx="2.1" ry="4.1" transform="rotate(-18 12.8 17.2)" fill="#FFFFFF" opacity="0.78"/><path d="M12.4 23.4 A4.6 4.6 0 0 0 19.8 23.6" fill="none" stroke="#CFFAFE" stroke-width="1.5" stroke-linecap="round" opacity="0.9"/><circle cx="22.8" cy="10.2" r="1.5" fill="#FFFFFF" opacity="0.92"/></svg>`))

	thumbSVGAutumn = core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><defs><linearGradient id="au" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#FFD166"/><stop offset="48%" stop-color="#EA6634"/><stop offset="100%" stop-color="#B92B1E"/></linearGradient></defs><path d="M16 2.5 L18.8 10 L26.5 7.8 L21.6 14.4 L28.5 18.2 L20.4 20.2 L22 26.8 L16 22.6 L10 26.8 L11.6 20.2 L3.5 18.2 L10.4 14.4 L5.5 7.8 L13.2 10 Z" fill="url(#au)" stroke="#FFF3DF" stroke-width="1.15" stroke-linejoin="round"/><path d="M16 6.5 L16 25 M16 15.5 L23 11.5 M16 15.5 L9 11.5 M16 18.5 L23.5 18 M16 18.5 L8.5 18" stroke="#FFF4CC" stroke-width="0.95" stroke-linecap="round" opacity="0.88"/></svg>`))

	thumbSVGWinter = core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><defs><linearGradient id="wi" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#FFFFFF"/><stop offset="52%" stop-color="#A8DCFF"/><stop offset="100%" stop-color="#4A9BF6"/></linearGradient></defs><g transform="translate(16 16)" stroke="url(#wi)" stroke-linecap="round" fill="none"><g><line x1="0" y1="0" x2="0" y2="-13" stroke-width="2.1"/><path d="M-3.2 -8.2 L0 -5.6 L3.2 -8.2" stroke-width="1.4"/><path d="M-2.2 -11.4 L0 -9.6 L2.2 -11.4" stroke-width="1.2"/></g><g transform="rotate(60)"><line x1="0" y1="0" x2="0" y2="-13" stroke-width="2.1"/><path d="M-3.2 -8.2 L0 -5.6 L3.2 -8.2" stroke-width="1.4"/><path d="M-2.2 -11.4 L0 -9.6 L2.2 -11.4" stroke-width="1.2"/></g><g transform="rotate(120)"><line x1="0" y1="0" x2="0" y2="-13" stroke-width="2.1"/><path d="M-3.2 -8.2 L0 -5.6 L3.2 -8.2" stroke-width="1.4"/><path d="M-2.2 -11.4 L0 -9.6 L2.2 -11.4" stroke-width="1.2"/></g><g transform="rotate(180)"><line x1="0" y1="0" x2="0" y2="-13" stroke-width="2.1"/><path d="M-3.2 -8.2 L0 -5.6 L3.2 -8.2" stroke-width="1.4"/><path d="M-2.2 -11.4 L0 -9.6 L2.2 -11.4" stroke-width="1.2"/></g><g transform="rotate(240)"><line x1="0" y1="0" x2="0" y2="-13" stroke-width="2.1"/><path d="M-3.2 -8.2 L0 -5.6 L3.2 -8.2" stroke-width="1.4"/><path d="M-2.2 -11.4 L0 -9.6 L2.2 -11.4" stroke-width="1.2"/></g><g transform="rotate(300)"><line x1="0" y1="0" x2="0" y2="-13" stroke-width="2.1"/><path d="M-3.2 -8.2 L0 -5.6 L3.2 -8.2" stroke-width="1.4"/><path d="M-2.2 -11.4 L0 -9.6 L2.2 -11.4" stroke-width="1.2"/></g><polygon points="0,-4.4 3.8,-2.2 3.8,2.2 0,4.4 -3.8,2.2 -3.8,-2.2" fill="#FFFFFF" stroke="#5EA9F8" stroke-width="1.15"/></g></svg>`))

	thumbSVGCustom = core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><defs><linearGradient id="cu" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#FFFFFF"/><stop offset="55%" stop-color="#FCE7F3"/><stop offset="100%" stop-color="#C4B5FD"/></linearGradient></defs><path d="M16 3 L19.2 12.8 L29 16 L19.2 19.2 L16 29 L12.8 19.2 L3 16 L12.8 12.8 Z" fill="url(#cu)" stroke="#FFFFFF" stroke-width="1.1" stroke-linejoin="round"/><circle cx="16" cy="16" r="2.4" fill="currentColor"/></svg>`))
)

func isLegacyCustomThemeID(raw string) bool {
	switch strings.TrimSpace(raw) {
	case "custom", "custom-full", "custom-soft":
		return true
	default:
		return false
	}
}

func normalizeThemeID(raw string) themeID {
	switch strings.TrimSpace(raw) {
	case "spring", "spring-full", "spring-soft":
		return themeSpring
	case "summer", "summer-full", "summer-soft":
		return themeSummer
	case "autumn", "autumn-full", "autumn-soft":
		return themeAutumn
	case "winter", "winter-full", "winter-soft":
		return themeWinter
	default:
		return themeDefault
	}
}

func clampThemeFrost(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func (s settings) frostLevel() int {
	if s.ThemeFrost == nil {
		return defaultThemeFrost
	}
	return clampThemeFrost(*s.ThemeFrost)
}

func seasonForTheme(id themeID) themeSeason {
	switch id {
	case themeSpring:
		return seasonSpring
	case themeSummer:
		return seasonSummer
	case themeAutumn:
		return seasonAutumn
	case themeWinter:
		return seasonWinter
	default:
		return seasonNone
	}
}

func themeBackdropBytes(season themeSeason, dark, portrait bool) []byte {
	if season == seasonNone || season == seasonCustom {
		return nil
	}
	return cachedThemeArtwork("themes/" + string(season) + "_" + themeBackdropVariant(dark, portrait) + ".jpg")
}

func themeBackdropMode(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

func themeBackdropVariant(dark, portrait bool) string {
	orientation := "wide"
	if portrait {
		orientation = "tall"
	}
	return themeBackdropMode(dark) + "_" + orientation
}

func cachedThemeArtwork(path string) []byte {
	if data, ok := themeArtworkCache.Load(path); ok {
		return data.([]byte)
	}
	data, err := embeddedThemeBackdrops.ReadFile(path)
	if err != nil {
		return nil
	}
	cached, _ := themeArtworkCache.LoadOrStore(path, data)
	return cached.([]byte)
}

func seasonThumbSVG(season themeSeason) *core.SVG {
	switch season {
	case seasonSpring:
		return thumbSVGSpring
	case seasonSummer:
		return thumbSVGSummer
	case seasonAutumn:
		return thumbSVGAutumn
	case seasonWinter:
		return thumbSVGWinter
	case seasonCustom:
		return thumbSVGCustom
	default:
		return nil
	}
}

func mustParseGradients(css string) []core.Gradient {
	if css == "" {
		return nil
	}
	gs, err := core.ParseGradients(css)
	if err != nil {
		return nil
	}
	return gs
}

func scrimGradientsFor(bgHex uint32, dark bool) []core.Gradient {
	r := (bgHex >> 16) & 0xff
	g := (bgHex >> 8) & 0xff
	b := bgHex & 0xff
	if dark {
		return mustParseGradients(fmt.Sprintf(
			"linear-gradient(180deg, rgba(%d,%d,%d,0.06) 0%%, rgba(%d,%d,%d,0.18) 55%%, rgba(%d,%d,%d,0.34) 100%%)",
			r, g, b, r, g, b, r, g, b,
		))
	}
	return mustParseGradients(fmt.Sprintf(
		"linear-gradient(180deg, rgba(%d,%d,%d,0.04) 0%%, rgba(%d,%d,%d,0.14) 55%%, rgba(%d,%d,%d,0.28) 100%%)",
		r, g, b, r, g, b, r, g, b,
	))
}

func defaultPalette(dark bool) palette {
	if dark {
		return palette{
			dark:        true,
			themeID:     themeDefault,
			bg:          core.RGB(0x141416),
			sidebar:     core.RGB(0x1c1c1f),
			surface:     core.RGB(0x232327),
			playerBar:   core.RGB(0x141416),
			popupBg:     core.RGB(0x2b2b2e),
			popupBorder: core.RGBA(0xffffff, 0.14),
			navActive:   core.RGBA(0xffffff, 0.10),
			text:        core.RGB(0xf5f5f7),
			muted:       core.RGBA(0xebebf5, 0.56),
			faint:       core.RGBA(0xebebf5, 0.30),
			hairline:    core.RGBA(0xffffff, 0.07),
			hover:       core.RGBA(0xffffff, 0.06),
			press:       core.RGBA(0xffffff, 0.10),
			accent:      core.RGB(0xf45058),
			accentEnd:   core.RGB(0xff8086),
			accentSoft:  core.RGBA(0xf45058, 0.14),
			onAccent:    core.RGB(0xffffff),
			cardShade:   core.RGBA(0x000000, 0.45),
			white:       core.RGB(0xffffff),
			trayBg:      core.Color(0),
			trayBorder:  core.Color(0),
		}
	}
	return palette{
		themeID:     themeDefault,
		bg:          core.RGB(0xffffff),
		sidebar:     core.RGB(0xf4f4f6),
		surface:     core.RGB(0xf4f4f6),
		playerBar:   core.RGB(0xffffff),
		popupBg:     core.RGB(0xf6f6f6),
		popupBorder: core.RGBA(0x000000, 0.12),
		navActive:   core.RGBA(0x000000, 0.08),
		text:        core.RGB(0x1d1d1f),
		muted:       core.RGBA(0x3c3c43, 0.62),
		faint:       core.RGBA(0x3c3c43, 0.32),
		hairline:    core.RGBA(0x000000, 0.07),
		hover:       core.RGBA(0x000000, 0.04),
		press:       core.RGBA(0x000000, 0.08),
		accent:      core.RGB(0xe2333c),
		accentEnd:   core.RGB(0xff6b6b),
		accentSoft:  core.RGBA(0xe2333c, 0.09),
		onAccent:    core.RGB(0xffffff),
		cardShade:   core.RGBA(0x000000, 0.16),
		white:       core.RGB(0xffffff),
		trayBg:      core.Color(0),
		trayBorder:  core.Color(0),
	}
}

func customAccentPair(seed core.Color, dark bool) (accent, accentEnd, onAccent core.Color) {
	if seed == 0 {
		if dark {
			return core.RGB(0x8b9dff), core.RGB(0xd8b4fe), core.RGB(0x111526)
		}
		return core.RGB(0x6366f1), core.RGB(0xa855f7), core.RGB(0xffffff)
	}
	r, g, b, _ := seed.Components()
	h, s, v := hsv(r, g, b)
	if s < 0.32 {
		s = 0.48
	}
	if dark {
		accent = hsvColor(h, min(0.76, max(0.46, s)), max(0.84, min(0.96, v+0.2)))
		accentEnd = hsvColor(math.Mod(h+32, 360), min(0.70, max(0.42, s*0.9)), 0.94)
		onAccent = core.RGB(0x0d131a)
	} else {
		accent = hsvColor(h, min(0.82, max(0.54, s)), min(0.74, max(0.52, v)))
		accentEnd = hsvColor(math.Mod(h+28, 360), min(0.76, max(0.48, s*0.95)), min(0.86, max(0.64, v+0.12)))
		onAccent = core.RGB(0xffffff)
	}
	return accent, accentEnd, onAccent
}

func resolveThemePalette(id themeID, dark, portrait, useCustomBackdrop bool, customURL string, customAccent core.Color, frostLevel int) palette {
	id = normalizeThemeID(string(id))
	frostLevel = clampThemeFrost(frostLevel)
	season := seasonForTheme(id)
	if useCustomBackdrop && customURL != "" {
		season = seasonCustom
	}
	if season == seasonNone {
		p := defaultPalette(dark)
		p.frostLevel = frostLevel
		return p
	}

	p := defaultPalette(dark)
	p.themeID = id
	p.season = season
	p.themed = true
	p.frostLevel = frostLevel
	p.thumbSVG = seasonThumbSVG(season)
	p.crestSVG = p.thumbSVG

	f := float32(frostLevel) / 100.0
	sidebarA := 0.40 + 0.24*f
	barA := 0.44 + 0.26*f
	surfaceA := 0.40 + 0.24*f
	trayA := 0.14 + 0.44*f
	trayBorderA := 0.18 + 0.54*f
	if dark {
		trayBorderA = 0.06 + 0.16*f
	}

	var bgHex uint32
	switch season {
	case seasonSpring:
		if !dark {
			bgHex = 0xfffafc
			p.bg = core.RGB(bgHex)
			p.sidebar = core.RGBA(0xfff6fa, sidebarA)
			p.playerBar = core.RGBA(0xfff8fb, barA)
			p.surface = core.RGBA(0xffffff, surfaceA)
			p.popupBg = core.RGBA(0xfff8fb, 0.94)
			p.popupBorder = core.RGBA(0xe25c90, 0.18)
			p.navActive = core.RGBA(0xe25c90, 0.16)
			p.navActiveBorder = core.RGBA(0xffffff, 0.65)
			p.text = core.RGB(0x261822)
			p.muted = core.RGBA(0x442a3a, 0.78)
			p.faint = core.RGBA(0x442a3a, 0.50)
			p.hairline = core.RGBA(0xd66a94, 0.14)
			p.hover = core.RGBA(0xe25c90, 0.08)
			p.press = core.RGBA(0xe25c90, 0.14)
			p.accent = core.RGB(0xe25c90)
			p.accentEnd = core.RGB(0xf7a2c4)
			p.accentSoft = core.RGBA(0xe25c90, 0.14)
			p.onAccent = core.RGB(0xffffff)
			p.trayBg = core.RGBA(0xfffbfd, trayA)
			p.trayBorder = core.RGBA(0xffffff, trayBorderA)
			p.textShadow = core.RGBA(0xffffff, 0.65)
		} else {
			bgHex = 0x161424
			p.bg = core.RGB(bgHex)
			p.sidebar = core.RGBA(0x1a172a, sidebarA)
			p.playerBar = core.RGBA(0x141222, barA)
			p.surface = core.RGBA(0x241f38, surfaceA)
			p.popupBg = core.RGBA(0x1e1a2f, 0.94)
			p.popupBorder = core.RGBA(0xf799bf, 0.20)
			p.navActive = core.RGBA(0xf799bf, 0.20)
			p.navActiveBorder = core.RGBA(0xffffff, 0.16)
			p.text = core.RGB(0xfbf5f9)
			p.muted = core.RGBA(0xebd9e6, 0.78)
			p.faint = core.RGBA(0xebd9e6, 0.48)
			p.hairline = core.RGBA(0xf5b3cf, 0.15)
			p.hover = core.RGBA(0xf799bf, 0.10)
			p.press = core.RGBA(0xf799bf, 0.18)
			p.accent = core.RGB(0xf799bf)
			p.accentEnd = core.RGB(0xffc3dc)
			p.accentSoft = core.RGBA(0xf799bf, 0.18)
			p.onAccent = core.RGB(0x28101c)
			p.trayBg = core.RGBA(0x171426, trayA)
			p.trayBorder = core.RGBA(0xffffff, trayBorderA)
			p.textShadow = core.RGBA(0x000000, 0.55)
		}
	case seasonSummer:
		if !dark {
			bgHex = 0xf7fcff
			p.bg = core.RGB(bgHex)
			p.sidebar = core.RGBA(0xeefaff, sidebarA)
			p.playerBar = core.RGBA(0xf4fcff, barA)
			p.surface = core.RGBA(0xffffff, surfaceA)
			p.popupBg = core.RGBA(0xf2fbff, 0.94)
			p.popupBorder = core.RGBA(0x0ba3b8, 0.18)
			p.navActive = core.RGBA(0x0ba3b8, 0.18)
			p.navActiveBorder = core.RGBA(0xffffff, 0.65)
			p.text = core.RGB(0x0c2332)
			p.muted = core.RGBA(0x103246, 0.78)
			p.faint = core.RGBA(0x103246, 0.50)
			p.hairline = core.RGBA(0x0ba3b8, 0.15)
			p.hover = core.RGBA(0x0ba3b8, 0.08)
			p.press = core.RGBA(0x0ba3b8, 0.14)
			p.accent = core.RGB(0x0ba3b8)
			p.accentEnd = core.RGB(0x38bdf8)
			p.accentSoft = core.RGBA(0x0ba3b8, 0.15)
			p.onAccent = core.RGB(0xffffff)
			p.trayBg = core.RGBA(0xf5fcff, trayA)
			p.trayBorder = core.RGBA(0xffffff, trayBorderA)
			p.textShadow = core.RGBA(0xffffff, 0.70)
		} else {
			bgHex = 0x091420
			p.bg = core.RGB(bgHex)
			p.sidebar = core.RGBA(0x0a1828, sidebarA)
			p.playerBar = core.RGBA(0x081422, barA)
			p.surface = core.RGBA(0x102438, surfaceA)
			p.popupBg = core.RGBA(0x0d2034, 0.94)
			p.popupBorder = core.RGBA(0x3ce0ec, 0.20)
			p.navActive = core.RGBA(0x3ce0ec, 0.22)
			p.navActiveBorder = core.RGBA(0xffffff, 0.16)
			p.text = core.RGB(0xf0faff)
			p.muted = core.RGBA(0xccecfa, 0.78)
			p.faint = core.RGBA(0xccecfa, 0.48)
			p.hairline = core.RGBA(0x68d4ee, 0.16)
			p.hover = core.RGBA(0x3ce0ec, 0.10)
			p.press = core.RGBA(0x3ce0ec, 0.18)
			p.accent = core.RGB(0x3ce0ec)
			p.accentEnd = core.RGB(0x7cc4fa)
			p.accentSoft = core.RGBA(0x3ce0ec, 0.18)
			p.onAccent = core.RGB(0x06202a)
			p.trayBg = core.RGBA(0x081422, trayA)
			p.trayBorder = core.RGBA(0xffffff, trayBorderA)
			p.textShadow = core.RGBA(0x000000, 0.58)
		}
	case seasonAutumn:
		if !dark {
			bgHex = 0xfdf9f4
			p.bg = core.RGB(bgHex)
			p.sidebar = core.RGBA(0xfdf5ec, sidebarA)
			p.playerBar = core.RGBA(0xfef8f0, barA)
			p.surface = core.RGBA(0xfffaf5, surfaceA)
			p.popupBg = core.RGBA(0xfef7ef, 0.94)
			p.popupBorder = core.RGBA(0xc93e2d, 0.18)
			p.navActive = core.RGBA(0xc93e2d, 0.17)
			p.navActiveBorder = core.RGBA(0xffffff, 0.60)
			p.text = core.RGB(0x281812)
			p.muted = core.RGBA(0x482a1e, 0.78)
			p.faint = core.RGBA(0x482a1e, 0.50)
			p.hairline = core.RGBA(0x9a4a2c, 0.15)
			p.hover = core.RGBA(0xc93e2d, 0.08)
			p.press = core.RGBA(0xc93e2d, 0.14)
			p.accent = core.RGB(0xc93e2d)
			p.accentEnd = core.RGB(0xf5b041)
			p.accentSoft = core.RGBA(0xc93e2d, 0.14)
			p.onAccent = core.RGB(0xffffff)
			p.trayBg = core.RGBA(0xfef9f3, trayA)
			p.trayBorder = core.RGBA(0xffffff, trayBorderA)
			p.textShadow = core.RGBA(0xfff8f0, 0.68)
		} else {
			bgHex = 0x181114
			p.bg = core.RGB(bgHex)
			p.sidebar = core.RGBA(0x22161c, sidebarA)
			p.playerBar = core.RGBA(0x1a1116, barA)
			p.surface = core.RGBA(0x301e26, surfaceA)
			p.popupBg = core.RGBA(0x26181e, 0.94)
			p.popupBorder = core.RGBA(0xf47656, 0.20)
			p.navActive = core.RGBA(0xf47656, 0.22)
			p.navActiveBorder = core.RGBA(0xffffff, 0.16)
			p.text = core.RGB(0xfdf5ee)
			p.muted = core.RGBA(0xf4daca, 0.78)
			p.faint = core.RGBA(0xf4daca, 0.48)
			p.hairline = core.RGBA(0xf5a880, 0.16)
			p.hover = core.RGBA(0xf47656, 0.10)
			p.press = core.RGBA(0xf47656, 0.18)
			p.accent = core.RGB(0xf47656)
			p.accentEnd = core.RGB(0xf6c162)
			p.accentSoft = core.RGBA(0xf47656, 0.18)
			p.onAccent = core.RGB(0x2a0f0a)
			p.trayBg = core.RGBA(0x1b1216, trayA)
			p.trayBorder = core.RGBA(0xffffff, trayBorderA)
			p.textShadow = core.RGBA(0x000000, 0.58)
		}
	case seasonWinter:
		if !dark {
			bgHex = 0xf7faff
			p.bg = core.RGB(bgHex)
			p.sidebar = core.RGBA(0xecf5ff, sidebarA)
			p.playerBar = core.RGBA(0xf4f9ff, barA)
			p.surface = core.RGBA(0xffffff, surfaceA)
			p.popupBg = core.RGBA(0xf4f9ff, 0.94)
			p.popupBorder = core.RGBA(0x3b82f6, 0.18)
			p.navActive = core.RGBA(0x3b82f6, 0.18)
			p.navActiveBorder = core.RGBA(0xffffff, 0.65)
			p.text = core.RGB(0x102038)
			p.muted = core.RGBA(0x203a60, 0.78)
			p.faint = core.RGBA(0x203a60, 0.50)
			p.hairline = core.RGBA(0x3b6ebc, 0.15)
			p.hover = core.RGBA(0x3b82f6, 0.08)
			p.press = core.RGBA(0x3b82f6, 0.14)
			p.accent = core.RGB(0x3b82f6)
			p.accentEnd = core.RGB(0x93c5fd)
			p.accentSoft = core.RGBA(0x3b82f6, 0.14)
			p.onAccent = core.RGB(0xffffff)
			p.trayBg = core.RGBA(0xf6faff, trayA)
			p.trayBorder = core.RGBA(0xffffff, trayBorderA)
			p.textShadow = core.RGBA(0xffffff, 0.70)
		} else {
			bgHex = 0x0b1322
			p.bg = core.RGB(bgHex)
			p.sidebar = core.RGBA(0x0e182a, sidebarA)
			p.playerBar = core.RGBA(0x0b1424, barA)
			p.surface = core.RGBA(0x14243a, surfaceA)
			p.popupBg = core.RGBA(0x101e34, 0.94)
			p.popupBorder = core.RGBA(0x63b3f6, 0.20)
			p.navActive = core.RGBA(0x63b3f6, 0.22)
			p.navActiveBorder = core.RGBA(0xffffff, 0.16)
			p.text = core.RGB(0xf2f8ff)
			p.muted = core.RGBA(0xd0e4fa, 0.78)
			p.faint = core.RGBA(0xd0e4fa, 0.48)
			p.hairline = core.RGBA(0x93c5fd, 0.16)
			p.hover = core.RGBA(0x63b3f6, 0.10)
			p.press = core.RGBA(0x63b3f6, 0.18)
			p.accent = core.RGB(0x63b3f6)
			p.accentEnd = core.RGB(0x73f0de)
			p.accentSoft = core.RGBA(0x63b3f6, 0.18)
			p.onAccent = core.RGB(0x08182c)
			p.trayBg = core.RGBA(0x0a1424, trayA)
			p.trayBorder = core.RGBA(0xffffff, trayBorderA)
			p.textShadow = core.RGBA(0x000000, 0.58)
		}
	case seasonCustom:
		acc, accEnd, onAcc := customAccentPair(customAccent, dark)
		if !dark {
			bgHex = 0xfafbfc
			p.bg = core.RGB(bgHex)
			p.sidebar = core.RGBA(0xf8f9fb, sidebarA)
			p.playerBar = core.RGBA(0xfafbfc, barA)
			p.surface = core.RGBA(0xffffff, surfaceA)
			p.popupBg = core.RGBA(0xfafbfc, 0.94)
			p.popupBorder = acc.Faded(0.20)
			p.navActive = acc.Faded(0.18)
			p.navActiveBorder = core.RGBA(0xffffff, 0.62)
			p.text = core.RGB(0x181c22)
			p.muted = core.RGBA(0x28303b, 0.78)
			p.faint = core.RGBA(0x28303b, 0.50)
			p.hairline = acc.Faded(0.15)
			p.hover = acc.Faded(0.08)
			p.press = acc.Faded(0.14)
			p.accent = acc
			p.accentEnd = accEnd
			p.accentSoft = acc.Faded(0.15)
			p.onAccent = onAcc
			p.trayBg = core.RGBA(0xfafbfc, trayA)
			p.trayBorder = core.RGBA(0xffffff, trayBorderA)
			p.textShadow = core.RGBA(0xffffff, 0.68)
		} else {
			bgHex = 0x101318
			p.bg = core.RGB(bgHex)
			p.sidebar = core.RGBA(0x13171e, sidebarA)
			p.playerBar = core.RGBA(0x10141b, barA)
			p.surface = core.RGBA(0x1d232d, surfaceA)
			p.popupBg = core.RGBA(0x181d26, 0.94)
			p.popupBorder = acc.Faded(0.22)
			p.navActive = acc.Faded(0.22)
			p.navActiveBorder = core.RGBA(0xffffff, 0.16)
			p.text = core.RGB(0xf4f7fb)
			p.muted = core.RGBA(0xdbe3ee, 0.78)
			p.faint = core.RGBA(0xdbe3ee, 0.48)
			p.hairline = acc.Faded(0.18)
			p.hover = acc.Faded(0.10)
			p.press = acc.Faded(0.18)
			p.accent = acc
			p.accentEnd = accEnd
			p.accentSoft = acc.Faded(0.18)
			p.onAccent = onAcc
			p.trayBg = core.RGBA(0x0f1319, trayA)
			p.trayBorder = core.RGBA(0xffffff, trayBorderA)
			p.textShadow = core.RGBA(0x000000, 0.58)
		}
		p.backdropURL = customURL
	}

	if season != seasonCustom {
		p.backdropBytes = themeBackdropBytes(season, dark, portrait)
	}
	p.scrimGradients = scrimGradientsFor(bgHex, dark)
	return p
}

func (p palette) hasBackdrop() bool {
	return p.themed && (len(p.backdropBytes) > 0 || p.backdropURL != "")
}

func (p palette) frostFilters(radius core.Points) []core.Filter {
	if !p.hasBackdrop() || p.frostLevel <= 0 {
		return nil
	}
	scale := 0.20 + 1.25*(float32(p.frostLevel)/100.0)
	return []core.Filter{core.Blur(radius * core.Points(scale))}
}

func (p palette) accentGradient(angle float32) []core.Gradient {
	if p.accentEnd == 0 {
		return nil
	}
	return []core.Gradient{core.LinearGradient(angle, p.accent, p.accentEnd)}
}

func (p palette) contentSurfaceBg() core.Color {
	if p.hasBackdrop() {
		return core.Transparent
	}
	return p.bg
}

// themeBackdropLayer renders the window-wide seasonal or custom backdrop and
// its readability scrim beneath the UI shell.
func (a *app) themeBackdropLayer(p palette) core.Node {
	if !p.hasBackdrop() {
		return core.Group{}
	}
	src := core.ImageSource{Data: p.backdropBytes}
	if p.backdropURL != "" {
		src = imageSource(p.backdropURL)
	}
	layers := []core.Node{
		core.Image{
			Source:     src,
			ResizeMode: core.Cover,
			Style:      core.Style{Width: core.Pct(100), Height: core.Pct(100), ObjectPosition: p.backdropPosition},
		},
	}
	if len(p.backdropForeground) != 0 {
		layers = append(layers, p.seasonalForegroundImage("theme-foreground", 176, 8))
	}
	layers = append(layers, core.View{
		Style: core.Style{
			Position:  core.Absolute,
			Top:       core.Pt(0),
			Right:     core.Pt(0),
			Bottom:    core.Pt(0),
			Left:      core.Pt(0),
			Gradients: p.scrimGradients,
		},
	})
	return core.View{
		TestID:        "theme-backdrop",
		PointerEvents: core.PointerEventsNone,
		Style: core.Style{
			Position:      core.Absolute,
			Top:           core.Pt(0),
			Right:         core.Pt(0),
			Bottom:        core.Pt(0),
			Left:          core.Pt(0),
			ZIndex:        0,
			Overflow:      core.Hidden,
			PointerEvents: core.PointerEventsNone,
		},
		Children: layers,
	}
}

func (p palette) seasonalForegroundImage(testID string, width, top core.Points) core.Image {
	style := core.Style{
		Position:      core.Absolute,
		Top:           core.Pt(top),
		Right:         core.Pt(0),
		Width:         core.Pt(width),
		Height:        core.Pt(width * 3 / 4),
		PointerEvents: core.PointerEventsNone,
	}
	if p.season == seasonWinter && !p.dark {
		style.Filters = []core.Filter{core.Saturate(0.38), core.Brightness(1.29)}
	}
	return core.Image{
		TestID:     testID,
		Source:     core.ImageSource{Data: p.backdropForeground},
		ResizeMode: core.Contain,
		Style:      style,
	}
}

func (a *app) applyTheme(cx *core.Scope) {
	if cx == nil {
		return
	}
	customURL, customAccent := a.customThemeInfo()
	frost := a.set.frostLevel()
	light := resolveThemePalette(normalizeThemeID(a.set.Theme), false, false, a.set.UseCustomBackdrop, customURL, customAccent, frost)
	dark := resolveThemePalette(normalizeThemeID(a.set.Theme), true, false, a.set.UseCustomBackdrop, customURL, customAccent, frost)
	t := core.DefaultTheme()
	t.Light.Accent, t.Light.AccentText = light.accent, light.onAccent
	t.Light.Focus, t.Light.Selection = light.accent.Faded(0.35), light.accent.Faded(0.22)
	t.Dark.Accent, t.Dark.AccentText = dark.accent, dark.onAccent
	t.Dark.Focus, t.Dark.Selection = dark.accent.Faded(0.38), dark.accent.Faded(0.25)
	cx.SetTheme(t)
}

func (a *app) notifyThemeChanged() {
	update := func() {
		a.applyTheme(a.cx)
		if a.themeRev != nil {
			a.themeRev.Update(func(n int) int { return n + 1 })
		}
		a.bump()
	}
	if a.cx != nil {
		a.cx.Batch(update)
		return
	}
	update()
}

func (a *app) selectTheme(id themeID) {
	id = normalizeThemeID(string(id))
	a.set.Theme = string(id)
	a.set.UseCustomBackdrop = false
	a.set.save()
	a.notifyThemeChanged()
}

func (a *app) setThemeFrost(level int) {
	clamped := clampThemeFrost(level)
	if a.set.ThemeFrost != nil && *a.set.ThemeFrost == clamped {
		return
	}
	a.set.ThemeFrost = &clamped
	a.set.save()
	a.notifyThemeChanged()
}

func (a *app) activateCustomThemeBackground() {
	if !a.hasCustomThemeImage() {
		a.pickCustomThemeBackground()
		return
	}
	a.set.UseCustomBackdrop = true
	a.set.save()
	a.notifyThemeChanged()
}
