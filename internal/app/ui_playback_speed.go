package app

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/player"
)

func speedLabel(speed float64) string { return strconv.FormatFloat(speed, 'f', -1, 64) + "×" }

func (a *app) setPlaybackSpeed(speed float64) {
	a.pl.SetSpeed(speed)
	a.speedRev.Update(func(n int) int { return n + 1 })
	a.saveSession()
}

func (a *app) speedUnavailable() bool {
	a.playRev.Get()
	return a.pl.Current() == nil || !a.pl.CanSetSpeed()
}

func (a *app) playbackSpeedChoices(p palette, phone bool) core.Node {
	height := core.Points(36)
	if phone {
		height = 48
	}
	var rows []core.Node
	for _, speed := range player.Speeds() {
		label := speedLabel(speed)
		if speed == 1 {
			label += " · " + i18n.T("Normal")
		}
		selected := func() bool { a.speedRev.Get(); return a.pl.Speed() == speed }
		rows = append(rows, base.Button{TestID: "playback-speed-" + speedLabel(speed), Label: label, Selected: selected, Disabled: a.speedUnavailable,
			OnPress: func(core.PressEvent) { a.setPlaybackSpeed(speed); a.playbackAdjustment.Set("") },
			Style: core.Style{MinHeight: core.Pt(height), FlexShrink: core.NoShrink, Padding: core.Symmetric(4, 10), Direction: core.Row,
				AlignItems: core.AlignCenter, Gap: 10, CornerRadius: 8, Hover: &core.Style{Background: p.hover}, Selected: &core.Style{Background: p.hover}},
			Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pt(16)}, Children: []core.Node{
					core.Show{When: selected, Then: func(*core.Scope) core.Node { return icon(lucideCheck, 16, p.accent) }},
				}},
				text(label, 14, core.FontWeightMedium, p.text),
			}})
	}
	return core.View{Children: rows}
}
