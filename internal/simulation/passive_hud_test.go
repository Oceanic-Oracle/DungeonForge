package simulation

import (
	"testing"

	c "dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestPassiveHUDCharges(t *testing.T) {
	check := func(w *World, count, limit uint8) {
		t.Helper()
		a := w.Snapshot().Players[0].Awakening
		if a == nil || a.Charges != count || a.ChargeLimit != limit {
			t.Fatalf("want %d/%d, got %+v", count, limit, a)
		}
	}
	w, h := passiveArena(t, p.Ranger, c.Rhythm, 2)
	for _, n := range []uint8{0, 1, 2, 0} {
		check(w, n, c.RhythmPeriod)
		w.shotBonus(h, &Enemy{})
	}
	w, h = passiveArena(t, p.Guardian, c.Counter, 1)
	check(w, 0, 1)
	w.damagePlayer(h, 1)
	check(w, 1, 1)
	w.swingBonus(h, 1)
	check(w, 0, 1)
	w, h = passiveArena(t, p.Cleric, c.Blessing, 1)
	h.passive.until = w.Time + c.BlessingWindow
	check(w, 1, 1)
	w.Time = h.passive.until
	check(w, 0, 1)
	w, h = passiveArena(t, p.Guardian, c.Rush, 1)
	w.passiveDash(h)
	check(w, 0, 0)
}
