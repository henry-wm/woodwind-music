package app

import (
	"errors"
	"log"
	"os"
	"runtime"
	"syscall"
	"time"
)

// The caller holds the store lock. Content-addressed images may be shared.
func storeArtwork(path string, data []byte) (created bool, err error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !os.IsNotExist(err) {
		return false, err
	}
	if err := writeAtomicFile(path, data, 0o600); err != nil {
		return false, err
	}
	return true, nil
}

// A committed index stays valid even if another program holds the old file.
// Finish cleanup before releasing the store lock so a new reference is safe.
func removeUnusedArtwork(path string) {
	if err := removeArtworkFile(path, os.Remove, runtime.GOOS == "windows"); err != nil {
		log.Printf("removing unused artwork: %v", err)
	}
}

func removeArtworkFile(path string, remove func(string) error, windows bool) error {
	const (
		sharingViolation = syscall.Errno(32)
		lockViolation    = syscall.Errno(33)
	)
	for attempt := 0; ; attempt++ {
		err := remove(path)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if !windows || attempt == 3 || (!errors.Is(err, sharingViolation) && !errors.Is(err, lockViolation)) {
			return err
		}
		time.Sleep((5 * time.Millisecond) << attempt)
	}
}
