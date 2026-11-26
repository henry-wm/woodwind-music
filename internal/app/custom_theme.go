package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
	_ "golang.org/x/image/webp"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
)

type customThemeMeta struct {
	File      string `json:"file"`
	AccentHex uint32 `json:"accentHex,omitempty"`
}

// customThemeStore persists the user's uploaded theme background image and
// its extracted dominant accent color inside the app data directory.
type customThemeStore struct {
	mu        sync.RWMutex
	dir       string
	indexPath string
	meta      customThemeMeta
}

func loadCustomTheme(dataDir string) *customThemeStore {
	s := &customThemeStore{}
	if dataDir == "" {
		return s
	}
	s.dir = filepath.Join(dataDir, "theme")
	s.indexPath = filepath.Join(s.dir, "index.json")
	raw, err := os.ReadFile(s.indexPath)
	if err != nil {
		return s
	}
	var m customThemeMeta
	if err := json.Unmarshal(raw, &m); err != nil {
		return s
	}
	if m.File == "" || filepath.Base(m.File) != m.File {
		return s
	}
	if _, err := os.Stat(filepath.Join(s.dir, m.File)); err != nil {
		return s
	}
	s.meta = m
	return s
}

func (s *customThemeStore) Info() (url string, accent core.Color) {
	if s == nil || s.dir == "" {
		return "", 0
	}
	s.mu.RLock()
	m := s.meta
	s.mu.RUnlock()
	if m.File == "" {
		return "", 0
	}
	var col core.Color
	if m.AccentHex != 0 {
		col = core.RGB(m.AccentHex)
	}
	return music.FileURL(filepath.Join(s.dir, m.File)), col
}

func (s *customThemeStore) Has() bool {
	u, _ := s.Info()
	return u != ""
}

func (s *customThemeStore) SetBytes(data []byte) (string, core.Color, error) {
	if s == nil || s.dir == "" {
		return "", 0, errors.New("custom theme storage unavailable")
	}
	if len(data) == 0 {
		return "", 0, errCoverInvalid
	}
	if len(data) > maxPlaylistCoverBytes {
		return "", 0, errCoverTooLarge
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return "", 0, errCoverInvalid
	}
	ext := coverExtension(format)
	if ext == "" {
		return "", 0, errCoverInvalid
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return "", 0, err
	}

	accent := dominantColor(data)
	var accentHex uint32
	if accent != 0 {
		r, g, b, _ := accent.Components()
		accentHex = rgbHex(r, g, b)
	}

	sum := sha256.Sum256(data)
	name := "custom-" + hex.EncodeToString(sum[:12]) + ext
	target := filepath.Join(s.dir, name)
	if err := writeFileAtomic(target, data, 0o600); err != nil {
		return "", 0, err
	}

	s.mu.Lock()
	old := s.meta.File
	s.meta = customThemeMeta{File: name, AccentHex: accentHex}
	raw, _ := json.MarshalIndent(s.meta, "", "  ")
	writeErr := writeFileAtomic(s.indexPath, raw, 0o600)
	if writeErr != nil {
		s.meta.File = old
		s.mu.Unlock()
		return "", 0, writeErr
	}
	s.mu.Unlock()

	if old != "" && old != name {
		_ = os.Remove(filepath.Join(s.dir, old))
	}
	return music.FileURL(target), accent, nil
}

func (s *customThemeStore) Clear() error {
	if s == nil || s.dir == "" {
		return nil
	}
	s.mu.Lock()
	old := s.meta.File
	s.meta = customThemeMeta{}
	_ = os.Remove(s.indexPath)
	s.mu.Unlock()
	if old != "" {
		_ = os.Remove(filepath.Join(s.dir, old))
	}
	return nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (a *app) customThemeInfo() (string, core.Color) {
	if a.customTheme == nil {
		return "", 0
	}
	return a.customTheme.Info()
}

func (a *app) hasCustomThemeImage() bool {
	return a.customTheme != nil && a.customTheme.Has()
}

func (a *app) pickCustomThemeBackground(activate themeID) {
	if a.customTheme == nil || a.dataDir == "" {
		return
	}
	a.cx.PickFiles(core.PickFilesOptions{
		Limit:     1,
		Types:     []string{"image/png", "image/jpeg", "image/webp", ".png", ".jpg", ".jpeg", ".webp"},
		TypesName: i18n.T("Images"),
		Title:     i18n.T("Choose Theme Background"),
		Button:    i18n.T("Choose"),
	}, func(files []core.File, err error) {
		if err != nil {
			a.post(func() { a.say(err.Error()) })
			return
		}
		if len(files) == 0 {
			return
		}
		file := files[0]
		go func() {
			if file.Temporary && file.Path != "" {
				defer os.Remove(file.Path)
			}
			data, readErr := readPickedCover(file)
			var setErr error
			if readErr == nil {
				_, _, setErr = a.customTheme.SetBytes(data)
			} else {
				setErr = readErr
			}
			a.post(func() {
				if setErr != nil {
					switch {
					case errors.Is(setErr, errCoverTooLarge):
						a.say(i18n.T("Image is too large (max 20 MB)"))
					case errors.Is(setErr, errCoverInvalid):
						a.say(i18n.T("Please choose a PNG, JPEG, or WebP image"))
					default:
						a.say(setErr.Error())
					}
					return
				}
				target := activate
				if !target.isCustom() {
					if normalizeThemeID(a.set.Theme) == themeCustomSoft {
						target = themeCustomSoft
					} else {
						target = themeCustomFull
					}
				}
				a.set.Theme = string(target)
				a.set.save()
				a.applyTheme(a.cx)
				if a.themeRev != nil {
					a.themeRev.Update(func(n int) int { return n + 1 })
				}
				a.say(i18n.T("Theme background updated"))
				a.bump()
			})
		}()
	})
}

func (a *app) clearCustomThemeBackground() {
	if a.customTheme == nil {
		return
	}
	_ = a.customTheme.Clear()
	if normalizeThemeID(a.set.Theme).isCustom() {
		a.set.Theme = string(themeDefault)
		a.set.save()
		a.applyTheme(a.cx)
	}
	if a.themeRev != nil {
		a.themeRev.Update(func(n int) int { return n + 1 })
	}
	a.say(i18n.T("Custom background removed"))
	a.bump()
}
