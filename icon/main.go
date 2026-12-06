// Command icon builds the Wood & Wind Music raster PNG icons and macOS HIG
// fallback ICNS files from the vector Icon Composer bundle icon/AppIcon.icon.
// Run go run ./icon from the repository root after editing icon/AppIcon.icon.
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
	iconBundle     = "icon/AppIcon.icon"
	fallbackSource = "resources/icon.png"
	legacySource   = "assets/app-icon/source.png"

	canvasSize = 1024
	// Apple macOS HIG icon grid places an 824×824 squircle centered inside a
	// 1024×1024 canvas (100px padding on every side) with a subtle drop shadow.
	macGlyphSize   = 824
	macGlyphOffset = (canvasSize - macGlyphSize) / 2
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
	data, err := renderMasterPNG()
	if err != nil {
		return err
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if img.Bounds().Dx() != canvasSize || img.Bounds().Dy() != canvasSize {
		scaled := image.NewNRGBA(image.Rect(0, 0, canvasSize, canvasSize))
		draw.CatmullRom.Scale(scaled, scaled.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = scaled
		var out bytes.Buffer
		if err := png.Encode(&out, img); err != nil {
			return err
		}
		data = out.Bytes()
	}
	for _, path := range []string{"resources/icon.png", "resources/icon-dev.png", "assets/Icon.png"} {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
	}

	padded := padMacOSIcon(img)
	icnsBytes, err := encodeICNS(padded)
	if err != nil {
		return err
	}
	for _, path := range []string{"resources/icon.icns", "icon/AppIcon.icns"} {
		if err := os.WriteFile(path, icnsBytes, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func renderMasterPNG() ([]byte, error) {
	if ictool := findICTool(); ictool != "" {
		tmp, err := os.MkdirTemp("", "woodwind-icon-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		out := filepath.Join(tmp, "icon.png")
		cmd := exec.Command(ictool,
			iconBundle,
			"--export-image",
			"--output-file", out,
			"--platform", "macOS",
			"--rendition", "Default",
			"--width", "512",
			"--height", "512",
			"--scale", "2",
		)
		if output, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("ictool failed: %w: %s", err, strings.TrimSpace(string(output)))
		}
		return os.ReadFile(out)
	}
	if data, err := os.ReadFile(fallbackSource); err == nil {
		return data, nil
	}
	return os.ReadFile(legacySource)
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

// padMacOSIcon scales src into the Apple macOS HIG 824×824 safe grid centered
// on a 1024×1024 transparent canvas and renders a soft downward drop shadow.
func padMacOSIcon(src image.Image) *image.NRGBA {
	glyph := image.NewNRGBA(image.Rect(0, 0, macGlyphSize, macGlyphSize))
	draw.CatmullRom.Scale(glyph, glyph.Bounds(), src, src.Bounds(), draw.Src, nil)

	// Build shifted alpha mask for the subtle macOS icon drop shadow.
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
			a := glyph.NRGBAAt(x, y).A
			if a > 0 {
				alpha[dy*canvasSize+dx] = float64(a) / 255.0
			}
		}
	}
	blurred := gaussianBlurAlpha(alpha, canvasSize, canvasSize, shadowSigma)

	out := image.NewNRGBA(image.Rect(0, 0, canvasSize, canvasSize))
	for y := 0; y < canvasSize; y++ {
		row := y * canvasSize
		for x := 0; x < canvasSize; x++ {
			sa := blurred[row+x] * shadowOpacity
			if sa > 0 {
				a := uint8(math.Round(math.Min(1, sa) * 255))
				out.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: a})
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
