package app

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestDropdownPopupSurfaceAndPlacement(t *testing.T) {
	options := []ui.Option[string]{
		{Value: "first", Label: "First"},
		{Value: "selected", Label: "Selected choice"},
		{Value: "last", Label: "Last"},
	}
	for _, tc := range []struct {
		id         string
		platform   core.OS
		nearBottom bool
		control    func(palette) core.Node
	}{
		{"settings-choice", core.OSMacOS, false, func(p palette) core.Node {
			return settingsChoice[string]{palette: p, Options: options, Value: func() string { return "selected" }, TestID: "settings-choice"}
		}},
		{"playlists-sort", core.OSWindows, false, func(p palette) core.Node {
			a := new(app)
			a.playlistsUI.sort = "selected"
			return a.playlistsSortSelect(p, options)
		}},
		{"stored-view", core.OSAndroid, false, func(p palette) core.Node {
			value := "selected"
			return new(app).storedFilterSelect(p, "stored-view", "View", &value, true, options)
		}},
		{"stored-view-near-bottom", core.OSAndroid, true, func(p palette) core.Node {
			value := "selected"
			return new(app).storedFilterSelect(p, "stored-view-near-bottom", "View", &value, true, options)
		}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			p := resolveThemePalette(themeAutumn, true, tc.platform == core.OSAndroid, false, "", 0, 0)
			ui := nsgotest.Start(t, func(*core.Scope) core.Node {
				y := core.Points(72)
				if tc.nearBottom {
					y = 340
				}
				return core.View{
					Style:    core.Style{Padding: core.Edges{Top: y, Left: 24}, AlignItems: core.AlignStart},
					Children: []core.Node{tc.control(p)},
				}
			}, nsgotest.Size(390, 400), nsgotest.Environment(core.Environment{OS: tc.platform}))
			ui.Press("id:" + tc.id)

			trigger := reviewBounds(ui.Find("id:" + tc.id))
			panel := ui.Find("role:listbox").Parent
			if _, _, _, opacity := panel.Style.Background.Components(); opacity != 1 {
				t.Fatalf("popup background opacity = %v, want 1", opacity)
			}
			popup := reviewBounds(panel)
			if tc.nearBottom {
				if popup.Origin.Y+popup.Size.Height > trigger.Origin.Y-4 {
					t.Fatalf("popup should open above a trigger near the bottom: popup=%+v trigger=%+v", popup, trigger)
				}
			} else if popup.Origin.Y < trigger.Origin.Y+trigger.Size.Height+4 {
				t.Fatalf("popup should open below the trigger: popup=%+v trigger=%+v", popup, trigger)
			}
			if !ui.Find(`role:option >> text:"Selected choice"`).Parent.Parent.Props.Selected {
				t.Fatal("popup did not mark the current choice as selected")
			}
		})
	}
}
