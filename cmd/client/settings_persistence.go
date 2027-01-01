package main

import (
	"time"

	gameConfig "dungeonforge/internal/config"
)

const settingsSaveMaxAttempts = 4 // initial + three retries at 1, 2, 4s

// Settings are applied locally at once, but durable saving has a separate
// bounded lifecycle. Keep only the latest settings revision so a retry never
// writes an obsolete binding or slider value over a newer one.
type settingsSaveGate struct {
	latest         gameConfig.ClientSettings
	pending        bool
	attempts       int
	retryAt        time.Time
	finalAttempted bool
}

func (g *settingsSaveGate) observe(settings gameConfig.ClientSettings) {
	if settings == g.latest {
		return
	}
	*g = settingsSaveGate{latest: settings, pending: true}
}

// A normal frame waits until the pointer is released (including slider
// drags) and respects retry deadlines. After the finite budget is exhausted
// keep the failure visible; only a new revision or one final graceful-exit
// attempt can write again. Exit ends the drag and may save its last value.
func (g *settingsSaveGate) flush(now time.Time, mouseHeld, final bool, save func(gameConfig.ClientSettings) error) (attempted bool, err error) {
	if !g.pending {
		return false, nil
	}
	if final {
		if g.finalAttempted {
			return false, nil
		}
		g.finalAttempted = true
	} else {
		if mouseHeld || g.attempts >= settingsSaveMaxAttempts || now.Before(g.retryAt) {
			return false, nil
		}
		g.attempts++
	}
	if err = save(g.latest); err == nil {
		g.pending = false
	} else if !final && g.attempts < settingsSaveMaxAttempts {
		g.retryAt = now.Add(time.Second << (g.attempts - 1))
	}
	return true, err
}
