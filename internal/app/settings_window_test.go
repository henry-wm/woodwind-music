package app

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDesktopSettingsDialog(t *testing.T) {
	for _, platform := range []struct {
		name string
		os   core.OS
	}{
		{"macOS", core.OSMacOS},
		{"Windows", core.OSWindows},
	} {
		t.Run(platform.name, func(t *testing.T) {
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
			var a *app
			ui := nsgotest.StartApp(t, func(cx *core.Scope) {
				a = newApp(cx)
				a.setup(cx)
				reviewTrack(a)
				a.closeNowPlaying()
				a.open(route{page: pageLiked})
				cx.SetMainView(a.view)
			}, nsgotest.Environment(core.Environment{OS: platform.os, Idiom: core.IdiomDesktop, Locale: "en"}), nsgotest.Size(880, 580))

			ui.Press("id:open-settings")
			dialog := ui.Find("id:settings-dialog")
			if dialog.Props.Role != core.RoleDialog || len(ui.Surfaces()) != 1 {
				t.Fatal("settings did not open as a dialog in the main surface")
			}
			small := dialog.Bounds()
			close := ui.Find("id:settings-close").Bounds()
			if small.Origin.X <= 0 || small.Origin.Y < 40 ||
				small.Origin.X+small.Size.Width >= 880 || small.Origin.Y+small.Size.Height >= 580 ||
				close.Origin.X < small.Origin.X+small.Size.Width-64 ||
				close.Origin.Y < small.Origin.Y || close.Origin.Y+close.Size.Height > small.Origin.Y+48 {
				t.Fatalf("dialog or close button is misplaced: dialog=%+v close=%+v", small, close)
			}
			ui.Resize(1180, 780)
			large := ui.Find("id:settings-dialog").Bounds()
			if large.Size.Width <= small.Size.Width || large.Size.Height <= small.Size.Height {
				t.Fatalf("dialog did not grow with the main window: small=%+v large=%+v", small, large)
			}

			ui.Post(a.bump)
			ui.Settle()
			if ui.Find("id:settings-dialog").ID != dialog.ID {
				t.Fatal("a library update remounted the settings dialog")
			}
			home := ui.Find("id:nav-home").Bounds()
			ui.PressAt("id:app-root", core.Point{X: home.Origin.X + 16, Y: home.Origin.Y + home.Size.Height/2})
			ui.Find("id:settings-dialog")
			ui.Key("mod+[")
			if a.route.GetUntracked().page != pageLiked {
				t.Fatal("a shortcut changed the library route behind settings")
			}

			ui.Key("mod+f")
			if !ui.Find("id:settings-search").Focused {
				t.Fatal("Find did not focus settings search")
			}
			ui.Press("id:settings-nav-playback")
			ui.Press("id:settings-normalize")
			ui.Press("id:settings-nav-plugins")
			ui.Press("id:plugin-marketplace")
			if got := ui.OpenedURLs; len(got) != 1 || got[0] != "https://music.egoist.dev/plugins/" {
				t.Fatalf("opened %v, want the English marketplace URL", got)
			}
			ui.Press("id:plugin-install")
			ui.Press("id:plugin-install-github")
			ui.Find("id:plugin-dialog")
			ui.Key("escape")
			ui.WaitForGone("id:plugin-dialog", time.Second)
			ui.Find("id:settings-dialog")
			ui.Key("escape")
			ui.WaitForGone("id:settings-dialog", time.Second)

			ui.Key("mod+,")
			ui.Find("id:settings-dialog")
			ui.Key("mod+w")
			ui.WaitForGone("id:settings-dialog", time.Second)
			ui.Press("id:open-settings")
			ui.Press("id:settings-close")
			ui.WaitForGone("id:settings-dialog", time.Second)
			if track := a.pl.Current(); a.route.GetUntracked().page != pageLiked || track == nil || track.ID != "review" {
				t.Fatal("closing settings lost the library route or playback queue")
			}
		})
	}
}

type testWindowsTray struct{ registered bool }

func (*testWindowsTray) Remove()            {}
func (t *testWindowsTray) Registered() bool { return t.registered }

func TestWindowsMainWindowCloseToTray(t *testing.T) {
	t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
	var a *app
	var w *desktop.Window
	tray := &testWindowsTray{registered: true}
	ui := nsgotest.StartApp(t, func(cx *core.Scope) {
		desktop.SetShutdownMode(cx, desktop.ShutdownOnExplicit)
		a = newApp(cx)
		a.tray = tray
		cx.SetMainView(a.view)
		w = desktop.MainWindow(cx)
		a.bindMainWindow(w)
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows}), nsgotest.Size(1180, 780))
	if ui.CloseWindow() || w.Visible() || ui.Quits != 0 {
		t.Fatal("close destroyed or retained a visible window with a registered tray")
	}
	ui.Post(a.showMain)
	ui.Settle()
	if !w.Visible() || w.Closed() || desktop.MainWindow(a.cx) != w {
		t.Fatal("tray restore did not reuse the preserved main window")
	}
	tray.registered = false
	ui.CloseWindow()
	if ui.Quits != 1 {
		t.Fatal("close without a registered tray did not ask the app to quit")
	}
}
