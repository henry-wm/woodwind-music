package app

import (
	_ "embed"

	"github.com/nsgo-dev/nsgo/core"
)

//go:embed themes/autumn/light_wide.jpg
var autumnLightWide []byte

//go:embed themes/autumn/light_tall.jpg
var autumnLightTall []byte

//go:embed themes/autumn/dark_wide.jpg
var autumnDarkWide []byte

//go:embed themes/autumn/dark_tall.jpg
var autumnDarkTall []byte

//go:embed themes/autumn/branch_light.svg
var autumnLightBranchSource []byte

//go:embed themes/autumn/branch_dark.svg
var autumnDarkBranchSource []byte

var (
	autumnLightBranch = core.MustParseSVG(autumnLightBranchSource)
	autumnDarkBranch  = core.MustParseSVG(autumnDarkBranchSource)
)

func desktopAutumnBackdrop(dark, portrait bool) ([]byte, *core.SVG) {
	wide, tall, branch := autumnLightWide, autumnLightTall, autumnLightBranch
	if dark {
		wide, tall, branch = autumnDarkWide, autumnDarkTall, autumnDarkBranch
	}
	if portrait {
		return tall, branch
	}
	return wide, branch
}
