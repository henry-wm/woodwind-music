package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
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

	if len(seasonPresets) != 4 {
		t.Fatalf("expected 4 seasonal presets (5 total with classic), got %d", len(seasonPresets))
	}
	for _, pr := range seasonPresets {
		for _, dark := range []bool{false, true} {
			p := resolveThemePalette(pr.id, dark, false, false, "", 0, defaultThemeFrost)
			if !p.hasBackdrop() {
				t.Fatalf("theme %s (dark=%v) should have a backdrop", pr.id, dark)
			}
			if len(p.scrimGradients) == 0 {
				t.Fatalf("theme %s (dark=%v) failed to parse scrim gradients", pr.id, dark)
			}
			if p.thumbSVG == nil {
				t.Fatalf("theme %s (dark=%v) missing themed seek thumb SVG", pr.id, dark)
			}
			if p.trayBg == 0 {
				t.Fatalf("theme %s (dark=%v) missing translucent tray background", pr.id, dark)
			}
			if len(p.frostFilters(20)) == 0 {
				t.Fatalf("theme %s (dark=%v) should produce frost filters at default frost level", pr.id, dark)
			}
		}
	}
}

func TestThemeLegacyMigrationAndFrostScaling(t *testing.T) {
	cases := map[string]themeID{
		"":            themeDefault,
		"default":     themeDefault,
		"spring":      themeSpring,
		"spring-full": themeSpring,
		"spring-soft": themeSpring,
		"summer-full": themeSummer,
		"summer-soft": themeSummer,
		"autumn-full": themeAutumn,
		"autumn-soft": themeAutumn,
		"winter-full": themeWinter,
		"winter-soft": themeWinter,
		"custom-full": themeDefault,
		"custom-soft": themeDefault,
	}
	for raw, want := range cases {
		if got := normalizeThemeID(raw); got != want {
			t.Fatalf("normalizeThemeID(%q) = %q, want %q", raw, got, want)
		}
	}

	// Legacy custom-soft setting migrates to UseCustomBackdrop=true and themeDefault.
	dir := t.TempDir()
	rawJSON := `{"theme":"custom-soft","themeFrost":0}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(rawJSON), 0o600); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	loaded := loadSettings(dir)
	if loaded.Theme != string(themeDefault) || !loaded.UseCustomBackdrop {
		t.Fatalf("expected legacy custom-soft migration to UseCustomBackdrop=true, got theme=%q custom=%v", loaded.Theme, loaded.UseCustomBackdrop)
	}
	if loaded.frostLevel() != 0 {
		t.Fatalf("expected persisted themeFrost=0 to stay 0, got %d", loaded.frostLevel())
	}

	// Frost level 0 disables BackdropFilters while keeping themed progress ornaments active.
	p0 := resolveThemePalette(themeSpring, false, false, false, "", 0, 0)
	p50 := resolveThemePalette(themeSpring, false, false, false, "", 0, 50)
	p100 := resolveThemePalette(themeSpring, false, false, false, "", 0, 100)
	if len(p0.frostFilters(20)) != 0 {
		t.Fatal("frost level 0 should disable backdrop blur filters")
	}
	if !p0.themed || p0.thumbSVG == nil {
		t.Fatal("frost level 0 should keep themed accents and seek thumb intact")
	}
	if len(p50.frostFilters(20)) == 0 || len(p100.frostFilters(20)) == 0 {
		t.Fatal("positive frost levels should produce blur filters")
	}
	_, _, _, a0 := p0.trayBg.Components()
	_, _, _, a50 := p50.trayBg.Components()
	_, _, _, a100 := p100.trayBg.Components()
	if !(a0 < a50 && a50 < a100) {
		t.Fatalf("expected trayBg alpha to increase with frost level, got %.3f, %.3f, %.3f", a0, a50, a100)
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

	for _, dark := range []bool{false, true} {
		p := resolveThemePalette(themeDefault, dark, false, true, gotURL, gotAccent, 80)
		if p.backdropURL != gotURL || !p.hasBackdrop() || len(p.scrimGradients) == 0 || p.thumbSVG == nil {
			t.Fatalf("custom backdrop (dark=%v) did not resolve completely: %+v", dark, p)
		}
		if p.season != seasonCustom {
			t.Fatalf("expected seasonCustom when custom backdrop active, got %s", p.season)
		}
	}

	// Without a custom image, UseCustomBackdrop falls back cleanly to the selected built-in skin.
	fallback := resolveThemePalette(themeDefault, false, false, true, "", 0, defaultThemeFrost)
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

	if len(ui.Query("id:theme-backdrop")) != 0 {
		t.Fatal("default theme should not mount theme-backdrop")
	}
	if len(ui.Query("id:progress-theme-thumb")) != 0 {
		t.Fatal("default theme should not mount seasonal progress thumb")
	}

	// Switch to Spring theme on desktop.
	a.post(func() { a.selectTheme(themeSpring) })
	ui.WaitUntil(2*time.Second, func() bool { return len(ui.Query("id:theme-backdrop")) > 0 })
	if len(ui.Query("id:progress-theme-thumb")) == 0 {
		t.Fatal("seasonal theme should render progress-theme-thumb on desktop player bar")
	}

	// Adjust frosted glass to 0% and verify persistence.
	a.post(func() { a.setThemeFrost(0) })
	ui.WaitUntil(2*time.Second, func() bool { return a.palette(a.cx).frostLevel == 0 })
	if len(a.palette(a.cx).frostFilters(20)) != 0 {
		t.Fatal("frost level 0 should disable blur filters on desktop")
	}

	// Orthogonal dark mode switch keeps spring active and flips dark state.
	a.post(func() {
		a.set.Appearance = "dark"
		a.cx.SetAppearance(core.AppearanceDark)
		a.notifyThemeChanged()
	})
	ui.WaitUntil(2*time.Second, func() bool { return a.cx.Dark() && a.palette(a.cx).dark })
	if got := a.palette(a.cx).themeID; got != themeSpring {
		t.Fatalf("expected theme to stay spring in dark mode, got %s", got)
	}

	persisted := loadSettings(dir)
	if persisted.Theme != string(themeSpring) {
		t.Fatalf("expected persisted theme %q, got %q", themeSpring, persisted.Theme)
	}
	if persisted.frostLevel() != 0 {
		t.Fatalf("expected persisted frost level 0, got %d", persisted.frostLevel())
	}

	// Resize to mobile layout and verify portrait backdrop + mini-progress-thumb + frost sync.
	ui.Resize(390, 844)
	ui.WaitUntil(2*time.Second, func() bool { return len(ui.Query("id:phone-navigation")) > 0 })
	if len(ui.Query("id:theme-backdrop")) == 0 {
		t.Fatal("mobile layout should mount theme-backdrop")
	}
	if len(ui.Query("id:mini-progress-thumb")) == 0 {
		t.Fatal("mobile mini player should render mini-progress-thumb under seasonal theme")
	}
	a.post(func() { a.setThemeFrost(85) })
	ui.WaitUntil(2*time.Second, func() bool { return a.palette(a.cx).frostLevel == 85 })
	if len(a.palette(a.cx).frostFilters(22)) == 0 {
		t.Fatal("mobile frost level 85 should enable backdrop blur filters")
	}

	a.post(func() { a.selectTheme(themeWinter) })
	ui.WaitUntil(2*time.Second, func() bool { return a.palette(a.cx).themeID == themeWinter })
	a.post(func() { a.selectTheme(themeDefault) })
	ui.WaitUntil(2*time.Second, func() bool { return len(ui.Query("id:theme-backdrop")) == 0 })
}

func assertSeasonalForegroundFilters(t *testing.T, v *nsgotest.View, whitenSnow bool) {
	t.Helper()
	var got, want []core.Filter
	if v.Style.Effects != nil {
		got = v.Style.Effects.Filters
	}
	if whitenSnow {
		want = []core.Filter{core.Saturate(0.38), core.Brightness(1.29)}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("foreground %q filters = %+v, want %+v", v.Props.TestID, got, want)
	}
}

func TestThemeDesktopSeasonalBackdrops(t *testing.T) {
	for _, os := range []core.OS{core.OSMacOS, core.OSWindows} {
		t.Run(string(os), func(t *testing.T) {
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
			var a *app
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a = newApp(cx)
				return a.view(cx)
			}, nsgotest.Size(1200, 750), nsgotest.Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop}))

			for _, id := range []themeID{themeSpring, themeSummer, themeAutumn, themeWinter} {
				ui.Post(func() { a.selectTheme(id) })
				hasHorizon := id == themeSummer || id == themeWinter

				for _, dark := range []bool{false, true} {
					appearance := core.AppearanceLight
					if dark {
						appearance = core.AppearanceDark
					}
					foregroundName := "branch.png"
					switch id {
					case themeSummer:
						foregroundName = "sun_light.png"
						if dark {
							foregroundName = "sun_dark.png"
						}
					case themeWinter:
						foregroundName = "snowflakes.png"
					}
					foregroundData := cachedThemeArtwork("themes/" + string(id) + "/" + foregroundName)
					cfg, err := png.DecodeConfig(bytes.NewReader(foregroundData))
					if err != nil || cfg.Width != 704 {
						t.Fatalf("expected 704px wide PNG foreground for %s, got %dx%d (%v)", id, cfg.Width, cfg.Height, err)
					}

					ui.Post(func() { a.cx.SetAppearance(appearance) })
					ui.Settle()
					for _, size := range []core.Size{
						{Width: 1200, Height: 750},
						{Width: 1600, Height: 700},
						{Width: 680, Height: 820},
					} {
						ui.Resize(size.Width, size.Height)
						portrait := size.Height > size.Width
						backdrop := ui.Find("id:theme-backdrop")
						img := backdrop.Children[0].Image
						path := "themes/" + string(id) + "/" + themeBackdropVariant(dark, portrait) + ".jpg"
						wantPosition := core.ObjectPosition{}
						if hasHorizon {
							wantPosition.X = core.PositionEnd
							if portrait {
								path = "themes/" + string(id) + "_" + themeBackdropVariant(dark, true) + ".jpg"
							} else {
								wantPosition.Y = core.PositionEnd
							}
						}
						want := cachedThemeArtwork(path)
						if len(want) == 0 || img.ResizeMode != core.Cover || img.Position != wantPosition || !bytes.Equal(img.Source.Data, want) {
							t.Fatalf("window %v, dark=%v: wrong seasonal background or alignment for %s", size, dark, path)
						}
						if !portrait && id != themeAutumn {
							cfg, _, err := image.DecodeConfig(bytes.NewReader(img.Source.Data))
							if err != nil || cfg.Width != 3840 || cfg.Height != 2560 {
								t.Fatalf("expected 3840×2560 desktop background for %s, got %dx%d (%v)", path, cfg.Width, cfg.Height, err)
							}
						}

						foreground := ui.Find("id:theme-foreground")
						assertSeasonalForegroundFilters(t, foreground, id == themeWinter && !dark)
						b, frame := foreground.Bounds(), backdrop.Bounds()
						if b.Size != (core.Size{Width: 176, Height: 132}) ||
							b.Origin.Y != frame.Origin.Y+8 ||
							b.Origin.X+b.Size.Width != frame.Origin.X+frame.Size.Width ||
							foreground.Image.ResizeMode != core.Contain || !bytes.Equal(foreground.Image.Source.Data, foregroundData) {
							t.Fatalf("window %v, dark=%v: misplaced or wrong foreground: foreground=%+v backdrop=%+v", size, dark, b, frame)
						}
					}
				}
			}
		})
	}
}

func TestThemeAndroidUsesCompleteSeasonalBackdrops(t *testing.T) {
	t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
	var a *app
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a = newApp(cx)
		cx.SetAppearance(core.AppearanceLight)
		return a.view(cx)
	}, nsgotest.Size(390, 844), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone}))
	for _, id := range []themeID{themeSpring, themeSummer, themeAutumn, themeWinter} {
		ui.Post(func() { a.selectTheme(id) })
		ui.Settle()
		img := ui.Find("id:theme-backdrop").Children[0].Image
		if ui.Exists("id:theme-foreground") || img.Position != (core.ObjectPosition{}) ||
			!bytes.Equal(img.Source.Data, themeBackdropBytes(seasonForTheme(id), false, true)) {
			t.Fatalf("Android should use the complete portrait illustration for %s", id)
		}
	}
}

func TestThemePickerInSettingsAndCustomActivation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", dir)
	var a *app
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a = newApp(cx)
		a.setup(cx)
		a.settingsInMain = true
		cx.SetAppearance(core.AppearanceLight)
		return a.view(cx)
	}, nsgotest.Size(1180, 780))

	optionIDs := []string{
		"settings-theme-default", "settings-theme-spring", "settings-theme-summer",
		"settings-theme-autumn", "settings-theme-winter", "settings-theme-custom-upload",
	}
	assertOptions := func(t *testing.T, columns int) {
		t.Helper()
		options := ui.Find("id:settings-theme-options")
		if len(options.Children) != len(optionIDs) {
			t.Fatalf("got %d skin options, want %d", len(options.Children), len(optionIDs))
		}
		cardSize := options.Children[0].Frame.Size
		for i, id := range optionIDs {
			option := options.Children[i]
			if option.Props.TestID != id {
				t.Errorf("skin option %d = %q, want %q", i, option.Props.TestID, id)
			}
			frame := option.Frame
			rowStart := options.Children[i-i%columns].Frame
			columnStart := options.Children[i%columns].Frame
			if frame.Origin.X != columnStart.Origin.X || frame.Origin.Y != rowStart.Origin.Y ||
				i%columns > 0 && frame.Origin.X <= options.Children[i-1].Frame.Origin.X ||
				i >= columns && frame.Origin.Y <= options.Children[i-columns].Frame.Origin.Y {
				t.Errorf("card %s at %v, want row %d column %d", id, frame.Origin, i/columns, i%columns)
			}
			widthDifference := frame.Size.Width - cardSize.Width
			if widthDifference < -1 || widthDifference > 1 || frame.Size.Height != cardSize.Height ||
				frame.Origin.X+frame.Size.Width > options.Frame.Size.Width {
				t.Errorf("card %s doesn't fit the uniform grid: %v, grid width %v", id, frame, options.Frame.Size.Width)
			}
		}
	}
	assertArtwork := func(dark bool) {
		t.Helper()
		for _, season := range []themeSeason{seasonSpring, seasonSummer, seasonAutumn, seasonWinter} {
			foreground := ui.FindMounted("id:settings-theme-foreground-" + string(season))
			if !bytes.Equal(foreground.Image.Source.Data, seasonalForegroundBytes(season, dark)) {
				t.Fatalf("skin card for %s shows the wrong foreground", season)
			}
			b, preview := foreground.Frame, foreground.Parent.Frame
			if b.Origin.X < 0 || b.Origin.Y != 3 || b.Origin.X+b.Size.Width != preview.Size.Width ||
				b.Origin.Y+b.Size.Height > preview.Size.Height {
				t.Fatalf("skin card for %s clips its foreground: foreground=%v preview=%v", season, b, preview)
			}
			backdrop := foreground.Parent.Children[0].Image.Source.Data
			cfg, _, err := image.DecodeConfig(bytes.NewReader(backdrop))
			if err != nil || cfg.Width != 540 || cfg.Height != 360 {
				t.Fatalf("skin card for %s should use its thumbnail, got %dx%d (%v)", season, cfg.Width, cfg.Height, err)
			}
			assertSeasonalForegroundFilters(t, foreground, season == seasonWinter && !dark)
		}
	}
	assertOptions(t, 3)
	assertArtwork(false)
	ui.Post(func() { a.cx.SetAppearance(core.AppearanceDark) })
	ui.Settle()
	assertArtwork(true)
	ui.Post(func() { a.cx.SetAppearance(core.AppearanceLight) })
	ui.Settle()
	if !ui.Find("id:settings-theme-default").Props.Selected || !ui.Find("id:settings-theme-frost").Props.Disabled {
		t.Fatal("classic should be selected with the frost slider disabled")
	}
	// Soft atmosphere and dual custom skin cards must be gone.
	for _, removed := range []string{
		"settings-theme-spring-soft", "settings-theme-summer-soft",
		"settings-theme-autumn-soft", "settings-theme-winter-soft",
		"settings-theme-custom-full", "settings-theme-custom-soft",
	} {
		if len(ui.Query("id:"+removed)) != 0 {
			t.Fatalf("removed preset %q should not be rendered", removed)
		}
	}

	// Press a seasonal preset card directly in settings.
	ui.Press("id:settings-theme-autumn")
	ui.WaitUntil(2*time.Second, func() bool { return a.set.Theme == string(themeAutumn) })

	// The custom option opens the host file picker and applies the picked image.
	pngBytes := makeTestPNG(t, 48, 48, color.RGBA{R: 190, G: 72, B: 145, A: 255})
	imagePath := filepath.Join(dir, "backdrop.png")
	if err := os.WriteFile(imagePath, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	ui.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: imagePath}} }
	ui.Press("id:settings-theme-custom-upload")
	ui.WaitUntil(2*time.Second, func() bool {
		return a.set.UseCustomBackdrop && len(ui.Query("id:settings-theme-custom-clear")) > 0 && len(ui.Query("id:settings-theme-custom-apply")) > 0
	})

	if custom := ui.Find("id:settings-theme-custom-apply"); !custom.Props.Selected ||
		custom.Parent.ID != ui.Find("id:settings-theme-options").ID {
		t.Fatal("the uploaded background should be selected in the same grid")
	}

	// Selecting a seasonal skin deactivates custom backdrop while keeping the saved custom image.
	ui.Press("id:settings-theme-summer")
	ui.WaitUntil(2*time.Second, func() bool { return a.set.Theme == string(themeSummer) && !a.set.UseCustomBackdrop })
	if !a.hasCustomThemeImage() {
		t.Fatal("switching to a seasonal skin should keep the uploaded custom background available")
	}

	// Clicking the custom background preview re-activates it.
	ui.Press("id:settings-theme-custom-apply")
	ui.WaitUntil(2*time.Second, func() bool { return a.set.UseCustomBackdrop })

	originalURL, _ := a.customThemeInfo()
	originalOption := ui.Find("id:settings-theme-custom-apply").ID
	replacement := makeTestPNG(t, 48, 48, color.RGBA{R: 72, G: 190, B: 145, A: 255})
	if err := os.WriteFile(imagePath, replacement, 0o600); err != nil {
		t.Fatal(err)
	}
	ui.Press("id:settings-theme-custom-upload")
	ui.WaitUntil(2*time.Second, func() bool {
		url, _ := a.customThemeInfo()
		return url != "" && url != originalURL &&
			ui.Find("id:settings-theme-custom-apply").ID != originalOption && len(ui.FilePicks) == 2
	})

	// Removing custom background clears it and falls back cleanly to the selected built-in skin.
	ui.Press("id:settings-theme-custom-clear")
	ui.WaitUntil(2*time.Second, func() bool {
		return !a.set.UseCustomBackdrop && !a.hasCustomThemeImage() && a.set.Theme == string(themeSummer)
	})

	ui.Resize(390, 844)
	ui.WaitUntil(2*time.Second, func() bool { return len(ui.Query("id:phone-settings")) > 0 })
	a.post(func() { a.settingsPage = "general"; a.bump() })
	ui.WaitUntil(2*time.Second, func() bool { return len(ui.Query("id:settings-theme-frost")) > 0 })
	assertOptions(t, 2)
	ui.Resize(320, 568)
	assertOptions(t, 2)
	assertArtwork(false)
}

func TestThemeFrostSliderDragCommitsOnRelease(t *testing.T) {
	for _, layout := range []struct {
		name          string
		width, height core.Points
		os            core.OS
	}{
		{name: "desktop", width: 1180, height: 560, os: core.OSWindows},
		{name: "phone", width: 390, height: 780, os: core.OSAndroid},
	} {
		t.Run(layout.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", dir)
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a := newApp(cx)
				a.set.Theme = string(themeSpring)
				a.settingsInMain = true
				a.settingsPage = "general"
				a.setup(cx)
				return a.view(cx)
			}, nsgotest.Size(layout.width, layout.height), nsgotest.Environment(core.Environment{OS: layout.os}))

			const sliderID = "id:settings-theme-frost"
			const valueID = "id:settings-theme-frost-value"
			const scrollID = "id:settings-content"
			scroll := ui.Find(scrollID)
			ui.ScrollTo(scrollID, core.Point{Y: scroll.Content.Height - scroll.Frame.Size.Height})
			offset := ui.Find(scrollID).Offset.Y
			if offset <= 0 {
				t.Fatal("test must scroll to reach the frost slider")
			}
			slider := ui.Find(sliderID)
			width, centerY := slider.Frame.Size.Width, slider.Frame.Size.Height/2
			finger := ui.Touch(sliderID, core.Point{X: width / 2, Y: centerY})
			finger.Move(core.Point{X: width / 4, Y: centerY})
			first := ui.Find(valueID).Text
			finger.Move(core.Point{X: width + 10, Y: centerY})
			if got := ui.Find(valueID).Text; got == first || got != "100%" {
				t.Fatalf("frost preview changed from %q to %q, want an update to 100%% while dragging", first, got)
			}
			if got := ui.Find(sliderID).ID; got != slider.ID {
				t.Fatal("slider remounted while the gesture was active")
			}
			if got := loadSettings(dir).frostLevel(); got != defaultThemeFrost {
				t.Fatalf("frost level was saved during the gesture: got %d, want %d", got, defaultThemeFrost)
			}
			finger.Lift()

			if got := loadSettings(dir).frostLevel(); got != 100 {
				t.Fatalf("saved frost level after release = %d, want 100", got)
			}
			if got := ui.Find(valueID).Text; got != "100%" {
				t.Fatalf("displayed frost level after release = %q, want 100%%", got)
			}
			if got := ui.Find(scrollID).Offset.Y; got != offset {
				t.Fatalf("scroll offset after release = %v, want %v", got, offset)
			}

			const thumbID = "id:settings-theme-frost-thumb"
			thumb := ui.Find(thumbID).Frame.Size
			finger = ui.Touch(thumbID, core.Point{X: thumb.Width / 2, Y: thumb.Height / 2})
			finger.Move(core.Point{X: -width, Y: thumb.Height / 2})
			finger.Lift()
			if got := loadSettings(dir).frostLevel(); got != 0 {
				t.Fatalf("saved frost level after dragging to the left = %d, want 0", got)
			}
		})
	}
}

func TestThemeSwitchFromSettingsDialog(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", dir)
	var a *app
	ui := nsgotest.StartApp(t, func(cx *core.Scope) {
		a = newApp(cx)
		cx.SetMainView(a.view)
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS}), nsgotest.Size(1180, 780))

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
	ui.Find("id:settings-dialog")
	ui.Find("id:settings-theme-picker")

	ui.Press("id:settings-theme-spring")
	ui.Settle()
	if a.set.Theme != string(themeSpring) {
		t.Fatalf("expected theme %q, got %q", themeSpring, a.set.Theme)
	}
	if len(ui.Query("id:theme-backdrop")) == 0 {
		t.Fatal("main window missing theme-backdrop after selecting spring")
	}
	if trays := ui.Query("id:theme-section-tray"); len(trays) != 2 {
		t.Fatalf("expected 2 section trays, got %d", len(trays))
	}

	ui.Press("id:settings-theme-winter")
	ui.Settle()
	if a.set.Theme != string(themeWinter) {
		t.Fatalf("expected theme %q, got %q", themeWinter, a.set.Theme)
	}

	const scrollID = "id:settings-content"
	scroll := ui.Find(scrollID)
	ui.ScrollTo(scrollID, core.Point{Y: max(0, scroll.Content.Height-scroll.Frame.Size.Height)})
	slider := ui.Find("id:settings-theme-frost")
	ui.Drag("id:settings-theme-frost-thumb", core.Point{X: -slider.Frame.Size.Width})
	if got := loadSettings(dir).frostLevel(); got != 0 {
		t.Fatalf("saved frost level after dragging in the settings panel = %d, want 0", got)
	}
	ui.ScrollTo(scrollID, core.Point{})

	ui.Press("id:settings-theme-default")
	ui.Settle()
	if a.set.Theme != string(themeDefault) {
		t.Fatalf("expected theme %q, got %q", themeDefault, a.set.Theme)
	}
	if len(ui.Query("id:theme-backdrop")) != 0 {
		t.Fatal("main window kept theme-backdrop after switching back to default")
	}

	ui.Press("id:settings-close")
	ui.Press("id:nav-liked")
	if got := a.route.GetUntracked().page; got != pageLiked {
		t.Fatalf("main window did not navigate after settings closed: %v", got)
	}
}
