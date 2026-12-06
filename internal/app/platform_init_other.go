//go:build !windows || woodwind_quiet

package app

func initPlatform() error { return nil }
func shutdownPlatform()   {}
