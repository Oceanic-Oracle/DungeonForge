package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestKingCancelAndFinish(t *testing.T) {
	w := kingArena(t, protocol.Guardian)
	k, h := w.king, w.Players[1]
	k.set(protocol.Sweep, w.Tick, 1)
	h.Position = k.boss.Position.Add(k.Direction.Mul(2))
	h.InvulnerableUntil = 0
	hp := h.Resources.HP
	w.damageEnemy(k.boss, k.boss.MaxHP*.5, 1)
	kingSteps(w, 1)
	if k.Phase != 2 || k.Action != protocol.Roar || k.LastAction != "" || k.Contact != 0 || h.Resources.HP != hp {
		t.Fatal("old contact after transition", k)
	}
	kingSteps(w, config.KingRoarTicks-1)
	if k.LastAction != protocol.Roar || k.Action != protocol.Recover || k.Contact != w.Tick {
		t.Fatal("missing roar contact", k)
	}
	w.damageEnemy(k.boss, 10000, 1)
	kingSteps(w, 1)
	if !w.Victory || w.Snapshot().King != nil {
		t.Fatal("delayed victory")
	}
	kingSteps(w, 90)
	if h.Resources.HP != hp {
		t.Fatal("post victory damage")
	}
}
