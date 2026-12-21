package simulation

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestKingCancelAndFinish(t *testing.T) {
	w := kingArena(t, protocol.Guardian)
	k := w.king
	k.set(protocol.Sweep, w.Tick, 1)
	w.damageEnemy(k.boss, 300, 1)
	kingSteps(w, 1)
	if k.Action != protocol.Ritual || k.LastAction != "" || k.Contact != 0 {
		t.Fatal("cancel", k)
	}
	w.damageEnemy(w.Enemies[k.Altar], 100, 1)
	kingSteps(w, 1)
	if k.LastAction != protocol.Ritual || k.Contact != w.Tick || k.Action != protocol.Recover {
		t.Fatal("ritual exit", k)
	}
	k.set(protocol.Shockwave, w.Tick, 1)
	w.damageEnemy(k.boss, 10000, 1)
	kingSteps(w, 1)
	hp := w.Players[1].Resources.HP
	if !w.Victory || w.Snapshot().King != nil {
		t.Fatal("delayed victory")
	}
	kingSteps(w, 90)
	if w.Players[1].Resources.HP != hp {
		t.Fatal("post victory damage")
	}
}
