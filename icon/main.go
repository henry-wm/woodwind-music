// Command icon builds the Wood & Wind Music raster PNG icons, macOS HIG
// fallback ICNS files, and Android adaptive icon layers from the vector
// Icon Composer bundles icon/AppIcon.icon and icon/AppIcon-dev.icon.
// Run go run ./icon from the repository root after editing the vector bundles.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
)

const (
	releaseBundle  = "icon/AppIcon.icon"
	devBundle      = "icon/AppIcon-dev.icon"
	fallbackSource = "resources/icon.png"
	legacySource   = "assets/app-icon/source.png"

	canvasSize = 1024
	// Apple macOS HIG icon grid places an 824×824 squircle centered inside a
	// 1024×1024 canvas (100px padding on every side) with a subtle drop shadow.
	macGlyphSize   = 824
	macGlyphOffset = (canvasSize - macGlyphSize) / 2

	// Android adaptive icons use a 108dp canvas at xxxhdpi (432×432px) with a
	// 66dp circular safe zone (264px diameter); 220px keeps the wide earcups
	// comfortably inside circular, squircle, and teardrop launcher masks.
	androidAdaptiveSize = 432
	androidSafeSize     = 220
)

var icnsEntries = []struct {
	kind string
	size int
}{
	{"icp4", 16}, {"icp5", 32}, {"ic11", 32}, {"ic12", 64},
	{"ic07", 128}, {"ic08", 256}, {"ic13", 256},
	{"ic09", 512}, {"ic14", 512}, {"ic10", 1024},
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	releasePNG, releaseImg, err := loadOrRenderBundle(releaseBundle, fallbackSource)
	if err != nil {
		return err
	}
	for _, path := range []string{"resources/icon.png", "assets/Icon.png"} {
		if err := os.WriteFile(path, releasePNG, 0o644); err != nil {
			return err
		}
	}

	devPNG, devImg, err := loadOrRenderBundle(devBundle, "resources/icon-dev.png")
	if err != nil {
		return err
	}
	if err := os.WriteFile("resources/icon-dev.png", devPNG, 0o644); err != nil {
		return err
	}

	releaseICNS, err := encodeICNS(padMacOSIcon(releaseImg))
	if err != nil {
		return err
	}
	for _, path := range []string{"resources/icon.icns", "icon/AppIcon.icns"} {
		if err := os.WriteFile(path, releaseICNS, 0o644); err != nil {
			return err
		}
	}

	devICNS, err := encodeICNS(padMacOSIcon(devImg))
	if err != nil {
		return err
	}
	if err := os.WriteFile("icon/AppIcon-dev.icns", devICNS, 0o644); err != nil {
		return err
	}

	return writeAndroidAdaptiveIcons()
}

func loadOrRenderBundle(bundle, fallback string) ([]byte, image.Image, error) {
	data, err := renderBundlePNG(bundle, fallback)
	if err != nil {
		return nil, nil, err
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, nil, err
	}
	if img.Bounds().Dx() != canvasSize || img.Bounds().Dy() != canvasSize {
		scaled := image.NewNRGBA(image.Rect(0, 0, canvasSize, canvasSize))
		draw.CatmullRom.Scale(scaled, scaled.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = scaled
		var out bytes.Buffer
		if err := png.Encode(&out, img); err != nil {
			return nil, nil, err
		}
		data = out.Bytes()
	}
	return data, img, nil
}

func renderBundlePNG(bundle, fallback string) ([]byte, error) {
	if ictool := findICTool(); ictool != "" {
		return runICTool(ictool, bundle, 512, 2)
	}
	if data, err := os.ReadFile(fallback); err == nil {
		return data, nil
	}
	if data, err := os.ReadFile(fallbackSource); err == nil {
		return data, nil
	}
	return os.ReadFile(legacySource)
}

func runICTool(ictool, bundle string, points, scale int) ([]byte, error) {
	tmp, err := os.MkdirTemp("", "woodwind-icon-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	out := filepath.Join(tmp, "icon.png")
	cmd := exec.Command(ictool,
		bundle,
		"--export-image",
		"--output-file", out,
		"--platform", "macOS",
		"--rendition", "Default",
		"--width", fmt.Sprintf("%d", points),
		"--height", fmt.Sprintf("%d", points),
		"--scale", fmt.Sprintf("%d", scale),
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ictool failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return os.ReadFile(out)
}

func findICTool() string {
	var candidates []string
	if devDir, err := exec.Command("xcode-select", "-p").Output(); err == nil {
		trimmed := strings.TrimSpace(string(devDir))
		if trimmed != "" {
			xcodeContents := filepath.Dir(trimmed)
			candidates = append(candidates,
				filepath.Join(xcodeContents, "Applications", "Icon Composer.app", "Contents", "Executables", "ictool"),
			)
		}
	}
	candidates = append(candidates,
		"/Applications/Xcode.app/Contents/Applications/Icon Composer.app/Contents/Executables/ictool",
	)
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// writeAndroidAdaptiveIcons writes full-bleed background, safe-zone foreground,
// and Material You monochrome layers (432×432 xxxhdpi) under icon/android/.
func writeAndroidAdaptiveIcons() error {
	if err := os.MkdirAll("icon/android", 0o755); err != nil {
		return err
	}
	bg := renderAndroidBackground(androidAdaptiveSize)
	if err := writePNGFile("icon/android/background.png", bg); err != nil {
		return err
	}

	ictool := findICTool()
	if ictool == "" {
		// Preserve pre-generated foreground and monochrome PNGs when ictool is absent.
		return nil
	}
	mask, err := renderVectorMask(ictool, releaseBundle)
	if err != nil {
		return err
	}
	mono := placeAndroidSafeMask(mask, androidAdaptiveSize, androidSafeSize)
	if err := writePNGFile("icon/android/monochrome.png", mono); err != nil {
		return err
	}
	fg := addDropShadow(mono, 5, 6.0, 0.24)
	return writePNGFile("icon/android/foreground.png", fg)
}

// renderAndroidBackground renders the full-bleed Wood & Wind vermilion-maple
// diagonal gradient matching icon/AppIcon.icon.
func renderAndroidBackground(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	// Match icon/AppIcon.icon orientation (0.08, 0) -> (0.86, 1) and stops.
	const (
		x0, y0 = 0.08, 0.0
		x1, y1 = 0.86, 1.0
		r0, g0, b0 = 0.96471, 0.31765, 0.25882
		r1, g1, b1 = 0.44314, 0.02353, 0.09412
	)
	dx, dy := x1-x0, y1-y0
	lenSq := dx*dx + dy*dy
	inv := 1.0 / float64(size-1)
	for y := 0; y < size; y++ {
		ny := float64(y) * inv
		for x := 0; x < size; x++ {
			nx := float64(x) * inv
			t := ((nx-x0)*dx + (ny-y0)*dy) / lenSq
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
			r := uint8(math.Round((r0 + (r1-r0)*t) * 255))
			g := uint8(math.Round((g0 + (g1-g0)*t) * 255))
			b := uint8(math.Round((b0 + (b1-b0)*t) * 255))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

// renderVectorMask renders the pure white silhouette of bundle's SVG layers on
// pure black via ictool so luminance gives exact subpixel vector alpha coverage.
func renderVectorMask(ictool, bundle string) (*image.NRGBA, error) {
	tmp, err := os.MkdirTemp("", "woodwind-mask-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	maskBundle := filepath.Join(tmp, "Mask.icon")
	assetsDst := filepath.Join(maskBundle, "Assets")
	if err := os.MkdirAll(assetsDst, 0o755); err != nil {
		return nil, err
	}
	for _, name := range []string{"headphones.svg", "cushions.svg", "pine.svg", "leaves.svg"} {
		data, err := os.ReadFile(filepath.Join(bundle, "Assets", name))
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(assetsDst, name), data, 0o644); err != nil {
			return nil, err
		}
	}
	const maskJSON = `{
  "fill": { "solid": "srgb:0.00000,0.00000,0.00000,1.00000" },
  "groups": [
    {
      "layers": [
        { "image-name": "leaves.svg", "name": "leaves", "glass": false, "fill": { "solid": "srgb:1.00000,1.00000,1.00000,1.00000" } },
        { "image-name": "pine.svg", "name": "pine", "glass": false, "fill": { "solid": "srgb:1.00000,1.00000,1.00000,1.00000" } },
        { "image-name": "headphones.svg", "name": "headphones", "glass": false, "fill": { "solid": "srgb:1.00000,1.00000,1.00000,1.00000" } },
        { "image-name": "cushions.svg", "name": "cushions", "glass": false, "fill": { "solid": "srgb:0.86000,0.86000,0.86000,1.00000" } }
      ]
    }
  ],
  "supported-platforms": { "squares": "shared" }
}`
	if err := os.WriteFile(filepath.Join(maskBundle, "icon.json"), []byte(maskJSON), 0o644); err != nil {
		return nil, err
	}
	raw, err := runICTool(ictool, maskBundle, 512, 2)
	if err != nil {
		return nil, err
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	b := decoded.Bounds()
	// Discard outermost 12% rim so macOS squircle border highlights (even at
	// curved corners) never leak into the pure vector silhouette mask.
	margin := b.Dx() * 12 / 100
	mask := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := margin; y < b.Dy()-margin; y++ {
		for x := margin; x < b.Dx()-margin; x++ {
			r, g, bl, _ := decoded.At(b.Min.X+x, b.Min.Y+y).RGBA()
			lum := uint8((r + g + bl) / (3 * 257))
			if lum > 4 {
				mask.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: lum})
			}
		}
	}
	return mask, nil
}

// placeAndroidSafeMask crops mask to its non-transparent bounds and centers it
// cleanly inside Android's circular safe zone within a size×size adaptive canvas.
func placeAndroidSafeMask(mask *image.NRGBA, size, safeBox int) *image.NRGBA {
	b := mask.Bounds()
	minX, minY := b.Max.X, b.Max.Y
	maxX, maxY := b.Min.X, b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if mask.NRGBAAt(x, y).A > 8 {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	crop := image.Rect(minX, minY, maxX+1, maxY+1)
	cw, ch := crop.Dx(), crop.Dy()
	// Fit within safeBox keeping aspect ratio; slight optical lift (-2px).
	scale := float64(safeBox) / float64(max(cw, ch))
	dw := int(math.Round(float64(cw) * scale))
	dh := int(math.Round(float64(ch) * scale))
	ox := (size - dw) / 2
	oy := (size-dh)/2 - 2
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(out, image.Rect(ox, oy, ox+dw, oy+dh), mask, crop, draw.Src, nil)
	return out
}

func addDropShadow(src *image.NRGBA, offsetY int, sigma, opacity float64) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	alpha := make([]float64, w*h)
	for y := 0; y < h; y++ {
		dy := y + offsetY
		if dy < 0 || dy >= h {
			continue
		}
		for x := 0; x < w; x++ {
			if a := src.NRGBAAt(x, y).A; a > 0 {
				alpha[dy*w+x] = float64(a) / 255.0
			}
		}
	}
	blurred := gaussianBlurAlpha(alpha, w, h, sigma)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		row := y * w
		for x := 0; x < w; x++ {
			if sa := blurred[row+x] * opacity; sa > 0 {
				out.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: uint8(math.Round(math.Min(1, sa) * 255))})
			}
		}
	}
	draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Over)
	return out
}

func writePNGFile(path string, img image.Image) error {
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return err
	}
	return os.WriteFile(path, out.Bytes(), 0o644)
}

// padMacOSIcon scales src into the Apple macOS HIG 824×824 safe grid centered
// on a 1024×1024 transparent canvas and renders a soft downward drop shadow.
func padMacOSIcon(src image.Image) *image.NRGBA {
	glyph := image.NewNRGBA(image.Rect(0, 0, macGlyphSize, macGlyphSize))
	draw.CatmullRom.Scale(glyph, glyph.Bounds(), src, src.Bounds(), draw.Src, nil)

	const shadowOffsetY = 12
	const shadowSigma = 16.0
	const shadowOpacity = 0.28

	alpha := make([]float64, canvasSize*canvasSize)
	for y := 0; y < macGlyphSize; y++ {
		dy := macGlyphOffset + y + shadowOffsetY
		if dy < 0 || dy >= canvasSize {
			continue
		}
		for x := 0; x < macGlyphSize; x++ {
			dx := macGlyphOffset + x
			if a := glyph.NRGBAAt(x, y).A; a > 0 {
				alpha[dy*canvasSize+dx] = float64(a) / 255.0
			}
		}
	}
	blurred := gaussianBlurAlpha(alpha, canvasSize, canvasSize, shadowSigma)

	out := image.NewNRGBA(image.Rect(0, 0, canvasSize, canvasSize))
	for y := 0; y < canvasSize; y++ {
		row := y * canvasSize
		for x := 0; x < canvasSize; x++ {
			if sa := blurred[row+x] * shadowOpacity; sa > 0 {
				out.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: uint8(math.Round(math.Min(1, sa) * 255))})
			}
		}
	}

	target := image.Rect(macGlyphOffset, macGlyphOffset, macGlyphOffset+macGlyphSize, macGlyphOffset+macGlyphSize)
	draw.Draw(out, target, glyph, image.Point{}, draw.Over)
	return out
}

func gaussianBlurAlpha(src []float64, w, h int, sigma float64) []float64 {
	radius := int(math.Ceil(sigma * 3))
	kernel := make([]float64, 2*radius+1)
	var sum float64
	denom := 2 * sigma * sigma
	for i := -radius; i <= radius; i++ {
		v := math.Exp(-float64(i*i) / denom)
		kernel[i+radius] = v
		sum += v
	}
	for i := range kernel {
		kernel[i] /= sum
	}

	tmp := make([]float64, w*h)
	for y := 0; y < h; y++ {
		row := y * w
		for x := 0; x < w; x++ {
			var acc float64
			for k := -radius; k <= radius; k++ {
				sx := x + k
				if sx >= 0 && sx < w {
					acc += src[row+sx] * kernel[k+radius]
				}
			}
			tmp[row+x] = acc
		}
	}

	dst := make([]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var acc float64
			for k := -radius; k <= radius; k++ {
				sy := y + k
				if sy >= 0 && sy < h {
					acc += tmp[sy*w+x] * kernel[k+radius]
				}
			}
			dst[y*w+x] = acc
		}
	}
	return dst
}

func encodeICNS(img image.Image) ([]byte, error) {
	var body bytes.Buffer
	encoded := map[int][]byte{}
	for _, entry := range icnsEntries {
		if encoded[entry.size] == nil {
			var src image.Image = img
			if img.Bounds().Dx() != entry.size || img.Bounds().Dy() != entry.size {
				scaled := image.NewNRGBA(image.Rect(0, 0, entry.size, entry.size))
				draw.CatmullRom.Scale(scaled, scaled.Bounds(), img, img.Bounds(), draw.Src, nil)
				src = scaled
			}
			var out bytes.Buffer
			if err := png.Encode(&out, src); err != nil {
				return nil, err
			}
			encoded[entry.size] = out.Bytes()
		}
		body.WriteString(entry.kind)
		_ = binary.Write(&body, binary.BigEndian, uint32(8+len(encoded[entry.size])))
		body.Write(encoded[entry.size])
	}
	var icon bytes.Buffer
	icon.WriteString("icns")
	_ = binary.Write(&icon, binary.BigEndian, uint32(8+body.Len()))
	icon.Write(body.Bytes())
	return icon.Bytes(), nil
}
