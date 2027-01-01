//go:build linux || darwin || dragonfly || freebsd || netbsd || openbsd || solaris

package config

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func lockHistoryFile(f *os.File) error {
	for {
		err := unix.Flock(int(f.Fd()), unix.LOCK_EX)
		if !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}

func unlockHistoryFile(f *os.File) { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN) }
