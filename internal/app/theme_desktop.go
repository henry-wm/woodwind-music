package app

import "github.com/nsgo-dev/nsgo/core"

func applyDesktopSeasonBackdrop(p *palette, portrait bool) {
	directory := "themes/" + string(p.season) + "/"
	switch p.season {
	case seasonSpring, seasonAutumn:
		foreground := cachedThemeArtwork(directory + "branch.png")
		sky := cachedThemeArtwork(directory + themeBackdropVariant(p.dark, portrait) + ".jpg")
		if len(foreground) != 0 && len(sky) != 0 {
			p.backdropForeground, p.backdropBytes = foreground, sky
		}
	case seasonSummer, seasonWinter:
		foreground := "snowflakes.png"
		if p.season == seasonSummer {
			foreground = "sun_light.png"
			if p.dark {
				foreground = "sun_dark.png"
			}
		}
		p.backdropForeground = cachedThemeArtwork(directory + foreground)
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
