// Command tray draws the Wood & Wind Music headphones and sculpted pine tree
// as a monochrome macOS menu bar template, supersampled at 2× of the menu
// bar's 18 points. Its proportions and curved boughs match icon/AppIcon.icon.
//
// Run it from the repository root:
//
//	go run ./icon/tray
//
// With -preview dir, it also writes the icon over light and dark menu bars,
// enlarged, to check by eye.
package main

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
)

type pt struct{ x, y float64 }

// Keep only the strong silhouettes at 18pt menu bar sizes; the two drifting
// leaves and multi-layer glass belong to the full-color application icon.
const fit = 15.6

func roundedBoxSDF(p, center, half pt, radius float64) float64 {
	qx := math.Abs(p.x-center.x) - half.x + radius
	qy := math.Abs(p.y-center.y) - half.y + radius
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - radius
}

// smoothUnion blends two signed distance fields with fillet radius k so the
// headband flows smoothly into the earcups just like icon/AppIcon.icon.
func smoothUnion(a, b, k float64) float64 {
	h := math.Max(k-math.Abs(a-b), 0) / k
	return math.Min(a, b) - h*h*k*0.25
}

func inside(p pt) bool {
	// Symmetric coordinates around x=9.
	dx := math.Abs(p.x - 9.0)

	// Headphone arch: centered elliptical band sweeping smoothly down to y=9.4.
	const rx, ry = 6.35, 6.95
	const cy = 9.4
	var archSDF float64
	if p.y <= cy {
		// Approximate distance to the ellipse (dx/rx)^2 + ((cy-y)/ry)^2 = 1.
		nx := dx / rx
		ny := (cy - p.y) / ry
		r := math.Hypot(nx, ny)
		// Scale distance by local average radius.
		archSDF = math.Abs(r-1.0)*((rx+ry)*0.5) - 0.72
	} else {
		// Short vertical stem meeting the earcup collar.
		archSDF = roundedBoxSDF(pt{dx, p.y}, pt{rx, cy + 0.5}, pt{0.72, 0.7}, 0.1)
	}

	// Plump capsule earcups matching AppIcon.icon proportions.
	cupSDF := roundedBoxSDF(pt{dx, p.y}, pt{6.45, 11.9}, pt{1.65, 2.65}, 1.55)
	if smoothUnion(archSDF, cupSDF, 0.55) <= 0 {
		return true
	}

	// Sculpted 3-tier pine tree with gentle concave boughs and flared trunk.
	// Trunk: y in [13.5, 15.3], softly flaring toward base.
	if p.y >= 13.4 && p.y <= 15.35 {
		t := (p.y - 13.4) / (15.35 - 13.4)
		halfW := 0.52 + 0.34*t*t
		if dx <= halfW {
			return true
		}
	}

	// Three graceful concave-sided bough tiers with softly arched undersides.
	tiers := []struct {
		top, bottom, halfWidth, curve, arch float64
	}{
		{6.75, 9.75, 1.85, 0.22, 0.20},
		{8.90, 11.75, 2.55, 0.25, 0.26},
		{10.95, 13.90, 3.25, 0.26, 0.32},
	}
	for _, tier := range tiers {
		if p.y < tier.top || p.y > tier.bottom {
			continue
		}
		t := (p.y - tier.top) / (tier.bottom - tier.top)
		// Concave sweep from apex out to bough tips (slight power curve > 1).
		w := tier.halfWidth * math.Pow(t, 1.0+tier.curve)
		if dx <= w {
			// Gentle concave underside lifting slightly toward the trunk.
			edgeFrac := 1.0
			if tier.halfWidth > 0 {
				edgeFrac = math.Min(1.0, dx/tier.halfWidth)
			}
			bottomAtX := tier.bottom - tier.arch*(1.0-edgeFrac*edgeFrac)
			if p.y <= bottomAtX {
				return true
			}
		}
	}

	return false
}

// frame is the scale and offset from the square to the glyph, which fit
// the glyph's bounds to the square.
func frame() (scale float64, off pt) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for y := -2.0; y < 22.0; y += 0.02 {
		for x := -2.0; x < 22.0; x += 0.02 {
			if inside(pt{x, y}) {
				x0, y0, x1, y1 = math.Min(x0, x), math.Min(y0, y), math.Max(x1, x), math.Max(y1, y)
			}
		}
	}
	scale = fit / math.Max(x1-x0, y1-y0)
	return scale, pt{(x0+x1)/2 - 9/scale, (y0+y1)/2 - 9/scale}
}

// render draws the icon px pixels square, each pixel's alpha the share of
// 16×16 samples inside the glyph.
func render(px int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, px, px))
	s := float64(px) / 18
	k, off := frame()
	const n = 16
	for y := 0; y < px; y++ {
		for x := 0; x < px; x++ {
			hit := 0
			for j := 0; j < n; j++ {
				for i := 0; i < n; i++ {
					p := pt{(float64(x)+(float64(i)+0.5)/n)/s/k + off.x, (float64(y)+(float64(j)+0.5)/n)/s/k + off.y}
					if inside(p) {
						hit++
					}
				}
			}
			img.SetNRGBA(x, y, color.NRGBA{0, 0, 0, uint8(math.Round(float64(hit) * 255 / (n * n)))})
		}
	}
	return img
}

// preview puts the icon on a light menu bar and a dark one, tinted as
// macOS tints it, and enlarged with nearest pixels so each one shows.
func preview(icon *image.NRGBA, zoom int) *image.NRGBA {
	w := icon.Bounds().Dx()
	pad := w / 3
	side := w + 2*pad
	out := image.NewNRGBA(image.Rect(0, 0, side*2*zoom, side*zoom))
	grounds := []color.NRGBA{{236, 236, 238, 255}, {40, 40, 44, 255}}
	inks := []float64{0, 255}
	for g := range grounds {
		for y := 0; y < side; y++ {
			for x := 0; x < side; x++ {
				c := grounds[g]
				if ix, iy := x-pad, y-pad; ix >= 0 && iy >= 0 && ix < w && iy < w {
					a := float64(icon.NRGBAAt(ix, iy).A) / 255
					mix := func(v uint8) uint8 { return uint8(float64(v)*(1-a) + inks[g]*a) }
					c = color.NRGBA{mix(c.R), mix(c.G), mix(c.B), 255}
				}
				for dy := 0; dy < zoom; dy++ {
					for dx := 0; dx < zoom; dx++ {
						out.SetNRGBA((g*side+x)*zoom+dx, y*zoom+dy, c)
					}
				}
			}
		}
	}
	return out
}

func save(name string, img image.Image) {
	f, err := os.Create(name)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}

func main() {
	out := flag.String("o", "internal/app/tray/tray-template.png", "where to write the icon")
	dir := flag.String("preview", "", "a directory for previews")
	flag.Parse()
	icon := render(36)
	save(*out, icon)
	if *dir != "" {
		save(filepath.Join(*dir, "preview-2x.png"), preview(icon, 8))
		save(filepath.Join(*dir, "preview-1x.png"), preview(render(18), 12))
		save(filepath.Join(*dir, "preview-large.png"), preview(render(360), 1))
	}
}
