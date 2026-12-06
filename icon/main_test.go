package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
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
			if len(doc.Groups) == 0 {
				t.Fatal("expected at least one layer group")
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
			if layerCount != 3 {
				t.Fatalf("expected 3 vector layers, got %d", layerCount)
			}
		})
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
	// Drop shadow should be present subtly just below the bottom edge of the glyph.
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
