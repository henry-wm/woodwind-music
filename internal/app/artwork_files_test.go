package app

import (
	"errors"
	"image/color"
	"os"
	"sync"
	"syscall"
	"testing"

	"github.com/HengWh/woodwind-music/internal/music"
)

func TestPlaylistCoverSharedReferencesAndRollback(t *testing.T) {
	dir := t.TempDir()
	s := loadPlaylistCovers(dir)
	first := makeTestPNG(t, 16, 16, color.RGBA{R: 230, A: 255})
	second := makeTestPNG(t, 16, 16, color.RGBA{B: 180, A: 255})
	url, err := s.SetBytes("local", "walks", first)
	if err != nil {
		t.Fatal(err)
	}
	path, ok := music.PathOf(url)
	if !ok {
		t.Fatal(url)
	}
	// A directory cannot be replaced by the temporary index, even as root.
	index := s.indexPath
	s.indexPath = s.dir
	if _, err := s.SetBytes("local", "walks", second); err == nil {
		t.Fatal("replacement succeeded without a writable index")
	}
	if got := s.URL("local", "walks"); got != url {
		t.Fatalf("failed replacement published %q", got)
	}
	if err := s.Clear("local", "walks"); err == nil {
		t.Fatal("reset succeeded without a writable index")
	}
	s.indexPath = index
	if s.URL("local", "walks") != url || loadPlaylistCovers(dir).URL("local", "walks") != url {
		t.Fatal("failed reset changed the live or persisted cover")
	}
	if entries, err := os.ReadDir(s.dir); err != nil || len(entries) != 2 {
		t.Fatalf("expected only the original image and index after rollback: %v, %v", entries, err)
	}

	if shared, err := s.SetBytes("other", "walks", first); err != nil || shared != url {
		t.Fatalf("shared cover: %q, %v", shared, err)
	}
	next, err := s.SetBytes("local", "walks", second)
	if err != nil {
		t.Fatal(err)
	}
	if loadPlaylistCovers(dir).URL("other", "walks") != url {
		t.Fatal("replacement deleted another source's cover")
	}
	if err := s.Clear("other", "walks"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("unreferenced image remained after reset: %v", err)
	}
	if loadPlaylistCovers(dir).URL("local", "walks") != next {
		t.Fatal("reset removed the wrong image")
	}
}

func TestPlaylistCoverConcurrentReuse(t *testing.T) {
	dir := t.TempDir()
	s := loadPlaylistCovers(dir)
	data := makeTestPNG(t, 16, 16, color.RGBA{G: 180, A: 255})
	// Move the last reference between playlists. Both orders must keep the file.
	for range 8 {
		if _, err := s.SetBytes("local", "a", data); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		wg.Go(func() {
			if err := s.Clear("local", "a"); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			if _, err := s.SetBytes("local", "b", data); err != nil {
				t.Error(err)
			}
		})
		wg.Wait()
		if !loadPlaylistCovers(dir).Has("local", "b") {
			t.Fatal("the remaining playlist lost its image")
		}
		if err := s.Clear("local", "b"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCustomThemeReplacementRollback(t *testing.T) {
	dir := t.TempDir()
	s := loadCustomTheme(dir)
	first := makeTestPNG(t, 64, 64, color.RGBA{R: 220, G: 40, A: 255})
	second := makeTestPNG(t, 64, 64, color.RGBA{G: 90, B: 210, A: 255})
	url, accent, err := s.SetBytes(first)
	if err != nil {
		t.Fatal(err)
	}
	index := s.indexPath
	s.indexPath = s.dir
	if _, _, err := s.SetBytes(second); err == nil {
		t.Fatal("replacement succeeded without a writable index")
	}
	if err := s.Clear(); err == nil {
		t.Fatal("reset succeeded without a removable index")
	}
	s.indexPath = index
	if got, col := s.Info(); got != url || col != accent {
		t.Fatalf("failed write changed theme: %q %v", got, col)
	}
	if _, _, err := s.SetBytes(second); err != nil {
		t.Fatal(err)
	}
	path, _ := music.PathOf(url)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("replaced theme image remained: %v", err)
	}
	if !loadCustomTheme(dir).Has() {
		t.Fatal("new theme did not persist")
	}
}

func TestArtworkRemovalRetriesOnlyTemporaryWindowsLocks(t *testing.T) {
	for _, tc := range []struct {
		name      string
		windows   bool
		failure   error
		wantCalls int
		wantErr   error
	}{
		{"released", true, syscall.Errno(32), 2, nil},
		{"locked", true, syscall.Errno(33), 4, syscall.Errno(33)},
		{"other OS", false, syscall.Errno(32), 1, syscall.Errno(32)},
		{"permission", true, os.ErrPermission, 1, os.ErrPermission},
		{"already removed", true, os.ErrNotExist, 1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			err := removeArtworkFile("image.png", func(path string) error {
				calls++
				if tc.name == "released" && calls == 2 {
					return nil
				}
				return &os.PathError{Op: "remove", Path: path, Err: tc.failure}
			}, tc.windows)
			if calls != tc.wantCalls || !errors.Is(err, tc.wantErr) {
				t.Fatalf("remove calls=%d err=%v", calls, err)
			}
		})
	}
}
