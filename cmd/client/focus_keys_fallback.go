//go:build !windows && (!linux || !cgo || wayland || drm || android)

package main

// No claim of physical keyboard state on an unsupported backend. The focus
// guard will use the best-effort reported-state path instead.
func physicalControlsHeld() (bool, bool) { return false, false }
