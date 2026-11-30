//go:build !woodwind_quiet

package app

import (
	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/player"
)

func newAndroidAudioOutput(cx *core.Scope, video *videoOutput) player.NativeOutput {
	return newSequenceOutput(cx, video)
}

func newDesktopOutput(cx *core.Scope) player.NativeOutput {
	return newSequenceOutput(cx, newAudioOutput(cx))
}
