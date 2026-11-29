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

//go:embed themes/autumn/branch_light.png
var autumnLightBranch []byte

//go:embed themes/autumn/branch_dark.png
var autumnDarkBranch []byte

func desktopAutumnBackdrop(dark, portrait bool) ([]byte, []byte) {
	wide, tall, branch := autumnLightWide, autumnLightTall, autumnLightBranch
	if dark {
		wide, tall, branch = autumnDarkWide, autumnDarkTall, autumnDarkBranch
	}
	if portrait {
		return tall, branch
	}
	return wide, branch
}
