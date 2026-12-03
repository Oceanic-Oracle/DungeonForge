package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestDashCreatesExpiringAfterimageTrail(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Position = protocol.Vec2{}
	p.Aim = protocol.Vec2{X: 1}
	if err := w.dash(p); err != nil {
		t.Fatal(err)
	}
	if len(w.DashEffects) != 1 {
		t.Fatal("missing dash trail")
	}
	effect := w.DashEffects[0]
	if effect.EntityID != p.ID || effect.From != effect.To && effect.To.X <= effect.From.X {
		t.Fatal("invalid dash trail")
	}
	snapshot := w.Snapshot()
	if len(snapshot.Dashes) != 1 {
		t.Fatal("dash trail not replicated")
	}
	for i := 0; i < 13; i++ {
		w.Step(config.FixedDelta)
	}
	if len(w.DashEffects) != 0 {
		t.Fatal("dash trail did not expire")
	}
}
