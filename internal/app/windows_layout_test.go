package app

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/HengWh/woodwind-music/internal/music"
)

func TestLocalCoverUsesLoadableSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "音乐 #100%.png")
	u := music.FileURL(path)
	want := u
	if runtime.GOOS == "windows" {
		want = path
	}
	if got := imageSource(u).URI; got != want {
		t.Fatalf("image source = %q, want %q", got, want)
	}
	remote := "https://example.com/cover.png"
	if got := imageSource(remote).URI; got != remote {
		t.Fatalf("remote source changed: %q", got)
	}
}
