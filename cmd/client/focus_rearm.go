package main

import "time"

// A desktop backend may clear its logical keyboard state on FocusOut and
// subsequently deliver an already-held key's repeat as a new press. Keep the
// existing unfocused input path active until the actual controls are released.
// This is local input ownership only: the online simulation keeps advancing.
type focusRearm struct {
	lost          bool
	fallbackUntil time.Time
}

// Backends without an actual held-state query use a bounded, best-effort
// repeat drain plus the reported input state. A timer alone cannot guarantee
// that a delayed OS repeat on such a backend is not mistaken for a press.
const focusFallbackDrain = 250 * time.Millisecond

func (g *focusRearm) allow(now time.Time, focused bool, physical func() (held, known bool), reported func() bool) bool {
	if !focused {
		g.lost = true
		g.fallbackUntil = time.Time{}
		return false
	}
	if !g.lost {
		return true // no polling during ordinary focused play
	}
	held, known := physical()
	if known {
		g.fallbackUntil = time.Time{}
		if held || reported() {
			return false
		}
	} else {
		if g.fallbackUntil.IsZero() {
			g.fallbackUntil = now.Add(focusFallbackDrain)
		}
		if now.Before(g.fallbackUntil) || reported() {
			return false
		}
	}
	g.lost = false
	g.fallbackUntil = time.Time{}
	return true
}
