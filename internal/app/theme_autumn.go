package app

import _ "embed"

//go:embed themes/autumn/light_wide.jpg
var autumnLightWide []byte

//go:embed themes/autumn/light_tall.jpg
var autumnLightTall []byte

//go:embed themes/autumn/dark_wide.jpg
var autumnDarkWide []byte

//go:embed themes/autumn/dark_tall.jpg
var autumnDarkTall []byte

//go:embed themes/autumn/branch.png
var autumnBranch []byte

func desktopAutumnBackdrop(dark, portrait bool) ([]byte, []byte) {
	wide, tall := autumnLightWide, autumnLightTall
	if dark {
		wide, tall = autumnDarkWide, autumnDarkTall
	}
	if portrait {
		return tall, autumnBranch
	}
	return wide, autumnBranch
}
