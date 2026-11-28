package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/HengWh/woodwind-music/internal/music"
)

func makeTestPNG(t *testing.T, w, h int, fill color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, fill)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestThemePresetsEmbeddedAndGradientsValid(t *testing.T) {
	seasons := []themeSeason{seasonSpring, seasonSummer, seasonAutumn, seasonWinter}
	for _, season := range seasons {
		for _, dark := range []bool{false, true} {
			for _, portrait := range []bool{false, true} {
				raw := themeBackdropBytes(season, dark, portrait)
				if len(raw) == 0 {
					t.Fatalf("missing embedded backdrop for season=%s dark=%v portrait=%v", season, dark, portrait)
				}
				again := themeBackdropBytes(season, dark, portrait)
				if len(again) != len(raw) || &raw[0] != &again[0] {
					t.Fatalf("expected cached backdrop slice pointer for season=%s dark=%v portrait=%v", season, dark, portrait)
				}
				cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
				if err != nil || format != "jpeg" {
					t.Fatalf("invalid jpeg for season=%s dark=%v portrait=%v: format=%q err=%v", season, dark, portrait, format, err)
				}
				if portrait && cfg.Height <= cfg.Width {
					t.Fatalf("expected portrait aspect for %s tall, got %dx%d", season, cfg.Width, cfg.Height)
				}
				if !portrait && cfg.Width <= cfg.Height {
					t.Fatalf("expected landscape aspect for %s wide, got %dx%d", season, cfg.Width, cfg.Height)
				}
			}
		}
	}

	all := append(append([]themePreset{}, fullSeasonPresets...), softSeasonPresets...)
	for _, pr := range all {
		for _, dark := range []bool{false, true} {
			p := resolveThemePalette(pr.id, dark, false, "", 0)
			if !p.hasBackdrop() {
				t.Fatalf("theme %s (dark=%v) should have a backdrop", pr.id, dark)
			}
			if len(p.scrimGradients) == 0 {
				t.Fatalf("theme %s (dark=%v) failed to parse scrim gradients", pr.id, dark)
			}
			if p.thumbSVG == nil {
				t.Fatalf("theme %s (dark=%v) missing themed seek thumb SVG", pr.id, dark)
			}
			if pr.presentation == presentFull && p.trayBg == 0 {
				t.Fatalf("full theme %s (dark=%v) missing translucent tray background", pr.id, dark)
			}
			if pr.presentation == presentSoft && p.trayBg != 0 {
				t.Fatalf("soft theme %s (dark=%v) should not wrap sections in a tray", pr.id, dark)
			}
		}
	}
}

func TestCustomThemeStoreSaveReloadClear(t *testing.T) {
	dir := t.TempDir()
	store := loadCustomTheme(dir)
	if store.Has() {
		t.Fatal("fresh custom theme store should be empty")
	}

	if _, _, err := store.SetBytes([]byte("not an image")); err == nil {
		t.Fatal("expected error for invalid image bytes")
	}
	if _, _, err := store.SetBytes(make([]byte, maxPlaylistCoverBytes+1)); err == nil {
		t.Fatal("expected error for oversized image")
	}

	pngBytes := makeTestPNG(t, 64, 64, color.RGBA{R: 46, G: 168, B: 210, A: 255})
	url, accent, err := store.SetBytes(pngBytes)
	if err != nil {
		t.Fatalf("SetBytes failed: %v", err)
	}
	if url == "" || accent == 0 {
		t.Fatalf("expected saved url and extracted accent, got url=%q accent=%v", url, accent)
	}

	reloaded := loadCustomTheme(dir)
	gotURL, gotAccent := reloaded.Info()
	if gotURL != url || gotAccent != accent {
		t.Fatalf("reloaded store mismatch: got (%q, %v), want (%q, %v)", gotURL, gotAccent, url, accent)
	}

	// Verify both custom-full and custom-soft resolve cleanly in light & dark modes.
	for _, id := range []themeID{themeCustomFull, themeCustomSoft} {
		for _, dark := range []bool{false, true} {
			p := resolveThemePalette(id, dark, false, gotURL, gotAccent)
			if p.backdropURL != gotURL || !p.hasBackdrop() || len(p.scrimGradients) == 0 || p.thumbSVG == nil {
				t.Fatalf("custom theme %s (dark=%v) did not resolve completely: %+v", id, dark, p)
			}
		}
	}

	// Without a custom image, custom IDs fall back gracefully to default.
	fallback := resolveThemePalette(themeCustomFull, false, false, "", 0)
	if fallback.themeID != themeDefault || fallback.hasBackdrop() {
		t.Fatalf("expected fallback to default when custom image missing, got %s", fallback.themeID)
	}

	if err := reloaded.Clear(); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	if loadCustomTheme(dir).Has() {
		t.Fatal("expected custom theme store to remain empty after Clear")
	}
}

func TestThemeSwitchingDesktopMobileAndPersistence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", dir)
	var a *app
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a = newApp(cx)
		a.setup(cx)
		cx.SetAppearance(core.AppearanceLight)
		return a.view(cx)
	}, nsgotest.Size(1180, 780))

	// Default has no backdrop and no seasonal seek thumb.
	if len(ui.Query("id:theme-backdrop")) != 0 {
		t.Fatal("default theme should not mount theme-backdrop")
	}
	if len(ui.Query("id:progress-theme-thumb")) != 0 {
		t.Fatal("default theme should not mount seasonal progress thumb")
	}

	// Switch to full-screen spring theme on desktop.
	a.post(func() { a.selectTheme(themeSpringFull) })
	ui.WaitUntil(2*time.Second, func() bool { return len(ui.Query("id:theme-backdrop")) > 0 })
	if len(ui.Query("id:progress-theme-thumb")) == 0 {
		t.Fatal("seasonal theme should render progress-theme-thumb on desktop player bar")
	}

	// Orthogonal dark mode switch keeps spring-full active and flips dark state.
	a.post(func() {
		a.set.Appearance = "dark"
		a.cx.SetAppearance(core.AppearanceDark)
		a.applyTheme(a.cx)
		a.themeRev.Update(func(n int) int { return n + 1 })
		a.bump()
	})
	ui.WaitUntil(2*time.Second, func() bool { return a.cx.Dark() && a.palette(a.cx).dark })
	if got := a.palette(a.cx).themeID; got != themeSpringFull {
		t.Fatalf("expected theme to stay spring-full in dark mode, got %s", got)
	}

	// Verify persistence in settings.json.
	persisted := loadSettings(dir)
	if persisted.Theme != string(themeSpringFull) {
		t.Fatalf("expected persisted theme %q, got %q", themeSpringFull, persisted.Theme)
	}

	// Resize to mobile layout and verify portrait backdrop + mini-progress-thumb render.
	ui.Resize(390, 844)
	ui.WaitUntil(2*time.Second, func() bool { return len(ui.Query("id:phone-navigation")) > 0 })
	if len(ui.Query("id:theme-backdrop")) == 0 {
		t.Fatal("mobile layout should mount theme-backdrop")
	}
	if len(ui.Query("id:mini-progress-thumb")) == 0 {
		t.Fatal("mobile mini player should render mini-progress-thumb under seasonal theme")
	}

	// Switch to soft atmosphere theme and then back to default.
	a.post(func() { a.selectTheme(themeWinterSoft) })
	ui.WaitUntil(2*time.Second, func() bool { return a.palette(a.cx).themeID == themeWinterSoft })
	a.post(func() { a.selectTheme(themeDefault) })
	ui.WaitUntil(2*time.Second, func() bool { return len(ui.Query("id:theme-backdrop")) == 0 })
}

func TestThemePickerInSettingsAndCustomActivation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", dir)
	var a *app
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a = newApp(cx)
		a.setup(cx)
		a.settingsInMain = true
		return a.view(cx)
	}, nsgotest.Size(1180, 780))

	// Settings General page contains the theme picker and all preset cards.
	ui.Find("id:settings-theme-picker")
	for _, id := range []string{
		"settings-theme-default",
		"settings-theme-spring-full", "settings-theme-summer-full", "settings-theme-autumn-full", "settings-theme-winter-full",
		"settings-theme-spring-soft", "settings-theme-summer-soft", "settings-theme-autumn-soft", "settings-theme-winter-soft",
		"settings-theme-custom-full", "settings-theme-custom-soft",
		"settings-theme-custom-upload",
	} {
		ui.Find("id:" + id)
	}

	// Press a seasonal preset card directly in settings.
	ui.Press("id:settings-theme-autumn-full")
	ui.WaitUntil(2*time.Second, func() bool { return a.set.Theme == string(themeAutumnFull) })

	// Save a custom image into the store and activate custom-full + clear it.
	pngBytes := makeTestPNG(t, 48, 48, color.RGBA{R: 190, G: 72, B: 145, A: 255})
	if _, _, err := a.customTheme.SetBytes(pngBytes); err != nil {
		t.Fatalf("customTheme.SetBytes: %v", err)
	}
	a.post(func() { a.selectTheme(themeCustomFull) })
	ui.WaitUntil(2*time.Second, func() bool {
		return a.set.Theme == string(themeCustomFull) && len(ui.Query("id:settings-theme-custom-clear")) > 0
	})

	ui.Press("id:settings-theme-custom-clear")
	ui.WaitUntil(2*time.Second, func() bool {
		return a.set.Theme == string(themeDefault) && !a.hasCustomThemeImage()
	})
}

func TestThemeSwitchFromSettingsWindow(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", dir)
	var a *app
	ui := nsgotest.StartApp(t, func(cx *core.Scope) {
		a = newApp(cx)
		cx.SetMainView(a.view)
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS}), nsgotest.Size(1180, 780))

	// Populate Home with both a featured track+album section (start == 1) and
	// a regular album section (start == 0) so browseSection wraps content in
	// translucent trays under full-screen themes without slice aliasing cycles.
	a.post(func() {
		a.homeBusy = false
		a.home = &music.Browse{
			Title: "Home",
			Sections: []music.Section{
				{
					Title: "Daily",
					Tracks: []music.Track{
						{ID: "tr-1", Name: "Spring Wind", Artists: []music.Artist{{ID: "ar-1", Name: "Woodwind"}}},
					},
					Albums: []music.Album{
						{ID: "al-1", Name: "Morning Dew", Artists: []music.Artist{{ID: "ar-1", Name: "Woodwind"}}},
					},
				},
				{
					Title: "Recommended Albums",
					Albums: []music.Album{
						{ID: "al-2", Name: "Blue Sky", Artists: []music.Artist{{ID: "ar-2", Name: "Horizon"}}},
					},
				},
			},
		}
		a.bump()
	})
	ui.Settle()

	ui.Press("id:open-settings")
	if a.settingsWin == nil || a.settingsWin.Closed() {
		t.Fatal("settings window did not open")
	}
	settingsUI := ui.Surface("index:1")
	settingsUI.Find("id:settings-theme-picker")

	// Switch to full-screen seasonal theme from the separate Settings window.
	settingsUI.Press("id:settings-theme-spring-full")
	ui.Settle()
	if a.set.Theme != string(themeSpringFull) {
		t.Fatalf("expected theme %q, got %q", themeSpringFull, a.set.Theme)
	}
	if len(ui.Query("id:theme-backdrop")) == 0 {
		t.Fatal("main window missing theme-backdrop after selecting spring-full")
	}
	if trays := ui.Query("id:theme-section-tray"); len(trays) != 2 {
		t.Fatalf("expected 2 full-screen section trays, got %d", len(trays))
	}

	// Verify both windows remain interactive after switching skins.
	settingsUI.Press("id:settings-theme-winter-soft")
	ui.Settle()
	if a.set.Theme != string(themeWinterSoft) {
		t.Fatalf("expected theme %q, got %q", themeWinterSoft, a.set.Theme)
	}

	ui.Press("id:nav-liked")
	ui.Settle()
	if got := a.route.GetUntracked().page; got != pageLiked {
		t.Fatalf("main window click did not navigate to liked page after theme switch, got %v", got)
	}

	settingsUI.Press("id:settings-theme-default")
	ui.Settle()
	if a.set.Theme != string(themeDefault) {
		t.Fatalf("expected theme %q, got %q", themeDefault, a.set.Theme)
	}
	if len(ui.Query("id:theme-backdrop")) != 0 {
		t.Fatal("main window kept theme-backdrop after switching back to default")
	}
}
