package app

import "github.com/nsgo-dev/nsgo/core"

func applyDesktopSeasonBackdrop(p *palette, portrait bool) {
	directory := "themes/" + string(p.season) + "/"
	switch p.season {
	case seasonSpring, seasonAutumn:
		foreground := seasonalForegroundBytes(p.season, p.dark)
		sky := cachedThemeArtwork(directory + themeBackdropVariant(p.dark, portrait) + ".jpg")
		if len(foreground) != 0 && len(sky) != 0 {
			p.backdropForeground, p.backdropBytes = foreground, sky
		}
	case seasonSummer, seasonWinter:
		p.backdropForeground = seasonalForegroundBytes(p.season, p.dark)
		// Keep the shoreline and snowy slope visible when the window gets wider.
		p.backdropPosition.X = core.PositionEnd
		if !portrait {
			p.backdropPosition.Y = core.PositionEnd
			if wide := cachedThemeArtwork(directory + themeBackdropVariant(p.dark, false) + ".jpg"); len(wide) != 0 {
				p.backdropBytes = wide
			}
		}
	}
}

func seasonalForegroundBytes(season themeSeason, dark bool) []byte {
	switch season {
	case seasonSpring, seasonAutumn:
		return cachedThemeArtwork("themes/" + string(season) + "/branch.png")
	case seasonSummer:
		return cachedThemeArtwork("themes/summer/sun_" + themeBackdropMode(dark) + ".png")
	case seasonWinter:
		return cachedThemeArtwork("themes/winter/snowflakes.png")
	default:
		return nil
	}
}
