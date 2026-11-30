//go:build woodwind_quiet || (!darwin && !windows)

package app

func defaultAudioRoute() string { return "" }
