//go:build !windows && !linux && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris

package config

import "os"

// The supported desktop targets use process-wide OS file locks. Keep the
// config package compilable on other targets; the local mutex still applies.
func lockHistoryFile(*os.File) error { return nil }
func unlockHistoryFile(*os.File)     {}
