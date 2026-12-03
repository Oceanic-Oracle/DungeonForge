package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestConfirmedDamageCreatesExpiringHitEffect(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	w.damagePlayer(p, 35)
	if len(w.HitEffects) != 1 || !w.HitEffects[0].Heavy {
		t.Fatal("missing heavy hit effect")
	}
	if w.Snapshot().Hits[0].Damage != 35 {
		t.Fatal("hit damage not replicated")
	}
	for i := 0; i < 19; i++ {
		w.Step(config.FixedDelta)
	}
	if len(w.HitEffects) != 0 {
		t.Fatal("hit effect did not expire")
	}
}
