//go:build windows && !woodwind_quiet

package app

import (
	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/winshell"
)

func initPlatform() error { return winshell.Start(core.App().ID) }
func shutdownPlatform()   { winshell.Stop() }
