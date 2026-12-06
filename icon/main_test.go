package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestAppIconBundleAssets(t *testing.T) {
	for _, bundle := range []string{"AppIcon.icon", "AppIcon-dev.icon", "../assets/AppIcon.icon"} {
		t.Run(bundle, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(bundle, "icon.json"))
			if err != nil {
				t.Fatalf("read icon.json: %v", err)
			}
			var doc struct {
				Groups []struct {
					Layers []struct {
						ImageName string `json:"image-name"`
					} `json:"layers"`
				} `json:"groups"`
			}
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatalf("parse icon.json: %v", err)
			}
			if len(doc.Groups) < 3 {
				t.Fatalf("expected at least 3 layered groups for Liquid Glass depth, got %d", len(doc.Groups))
			}
			layerCount := 0
			for _, g := range doc.Groups {
				for _, l := range g.Layers {
					layerCount++
					svgPath := filepath.Join(bundle, "Assets", l.ImageName)
					svg, err := os.ReadFile(svgPath)
					if err != nil {
						t.Fatalf("missing layer asset %s: %v", svgPath, err)
					}
					if !bytes.Contains(svg, []byte("<svg")) {
						t.Fatalf("asset %s is not an SVG", svgPath)
					}
				}
			}
			if layerCount != 4 {
				t.Fatalf("expected 4 vector layers, got %d", layerCount)
			}
		})
	}
}

func TestAndroidAdaptiveIcons(t *testing.T) {
	decode := func(name string) image.Image {
		t.Helper()
		f, err := os.Open(filepath.Join("android", name))
		if err != nil {
			t.Fatalf("open android/%s: %v", name, err)
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			t.Fatalf("decode android/%s: %v", name, err)
		}
		if b := img.Bounds(); b.Dx() != androidAdaptiveSize || b.Dy() != androidAdaptiveSize {
			t.Fatalf("android/%s size = %v, want %dx%d", name, b, androidAdaptiveSize, androidAdaptiveSize)
		}
		return img
	}

	bg := decode("background.png")
	for _, pt := range []image.Point{{0, 0}, {androidAdaptiveSize - 1, 0}, {0, androidAdaptiveSize - 1}, {androidAdaptiveSize - 1, androidAdaptiveSize - 1}} {
		if _, _, _, a := bg.At(pt.X, pt.Y).RGBA(); a != 0xffff {
			t.Fatalf("background corner %v alpha = %#x, want fully opaque", pt, a)
		}
	}

	for _, name := range []string{"foreground.png", "monochrome.png"} {
		img := decode(name)
		// Outer corners must be transparent so Android masks clip only the background.
		for _, pt := range []image.Point{{0, 0}, {40, 40}, {androidAdaptiveSize - 1, androidAdaptiveSize - 1}} {
			if _, _, _, a := img.At(pt.X, pt.Y).RGBA(); a != 0 {
				t.Fatalf("%s corner %v alpha = %#x, want transparent", name, pt, a)
			}
		}
		// Center artwork must have visible silhouette pixels.
		var opaque int
		for y := 90; y < androidAdaptiveSize-90; y++ {
			for x := 90; x < androidAdaptiveSize-90; x++ {
				if _, _, _, a := img.At(x, y).RGBA(); a > 0x8000 {
					opaque++
				}
			}
		}
		if opaque < 5000 {
			t.Fatalf("%s has too few visible pixels (%d)", name, opaque)
		}
	}
}

func TestPadMacOSIconGeometry(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, canvasSize, canvasSize))
	for y := 0; y < canvasSize; y++ {
		for x := 0; x < canvasSize; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 220, G: 30, B: 50, A: 255})
		}
	}
	padded := padMacOSIcon(src)
	if b := padded.Bounds(); b.Dx() != canvasSize || b.Dy() != canvasSize {
		t.Fatalf("got bounds %v, want %dx%d", b, canvasSize, canvasSize)
	}
	if a := padded.NRGBAAt(0, 0).A; a != 0 {
		t.Fatalf("expected transparent corner (0,0), got alpha=%d", a)
	}
	if a := padded.NRGBAAt(canvasSize/2, macGlyphOffset+10).A; a != 255 {
		t.Fatalf("expected opaque glyph inside macOS safe grid, got alpha=%d", a)
	}
	if a := padded.NRGBAAt(canvasSize/2, macGlyphOffset+macGlyphSize+10).A; a == 0 || a == 255 {
		t.Fatalf("expected soft shadow below glyph, got alpha=%d", a)
	}
}

func TestEncodeICNS(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	data, err := encodeICNS(src)
	if err != nil {
		t.Fatal(err)
	}
	if string(data[:4]) != "icns" {
		t.Fatalf("bad magic %q", data[:4])
	}
	if got := int(binary.BigEndian.Uint32(data[4:8])); got != len(data) {
		t.Fatalf("header length %d != %d", got, len(data))
	}
	count := 0
	for off := 8; off < len(data); {
		size := int(binary.BigEndian.Uint32(data[off+4 : off+8]))
		if !bytes.HasPrefix(data[off+8:], []byte("\x89PNG")) {
			t.Fatalf("entry %s is not PNG", data[off:off+4])
		}
		count++
		off += size
	}
	if count != len(icnsEntries) {
		t.Fatalf("got %d entries, want %d", count, len(icnsEntries))
	}
}
