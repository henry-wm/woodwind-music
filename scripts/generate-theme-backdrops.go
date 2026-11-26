//go:build ignore

// Command generate-theme-backdrops renders 16 Makoto Shinkai-inspired
// scenic backdrop JPEGs (4 seasons x light/dark x landscape/portrait)
// into internal/app/themes/. Any generated image can later be replaced
// directly by a hand-crafted or AI-rendered 2K artwork without code changes.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sync"
)

type vec4 struct{ r, g, b, a float64 }

type canvas struct {
	w, h int
	pix  []float64 // r,g,b in [0,1], length w*h*3
}

func newCanvas(w, h int) *canvas {
	return &canvas{w: w, h: h, pix: make([]float64, w*h*3)}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func rgb(hex uint32) vec4 {
	return vec4{
		r: float64((hex>>16)&0xff) / 255.0,
		g: float64((hex>>8)&0xff) / 255.0,
		b: float64(hex&0xff) / 255.0,
		a: 1,
	}
}

func rgba(hex uint32, a float64) vec4 {
	c := rgb(hex)
	c.a = a
	return c
}

func lerpColor(a, b vec4, t float64) vec4 {
	t = clamp01(t)
	return vec4{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
		a: a.a + (b.a-a.a)*t,
	}
}

func (c *canvas) blendPixel(x, y int, col vec4, screen bool) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h || col.a <= 0 {
		return
	}
	idx := (y*c.w + x) * 3
	a := clamp01(col.a)
	dr, dg, db := c.pix[idx], c.pix[idx+1], c.pix[idx+2]
	if screen {
		sr := 1 - (1-dr)*(1-col.r*a)
		sg := 1 - (1-dg)*(1-col.g*a)
		sb := 1 - (1-db)*(1-col.b*a)
		c.pix[idx], c.pix[idx+1], c.pix[idx+2] = sr, sg, sb
		return
	}
	inv := 1 - a
	c.pix[idx] = dr*inv + col.r*a
	c.pix[idx+1] = dg*inv + col.g*a
	c.pix[idx+2] = db*inv + col.b*a
}

func (c *canvas) getPixel(x, y int) vec4 {
	if x < 0 {
		x = 0
	} else if x >= c.w {
		x = c.w - 1
	}
	if y < 0 {
		y = 0
	} else if y >= c.h {
		y = c.h - 1
	}
	idx := (y*c.w + x) * 3
	return vec4{c.pix[idx], c.pix[idx+1], c.pix[idx+2], 1}
}

func (c *canvas) fillVGradient(y0, y1 int, stops []struct {
	t float64
	c vec4
}) {
	if y0 < 0 {
		y0 = 0
	}
	if y1 > c.h {
		y1 = c.h
	}
	span := float64(max(1, y1-y0))
	for y := y0; y < y1; y++ {
		t := float64(y-y0) / span
		col := sampleStops(stops, t)
		for x := 0; x < c.w; x++ {
			c.blendPixel(x, y, col, false)
		}
	}
}

func sampleStops(stops []struct {
	t float64
	c vec4
}, t float64) vec4 {
	if len(stops) == 0 {
		return vec4{}
	}
	if t <= stops[0].t {
		return stops[0].c
	}
	for i := 1; i < len(stops); i++ {
		if t <= stops[i].t {
			f := (t - stops[i-1].t) / max(1e-6, stops[i].t-stops[i-1].t)
			return lerpColor(stops[i-1].c, stops[i].c, f)
		}
	}
	return stops[len(stops)-1].c
}

func (c *canvas) radialGlow(cx, cy, r float64, inner, outer vec4, screen bool) {
	if r <= 0 {
		return
	}
	x0 := max(0, int(math.Floor(cx-r)))
	x1 := min(c.w-1, int(math.Ceil(cx+r)))
	y0 := max(0, int(math.Floor(cy-r)))
	y1 := min(c.h-1, int(math.Ceil(cy+r)))
	invR := 1 / r
	for y := y0; y <= y1; y++ {
		dy := (float64(y) - cy) * invR
		dy2 := dy * dy
		for x := x0; x <= x1; x++ {
			dx := (float64(x) - cx) * invR
			d2 := dx*dx + dy2
			if d2 >= 1 {
				continue
			}
			d := math.Sqrt(d2)
			// Smooth cubic falloff
			t := d * d * (3 - 2*d)
			col := lerpColor(inner, outer, t)
			c.blendPixel(x, y, col, screen)
		}
	}
}

func (c *canvas) fillRect(x0, y0, w, h float64, col vec4, screen bool) {
	ix0 := max(0, int(math.Floor(x0)))
	iy0 := max(0, int(math.Floor(y0)))
	ix1 := min(c.w-1, int(math.Ceil(x0+w)))
	iy1 := min(c.h-1, int(math.Ceil(y0+h)))
	for y := iy0; y <= iy1; y++ {
		for x := ix0; x <= ix1; x++ {
			c.blendPixel(x, y, col, screen)
		}
	}
}

func (c *canvas) fillEllipse(cx, cy, rx, ry, rot float64, col vec4, screen bool) {
	rad := max(rx, ry) + 2
	x0 := max(0, int(math.Floor(cx-rad)))
	x1 := min(c.w-1, int(math.Ceil(cx+rad)))
	y0 := max(0, int(math.Floor(cy-rad)))
	y1 := min(c.h-1, int(math.Ceil(cy+rad)))
	cosR, sinR := math.Cos(-rot), math.Sin(-rot)
	invRx, invRy := 1/max(0.5, rx), 1/max(0.5, ry)
	for y := y0; y <= y1; y++ {
		dy := float64(y) - cy
		for x := x0; x <= x1; x++ {
			dx := float64(x) - cx
			lx := (dx*cosR - dy*sinR) * invRx
			ly := (dx*sinR + dy*cosR) * invRy
			d := math.Sqrt(lx*lx + ly*ly)
			if d >= 1.08 {
				continue
			}
			edge := clamp01((1.08 - d) / 0.16)
			cc := col
			cc.a *= edge
			c.blendPixel(x, y, cc, screen)
		}
	}
}

func (c *canvas) drawLine(x0, y0, x1, y1, width float64, col vec4, screen bool) {
	dx, dy := x1-x0, y1-y0
	dist := math.Hypot(dx, dy)
	steps := max(1, int(dist*1.4))
	r := width * 0.5
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		px := x0 + dx*t
		py := y0 + dy*t
		c.fillEllipse(px, py, r, r, 0, col, screen)
	}
}

func (c *canvas) fillPolygon(pts [][2]float64, col vec4, screen bool) {
	if len(pts) < 3 {
		return
	}
	minY, maxY := pts[0][1], pts[0][1]
	for _, p := range pts[1:] {
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	iy0 := max(0, int(math.Floor(minY)))
	iy1 := min(c.h-1, int(math.Ceil(maxY)))
	xs := make([]float64, 0, 16)
	for y := iy0; y <= iy1; y++ {
		fy := float64(y) + 0.5
		xs = xs[:0]
		n := len(pts)
		for i := 0; i < n; i++ {
			p1, p2 := pts[i], pts[(i+1)%n]
			if (p1[1] <= fy && p2[1] > fy) || (p2[1] <= fy && p1[1] > fy) {
				x := p1[0] + (fy-p1[1])*(p2[0]-p1[0])/(p2[1]-p1[1])
				xs = append(xs, x)
			}
		}
		// Insertion sort small slice
		for i := 1; i < len(xs); i++ {
			v := xs[i]
			j := i - 1
			for j >= 0 && xs[j] > v {
				xs[j+1] = xs[j]
				j--
			}
			xs[j+1] = v
		}
		for i := 0; i+1 < len(xs); i += 2 {
			xStart := max(0, int(math.Floor(xs[i])))
			xEnd := min(c.w-1, int(math.Ceil(xs[i+1])))
			for x := xStart; x <= xEnd; x++ {
				c.blendPixel(x, y, col, screen)
			}
		}
	}
}

func (c *canvas) drawRidge(horizon int, baseY, amp, freq float64, col vec4, rng *rand.Rand) {
	ph := rng.Float64() * 6.28
	for x := 0; x < c.w; x++ {
		fx := float64(x)
		topY := int(baseY - math.Sin(fx*freq+ph)*amp - math.Sin(fx*freq*2.3+1.4)*amp*0.36 - math.Cos(fx*freq*0.6)*amp*0.44)
		topY = max(0, topY)
		for y := topY; y < min(c.h, horizon+4); y++ {
			c.blendPixel(x, y, col, false)
		}
	}
}

func (c *canvas) paintCloudTower(puffs [][3]float64, dark bool) {
	// Cool shadow under-layer
	for _, p := range puffs {
		inner := rgba(0x84aedc, 0.56)
		if dark {
			inner = rgba(0x1c4070, 0.62)
		}
		c.radialGlow(p[0]-p[2]*0.16, p[1]+p[2]*0.20, p[2]*1.10, inner, rgba(0x84aedc, 0), false)
	}
	// Bright volumetric body
	for _, p := range puffs {
		inner := rgba(0xffffff, 0.94)
		outer := rgba(0xdcebfa, 0)
		if dark {
			inner = rgba(0x98d6ff, 0.52)
			outer = rgba(0x1a3860, 0)
		}
		c.radialGlow(p[0]+p[2]*0.12, p[1]-p[2]*0.12, p[2]*0.96, inner, outer, false)
	}
	// Sunlit silver-gold rim highlight
	for _, p := range puffs {
		inner := rgba(0xfffcee, 0.44)
		if dark {
			inner = rgba(0xc8f0ff, 0.20)
		}
		c.radialGlow(p[0]+p[2]*0.30, p[1]-p[2]*0.34, p[2]*0.54, inner, rgba(0xffffff, 0), true)
	}
}

func (c *canvas) paintWaterReflection(horizon int, tintTop, tintMid, tintBot vec4, shimmerX float64, shimmerCol vec4, dark bool, rng *rand.Rand) {
	waterH := c.h - horizon
	if waterH <= 0 {
		return
	}
	snap := make([]float64, len(c.pix))
	copy(snap, c.pix)
	src := &canvas{w: c.w, h: c.h, pix: snap}

	for y := 0; y < waterH; y++ {
		frac := float64(y) / float64(waterH)
		srcY := max(0, int(float64(horizon)-1-float64(y)*0.78))
		wave := math.Sin(float64(y)*0.24+frac*14)*(2.0+frac*9.0) + math.Cos(float64(y)*0.09)*(1.2+frac*3.5)
		alpha := 0.88 - frac*0.20
		var tint vec4
		if frac < 0.45 {
			tint = lerpColor(tintTop, tintMid, frac/0.45)
		} else {
			tint = lerpColor(tintMid, tintBot, (frac-0.45)/0.55)
		}
		dstY := horizon + y
		for x := 0; x < c.w; x++ {
			sx := int(float64(x) + wave)
			sc := src.getPixel(sx, srcY)
			sc.a = alpha
			c.blendPixel(x, dstY, sc, false)
			c.blendPixel(x, dstY, tint, false)
		}
	}

	// Sparkling sun/moon ripples
	spreadScale := float64(c.w) / 1024.0
	for i := 0; i < 240; i++ {
		ty := math.Pow(rng.Float64(), 1.55)
		y := float64(horizon) + 3 + ty*float64(waterH-6)
		spread := (26 + ty*300) * spreadScale
		x := shimmerX + (rng.Float64()-0.5)*spread + (rng.Float64()-0.5)*70*spreadScale
		lw := (7 + ty*42*spreadScale) * (0.4 + rng.Float64()*0.9)
		lh := 1.2 + ty*2.1
		col := shimmerCol
		if dark {
			col.a = 0.20 + (1-ty*0.55)*0.44
		} else {
			col.a = 0.30 + (1-ty*0.55)*0.52
		}
		c.fillRect(x-lw/2, y, lw, lh, col, true)
	}
}

func (c *canvas) drawLensFlare(sx, sy, tx, ty, scale float64, warm, cool vec4) {
	steps := []float64{0.22, 0.42, 0.58, 0.78, 1.02}
	radii := []float64{15, 28, 12, 38, 22}
	for i, t := range steps {
		x := sx + (tx-sx)*t
		y := sy + (ty-sy)*t
		r := radii[i] * scale
		pts := make([][2]float64, 6)
		for k := 0; k < 6; k++ {
			a := (math.Pi/3)*float64(k) + 0.2
			pts[k] = [2]float64{x + math.Cos(a)*r, y + math.Sin(a)*r}
		}
		col := warm
		if i%2 == 1 {
			col = cool
		}
		c.fillPolygon(pts, col, true)
	}
	c.radialGlow(sx, sy, 140*scale, rgba(0xfffaf0, 0.34), rgba(0xfffaf0, 0), true)
}

func drawMapleLeaf(c *canvas, cx, cy, size, rot float64, col vec4) {
	raw := [][2]float64{
		{0, -19}, {4, -7}, {15, -11}, {8, -1},
		{19, 4}, {7, 7}, {10, 16}, {0, 10},
		{-10, 16}, {-7, 7}, {-19, 4}, {-8, -1},
		{-15, -11}, {-4, -7},
	}
	cosR, sinR := math.Cos(rot), math.Sin(rot)
	sc := size / 24.0
	pts := make([][2]float64, len(raw))
	for i, p := range raw {
		px, py := p[0]*sc, p[1]*sc
		pts[i] = [2]float64{cx + px*cosR - py*sinR, cy + px*sinR + py*cosR}
	}
	c.fillPolygon(pts, col, false)
}

func paintSpring(c *canvas, dark, portrait bool, rng *rand.Rand) {
	w, h := float64(c.w), float64(c.h)
	s := min(w, h) / 632.0
	horizon := int(h * 0.62)
	if portrait {
		horizon = int(h * 0.56)
	}
	if !dark {
		c.fillVGradient(0, horizon+6, []struct {
			t float64
			c vec4
		}{
			{0, rgb(0x4fa3e3)}, {0.36, rgb(0x9cd3f5)}, {0.72, rgb(0xf7dde9)}, {1, rgb(0xffefe8)},
		})
	} else {
		c.fillVGradient(0, horizon+6, []struct {
			t float64
			c vec4
		}{
			{0, rgb(0x0b132b)}, {0.38, rgb(0x1b254b)}, {0.76, rgb(0x3b2c54)}, {1, rgb(0x583a5e)},
		})
	}

	sunX := w * 0.70
	if portrait {
		sunX = w * 0.68
	}
	sunY := float64(horizon) * 0.38

	if !dark {
		c.paintCloudTower([][3]float64{
			{w * 0.24, float64(horizon) - 54*s, 72 * s},
			{w * 0.34, float64(horizon) - 72*s, 62 * s},
			{w * 0.16, float64(horizon) - 38*s, 54 * s},
			{w * 0.68, float64(horizon) - 66*s, 68 * s},
			{w * 0.78, float64(horizon) - 84*s, 56 * s},
		}, false)
		c.radialGlow(sunX, sunY, 210*s, rgba(0xfff8e8, 0.85), rgba(0xffdee8, 0), false)
	} else {
		for i := 0; i < 120; i++ {
			c.fillEllipse(rng.Float64()*w, rng.Float64()*float64(horizon)*0.82, 1.0+rng.Float64()*1.2, 1.0+rng.Float64()*1.2, 0, rgba(0xf0f4ff, 0.3+rng.Float64()*0.65), true)
		}
		c.radialGlow(sunX, sunY, 150*s, rgba(0xffd4eb, 0.40), rgba(0xffd4eb, 0), true)
		c.radialGlow(sunX, sunY, 20*s, rgba(0xfffcf5, 0.96), rgba(0xffecf5, 0), true)
	}

	if dark {
		c.drawRidge(horizon, float64(horizon)-16*s, 36*s, 0.0048/s, rgb(0x24294a), rng)
		c.drawRidge(horizon, float64(horizon)+2, 18*s, 0.007/s, rgb(0x2e233e), rng)
		for i := 0; i < 28; i++ {
			lx := w*0.08 + rng.Float64()*w*0.84
			c.radialGlow(lx, float64(horizon)-2, (9+rng.Float64()*12)*s, rgba(0xffd69e, 0.62), rgba(0xffb478, 0), true)
		}
		c.paintWaterReflection(horizon, rgba(0x1a1834, 0.32), rgba(0x12162a, 0.45), rgba(0x0c1220, 0.68), sunX, rgb(0xffe4f0), true, rng)
	} else {
		c.drawRidge(horizon, float64(horizon)-16*s, 36*s, 0.0048/s, rgb(0x8eb5d6), rng)
		c.drawRidge(horizon, float64(horizon)+2, 18*s, 0.007/s, rgb(0xb998b4), rng)
		c.paintWaterReflection(horizon, rgba(0xf8e0ec, 0.18), rgba(0xc4e1f4, 0.28), rgba(0xa4dad8, 0.36), sunX, rgb(0xfffbf2), false, rng)
	}

	var drawBough func(x0, y0, length, ang, thick float64, depth int)
	drawBough = func(x0, y0, length, ang, thick float64, depth int) {
		if depth <= 0 {
			return
		}
		x1 := x0 + math.Cos(ang)*length
		y1 := y0 + math.Sin(ang)*length
		branchCol := rgba(0x4c2e39, 0.84)
		if dark {
			branchCol = rgba(0x1e1422, 0.90)
		}
		c.drawLine(x0, y0, x1, y1, thick, branchCol, false)
		if depth <= 3 {
			n := 10 + rng.Intn(8)
			for i := 0; i < n; i++ {
				t := rng.Float64()
				bx := x0 + (x1-x0)*t + (rng.Float64()-0.5)*48*s
				by := y0 + (y1-y0)*t + (rng.Float64()-0.5)*40*s
				r := (8 + rng.Float64()*13) * s
				shCol := rgba(0xe894b6, 0.46)
				if dark {
					shCol = rgba(0x9b4e80, 0.50)
				}
				c.radialGlow(bx-3*s, by+4*s, r*1.45, shCol, rgba(0xe894b6, 0), false)
				petalCol := vec4{1, 0.83 + rng.Float64()*0.14, 0.89 + rng.Float64()*0.10, 0.66 + rng.Float64()*0.28}
				if dark {
					petalCol = vec4{1, 0.72 + rng.Float64()*0.16, 0.83 + rng.Float64()*0.12, 0.56 + rng.Float64()*0.34}
				}
				rot0 := rng.Float64() * 6.28
				for p := 0; p < 5; p++ {
					pa := rot0 + float64(p)*2*math.Pi/5
					c.fillEllipse(bx+math.Cos(pa)*r*0.44, by+math.Sin(pa)*r*0.44, r*0.44, r*0.25, pa, petalCol, false)
				}
				c.fillEllipse(bx, by, r*0.16, r*0.16, 0, rgba(0xff85ae, 0.85), false)
			}
		}
		drawBough(x1, y1, length*0.72, ang-0.30+rng.Float64()*0.14, thick*0.68, depth-1)
		drawBough(x1, y1, length*0.68, ang+0.22+rng.Float64()*0.14, thick*0.66, depth-1)
	}

	drawBough(w+6, h*0.04, 145*s, math.Pi*0.88, 9*s, 4)
	drawBough(w*0.82, -8, 108*s, math.Pi*0.68, 6.5*s, 4)
	drawBough(-8, h*0.06, 98*s, math.Pi*0.14, 7*s, 3)

	for i := 0; i < 56; i++ {
		px, py := rng.Float64()*w, rng.Float64()*h
		sz := (3.5 + rng.Float64()*7.0) * s
		col := rgba(0xffe8f0, 0.52+rng.Float64()*0.40)
		if dark {
			col = rgba(0xffcce2, 0.34+rng.Float64()*0.50)
		}
		c.fillEllipse(px, py, sz, sz*0.48, rng.Float64()*6.28, col, false)
	}
	if !dark {
		c.drawLensFlare(sunX, sunY, w*0.30, h*0.64, s, rgba(0xffd6e4, 0.18), rgba(0xb0f2dc, 0.15))
	}
}

func paintSummer(c *canvas, dark, portrait bool, rng *rand.Rand) {
	w, h := float64(c.w), float64(c.h)
	s := min(w, h) / 632.0
	horizon := int(h * 0.62)
	if portrait {
		horizon = int(h * 0.58)
	}
	if !dark {
		c.fillVGradient(0, horizon+6, []struct {
			t float64
			c vec4
		}{
			{0, rgb(0x0e68c8)}, {0.38, rgb(0x38a3ec)}, {0.76, rgb(0x90dcf8)}, {1, rgb(0xe6fbff)},
		})
	} else {
		c.fillVGradient(0, horizon+6, []struct {
			t float64
			c vec4
		}{
			{0, rgb(0x040b1e)}, {0.40, rgb(0x0b1e42)}, {0.78, rgb(0x143968)}, {1, rgb(0x1e547a)},
		})
	}

	cx := w * 0.72
	sunX := w * 0.76
	if portrait {
		cx = w * 0.62
		sunX = w * 0.74
	}
	sunY := float64(horizon) * 0.28

	if !dark {
		c.drawLine(w*0.10, float64(horizon)*0.14, w*0.64, float64(horizon)*0.54, 2.2*s, rgba(0xffffff, 0.78), true)
		c.paintCloudTower([][3]float64{
			{cx, float64(horizon) - 20*s, 118 * s},
			{cx + 64*s, float64(horizon) - 54*s, 106 * s},
			{cx - 74*s, float64(horizon) - 14*s, 92 * s},
			{cx + 32*s, float64(horizon) - 114*s, 98 * s},
			{cx + 88*s, float64(horizon) - 96*s, 86 * s},
			{cx - 24*s, float64(horizon) - 88*s, 84 * s},
			{cx + 46*s, float64(horizon) - 178*s, 82 * s},
			{cx + 6*s, float64(horizon) - 214*s, 68 * s},
			{cx + 68*s, float64(horizon) - 204*s, 58 * s},
			{cx + 36*s, float64(horizon) - 248*s, 52 * s},
			{w * 0.18, float64(horizon) - 28*s, 68 * s},
			{w * 0.26, float64(horizon) - 48*s, 56 * s},
		}, false)
		c.radialGlow(sunX, sunY, 185*s, rgba(0xfffeee, 0.90), rgba(0xb6f0ff, 0), true)
	} else {
		c.radialGlow(w*0.54, float64(horizon)*0.42, 280*s, rgba(0x48bcf5, 0.24), rgba(0x0a1834, 0), true)
		for i := 0; i < 200; i++ {
			c.fillEllipse(rng.Float64()*w, rng.Float64()*float64(horizon), 0.9+rng.Float64()*1.3, 0.9+rng.Float64()*1.3, 0, rgba(0xe8f8ff, 0.28+rng.Float64()*0.70), true)
		}
		tx, ty := w*0.78, float64(horizon)*0.42
		sx, sy := w*0.24, float64(horizon)*0.10
		steps := 48
		for i := 0; i <= steps; i++ {
			f := float64(i) / float64(steps)
			px := sx + (tx-sx)*f
			py := sy + (ty-sy)*f
			col := lerpColor(rgba(0x78d2ff, 0.02), rgba(0xffd4eb, 0.85), f*f)
			c.fillEllipse(px, py, (2.0+f*4.5)*s, (2.0+f*4.5)*s, 0, col, true)
		}
		c.radialGlow(tx, ty, 32*s, rgba(0xffffff, 0.96), rgba(0x8ce0ff, 0), true)
		c.paintCloudTower([][3]float64{
			{cx + 24*s, float64(horizon) - 24*s, 92 * s},
			{cx + 72*s, float64(horizon) - 58*s, 78 * s},
			{cx - 34*s, float64(horizon) - 16*s, 70 * s},
		}, true)
	}

	if dark {
		c.drawRidge(horizon, float64(horizon)+1, 20*s, 0.006/s, rgb(0x0a1c33), rng)
		c.fillRect(w*0.84, float64(horizon)-24*s, 7*s, 24*s, rgb(0x162c46), false)
		c.radialGlow(w*0.84+3.5*s, float64(horizon)-22*s, 40*s, rgba(0xffe8a6, 0.72), rgba(0xffd278, 0), true)
		c.paintWaterReflection(horizon, rgba(0x082440, 0.34), rgba(0x06182e, 0.50), rgba(0x040e1c, 0.72), sunX, rgb(0xbceeff), true, rng)
	} else {
		c.drawRidge(horizon, float64(horizon)+1, 20*s, 0.006/s, rgb(0x2e76a8), rng)
		c.fillRect(w*0.84, float64(horizon)-24*s, 7*s, 24*s, rgb(0xffffff), false)
		c.paintWaterReflection(horizon, rgba(0x1094ba, 0.34), rgba(0x14b0c4, 0.38), rgba(0x44d6da, 0.30), sunX, rgb(0xffffff), false, rng)
		c.drawLensFlare(sunX, sunY, w*0.34, h*0.60, s, rgba(0xfffad2, 0.22), rgba(0x80eeff, 0.20))
	}
}

func paintAutumn(c *canvas, dark, portrait bool, rng *rand.Rand) {
	w, h := float64(c.w), float64(c.h)
	s := min(w, h) / 632.0
	horizon := int(h * 0.62)
	if portrait {
		horizon = int(h * 0.57)
	}
	if !dark {
		c.fillVGradient(0, horizon+6, []struct {
			t float64
			c vec4
		}{
			{0, rgb(0x5e78b8)}, {0.32, rgb(0xd98e7c)}, {0.68, rgb(0xf6be86)}, {1, rgb(0xffe9bc)},
		})
	} else {
		c.fillVGradient(0, horizon+6, []struct {
			t float64
			c vec4
		}{
			{0, rgb(0x120d1a)}, {0.38, rgb(0x2b1622)}, {0.75, rgb(0x4a211f)}, {1, rgb(0x6e3222)},
		})
	}

	sunX := w * 0.64
	if portrait {
		sunX = w * 0.56
	}
	sunY := float64(horizon) - 42*s

	if !dark {
		c.paintCloudTower([][3]float64{
			{w * 0.24, float64(horizon) - 64*s, 72 * s},
			{w * 0.34, float64(horizon) - 78*s, 60 * s},
			{w * 0.66, float64(horizon) - 54*s, 66 * s},
		}, false)
		c.radialGlow(sunX, sunY, 220*s, rgba(0xfff4c4, 0.90), rgba(0xffb068, 0), true)
	} else {
		for i := 0; i < 110; i++ {
			c.fillEllipse(rng.Float64()*w, rng.Float64()*float64(horizon)*0.75, 0.9+rng.Float64()*1.2, 0.9+rng.Float64()*1.2, 0, rgba(0xffe8d2, 0.24+rng.Float64()*0.62), true)
		}
		c.radialGlow(sunX, sunY, 180*s, rgba(0xff9848, 0.44), rgba(0xda4e2a, 0), true)
	}

	tx := w * 0.75
	if portrait {
		tx = w * 0.72
	}
	ty := float64(horizon)
	if dark {
		c.drawRidge(horizon, float64(horizon)-24*s, 44*s, 0.0045/s, rgb(0x32181e), rng)
		c.drawRidge(horizon, float64(horizon)-4*s, 26*s, 0.0068/s, rgb(0x491f1b), rng)
		toriiCol := rgb(0x1e0d0d)
		c.fillRect(tx-20*s, ty-38*s, 4.5*s, 40*s, toriiCol, false)
		c.fillRect(tx+15.5*s, ty-38*s, 4.5*s, 40*s, toriiCol, false)
		c.fillRect(tx-29*s, ty-41*s, 58*s, 5*s, toriiCol, false)
		c.fillRect(tx-24*s, ty-30*s, 48*s, 3.5*s, toriiCol, false)
		c.radialGlow(tx, ty-12*s, 52*s, rgba(0xffb85c, 0.56), rgba(0xff8234, 0), true)
		c.paintWaterReflection(horizon, rgba(0x2c1210, 0.34), rgba(0x1e0e0c, 0.52), rgba(0x120a09, 0.74), sunX, rgb(0xffbe78), true, rng)
	} else {
		c.drawRidge(horizon, float64(horizon)-24*s, 44*s, 0.0045/s, rgb(0x8e586b), rng)
		c.drawRidge(horizon, float64(horizon)-4*s, 26*s, 0.0068/s, rgb(0xb84b36), rng)
		toriiCol := rgb(0x58221d)
		c.fillRect(tx-20*s, ty-38*s, 4.5*s, 40*s, toriiCol, false)
		c.fillRect(tx+15.5*s, ty-38*s, 4.5*s, 40*s, toriiCol, false)
		c.fillRect(tx-29*s, ty-41*s, 58*s, 5*s, toriiCol, false)
		c.fillRect(tx-24*s, ty-30*s, 48*s, 3.5*s, toriiCol, false)
		c.paintWaterReflection(horizon, rgba(0xeb9a60, 0.20), rgba(0xc46844, 0.24), rgba(0x9a4e38, 0.28), sunX, rgb(0xfff1c8), false, rng)
	}

	cols := []uint32{0xc92d1e, 0xdf4b26, 0xec7d2e, 0xf5b041, 0x9e1f16}
	if dark {
		cols = []uint32{0xb52a1d, 0xd94d2b, 0xe58a38, 0x7d1b14, 0xf5b052}
	}
	for i := 0; i < 42; i++ {
		right := i < 30
		bx := rng.Float64() * w * 0.28
		by := rng.Float64() * float64(horizon) * 0.52
		if right {
			bx = w*0.56 + rng.Float64()*w*0.44
			by = rng.Float64() * float64(horizon) * 0.62
		}
		hex := cols[rng.Intn(len(cols))]
		c.radialGlow(bx, by, (22+rng.Float64()*34)*s, rgba(hex, 0.34), rgba(hex, 0), false)
	}
	for i := 0; i < 82; i++ {
		right := i < 58
		lx := rng.Float64() * w * 0.28
		ly := rng.Float64() * float64(horizon) * 0.54
		if right {
			lx = w*0.56 + rng.Float64()*w*0.44
			ly = rng.Float64() * float64(horizon) * 0.64
		}
		drawMapleLeaf(c, lx, ly, (10+rng.Float64()*19)*s, rng.Float64()*6.28, rgba(cols[rng.Intn(len(cols))], 0.84))
	}
	for i := 0; i < 18; i++ {
		drawMapleLeaf(c, rng.Float64()*w, rng.Float64()*h, (7+rng.Float64()*11)*s, rng.Float64()*6.28, rgba(cols[rng.Intn(len(cols))], 0.72))
	}
	if !dark {
		c.drawLensFlare(sunX, sunY, w*0.28, h*0.54, s, rgba(0xffd48a, 0.24), rgba(0xff9876, 0.16))
	}
}

func paintWinter(c *canvas, dark, portrait bool, rng *rand.Rand) {
	w, h := float64(c.w), float64(c.h)
	s := min(w, h) / 632.0
	horizon := int(h * 0.66)
	if portrait {
		horizon = int(h * 0.60)
	}
	if !dark {
		c.fillVGradient(0, c.h, []struct {
			t float64
			c vec4
		}{
			{0, rgb(0x3d82d4)}, {0.42, rgb(0x8bc0f5)}, {0.78, rgb(0xd7ecff)}, {1, rgb(0xf6faff)},
		})
	} else {
		c.fillVGradient(0, c.h, []struct {
			t float64
			c vec4
		}{
			{0, rgb(0x040917)}, {0.42, rgb(0x0b1a36)}, {0.80, rgb(0x132c54)}, {1, rgb(0x1a3b66)},
		})
	}

	sunX, sunY := w*0.74, float64(horizon)*0.28
	if dark {
		for b := 0; b < 3; b++ {
			by := float64(horizon) * (0.14 + float64(b)*0.11)
			xStart, xEnd := 0, c.w
			span := float64(max(1, xEnd-xStart))
			for x := xStart; x < xEnd; x += 4 {
				fx := float64(x)
				hFade := math.Sin(clamp01(fx/span) * math.Pi)
				hFade = math.Pow(hFade, 0.6)
				wave := math.Sin(fx*0.006/s+float64(b)*1.6)*32*s + math.Cos(fx*0.012/s)*14*s
				gh := (115 + math.Sin(fx*0.015/s+float64(b))*40) * s
				top := int(by + wave)
				for dy := 0; dy < int(gh); dy++ {
					f := float64(dy) / gh
					a := math.Sin(f*math.Pi) * 0.24 * hFade
					col := rgba(0x38e8d0, a)
					if b == 1 {
						col = rgba(0x5ca8ff, a)
					} else if b == 2 {
						col = rgba(0x9a7eff, a*0.85)
					}
					for dx := 0; dx < 4; dx++ {
						c.blendPixel(x+dx, top+dy, col, true)
					}
				}
			}
		}
		for i := 0; i < 180; i++ {
			c.fillEllipse(rng.Float64()*w, rng.Float64()*float64(horizon)*0.9, 0.9+rng.Float64()*1.3, 0.9+rng.Float64()*1.3, 0, rgba(0xe8f6ff, 0.25+rng.Float64()*0.72), true)
		}
	} else {
		c.paintCloudTower([][3]float64{
			{w * 0.22, float64(horizon) - 78*s, 68 * s},
			{w * 0.32, float64(horizon) - 90*s, 58 * s},
			{w * 0.72, float64(horizon) - 88*s, 70 * s},
		}, false)
		c.radialGlow(sunX, sunY, 200*s, rgba(0xffffff, 0.92), rgba(0xc4e6ff, 0), true)
	}

	peaks := [][3]float64{
		{w * 0.18, float64(horizon) - 126*s, 195 * s},
		{w * 0.48, float64(horizon) - 162*s, 245 * s},
		{w * 0.78, float64(horizon) - 142*s, 225 * s},
		{w * 0.95, float64(horizon) - 112*s, 165 * s},
	}
	if portrait {
		peaks = [][3]float64{
			{w * 0.20, float64(horizon) - 108*s, 170 * s},
			{w * 0.56, float64(horizon) - 148*s, 210 * s},
			{w * 0.88, float64(horizon) - 115*s, 165 * s},
		}
	}
	for _, pk := range peaks {
		px, py, pw := pk[0], pk[1], pk[2]
		shCol, litCol := rgb(0x8eb5e0), rgb(0xeef6ff)
		if dark {
			shCol, litCol = rgb(0x132746), rgb(0x244572)
		}
		c.fillPolygon([][2]float64{{px, py}, {px - pw, float64(horizon) + 12}, {px + pw*0.12, float64(horizon) + 12}}, shCol, false)
		c.fillPolygon([][2]float64{{px, py}, {px + pw, float64(horizon) + 12}, {px + pw*0.08, float64(horizon) + 12}}, litCol, false)
	}

	if !dark {
		c.fillVGradient(horizon-8, c.h, []struct {
			t float64
			c vec4
		}{{0, rgb(0xebf4ff)}, {0.5, rgb(0xd4e6fa)}, {1, rgb(0xbdd8f5)}})
	} else {
		c.fillVGradient(horizon-8, c.h, []struct {
			t float64
			c vec4
		}{{0, rgb(0x162c4e)}, {0.5, rgb(0x0f203b)}, {1, rgb(0x0a1529)}})
	}

	for i := 0; i < 56; i++ {
		tx := rng.Float64() * w
		ty := float64(horizon) + 18*s + rng.Float64()*(h-float64(horizon)-10*s)
		th := (36 + rng.Float64()*62) * s
		tw := th * 0.40
		bodyCol, capCol := rgb(0x6f98c8), rgba(0xffffff, 0.78)
		if dark {
			bodyCol, capCol = rgb(0x0a172c), rgba(0xb0dcff, 0.28)
		}
		c.fillPolygon([][2]float64{{tx, ty - th}, {tx + tw, ty}, {tx - tw, ty}}, bodyCol, false)
		c.fillPolygon([][2]float64{{tx, ty - th}, {tx + tw*0.62, ty - th*0.42}, {tx - tw*0.18, ty - th*0.56}}, capCol, false)
	}

	cabinX := w * 0.80
	if portrait {
		cabinX = w * 0.72
	}
	cabinY := float64(horizon) + 26*s
	cabinCol := rgb(0x4c6f9c)
	glowR := 38 * s
	if dark {
		cabinCol = rgb(0x081222)
		glowR = 68 * s
	}
	c.fillPolygon([][2]float64{{cabinX - 20*s, cabinY}, {cabinX, cabinY - 18*s}, {cabinX + 20*s, cabinY}}, cabinCol, false)
	c.fillRect(cabinX-15*s, cabinY, 30*s, 18*s, cabinCol, false)
	c.radialGlow(cabinX, cabinY+8*s, glowR, rgba(0xffcc78, 0.82), rgba(0xff9c4a, 0), true)
	c.fillRect(cabinX-5*s, cabinY+4*s, 10*s, 7.5*s, rgb(0xffe8b0), false)

	for i := 0; i < 110; i++ {
		col := rgba(0xffffff, 0.56+rng.Float64()*0.40)
		if dark {
			col = rgba(0xe8f6ff, 0.32+rng.Float64()*0.62)
		}
		r := (1.2 + rng.Float64()*2.8) * s
		c.fillEllipse(rng.Float64()*w, rng.Float64()*h, r, r, 0, col, true)
	}
	for i := 0; i < 20; i++ {
		col := rgba(0xffffff, 0.44)
		if dark {
			col = rgba(0xb0e0ff, 0.20)
		}
		c.radialGlow(rng.Float64()*w, rng.Float64()*h, (14+rng.Float64()*32)*s, col, rgba(0xffffff, 0), true)
	}
	if !dark {
		c.drawLensFlare(sunX, sunY, w*0.30, h*0.60, s, rgba(0xffffff, 0.24), rgba(0x94d6ff, 0.22))
	}
}

func (c *canvas) toImage() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, c.w, c.h))
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			idx := (y*c.w + x) * 3
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(clamp01(c.pix[idx])*255 + 0.5),
				G: uint8(clamp01(c.pix[idx+1])*255 + 0.5),
				B: uint8(clamp01(c.pix[idx+2])*255 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func main() {
	outDir := filepath.Join("internal", "app", "themes")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		panic(err)
	}
	type job struct {
		season      string
		dark        bool
		portrait    bool
		w, h        int
		filename    string
		seed        int64
	}
	var jobs []job
	seasons := []string{"spring", "summer", "autumn", "winter"}
	for si, season := range seasons {
		for _, dark := range []bool{false, true} {
			mode := "light"
			if dark {
				mode = "dark"
			}
			for _, portrait := range []bool{false, true} {
				orient, w, h := "wide", 1280, 800
				if portrait {
					orient, w, h = "tall", 720, 1480
				}
				seed := int64(si+1)*1301 + map[bool]int64{false: 53, true: 409}[dark] + map[bool]int64{false: 0, true: 71}[portrait]
				jobs = append(jobs, job{
					season:   season,
					dark:     dark,
					portrait: portrait,
					w:        w,
					h:        h,
					filename: fmt.Sprintf("%s_%s_%s.jpg", season, mode, orient),
					seed:     seed,
				})
			}
		}
	}

	var wg sync.WaitGroup
	errCh := make(chan error, len(jobs))
	for _, j := range jobs {
		wg.Add(1)
		go func(j job) {
			defer wg.Done()
			c := newCanvas(j.w, j.h)
			rng := rand.New(rand.NewSource(j.seed))
			switch j.season {
			case "spring":
				paintSpring(c, j.dark, j.portrait, rng)
			case "summer":
				paintSummer(c, j.dark, j.portrait, rng)
			case "autumn":
				paintAutumn(c, j.dark, j.portrait, rng)
			case "winter":
				paintWinter(c, j.dark, j.portrait, rng)
			}
			path := filepath.Join(outDir, j.filename)
			f, err := os.Create(path)
			if err != nil {
				errCh <- err
				return
			}
			err = jpeg.Encode(f, c.toImage(), &jpeg.Options{Quality: 84})
			closeErr := f.Close()
			if err == nil {
				err = closeErr
			}
			if err != nil {
				errCh <- err
			}
		}(j)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("Generated %d seasonal backdrop images in %s\n", len(jobs), outDir)
}
