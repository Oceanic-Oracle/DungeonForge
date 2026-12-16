package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestLungeWarningAndCooldown(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Position = protocol.Vec2{Y: 22}
	start := protocol.Vec2{Y: 20}
	e := pursuitEnemy(w, p, 10, protocol.SkeletonWarrior, start)
	ally := pursuitEnemy(w, p, 11, protocol.SkeletonWarrior, protocol.Vec2{X: 2, Y: 22})
	w.updateWarrior(e, p, config.FixedDelta)
	s := w.Snapshot().Enemies[0]
	if s.State != "lunge" || s.LungeLeft < .59 || e.AttackStuns || w.canLunge(ally, p) {
		t.Fatalf("bad initial warning: %+v", s)
	}
	for i := 1; i <= 19; i++ {
		w.Time = float32(i) * config.FixedDelta
		if i == 12 {
			p.Position.X = 1
		}
		w.updateWarrior(e, p, config.FixedDelta)
		if i < 12 && e.Position != start {
			t.Fatal("moved before warning finished")
		}
		if e.Aim.X != 0 {
			t.Fatal("turned after warning")
		}
	}
	if p.Resources.HP != p.Resources.MaxHP || w.Snapshot().Enemies[0].LungeLeft != 0 {
		t.Fatal("hit outside lane or stale warning")
	}
	w.Time = 1.5
	if !w.canLunge(ally, p) {
		t.Fatal("partner cannot follow up")
	}
	w.Time = 4.99
	if w.canLunge(e, p) {
		t.Fatal("early repeat")
	}
	w.Time = 5
	if !w.canLunge(e, p) {
		t.Fatal("cooldown did not expire")
	}
}

func TestNormalWarriorStrikeCanBeOutrun(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	start := protocol.Vec2{Y: 20}
	e := pursuitEnemy(w, p, 10, protocol.SkeletonWarrior, start)
	e.LungeReadyAt = 5
	p.Position = protocol.Vec2{Y: 21.7}
	w.updateWarrior(e, p, config.FixedDelta)
	for i := 0; i < 18; i++ {
		p.Position.Y += config.PlayerSpeed * config.FixedDelta
		w.updateWarrior(e, p, config.FixedDelta)
	}
	if e.Position != start || !e.AttackHitDone || p.Resources.HP != p.Resources.MaxHP {
		t.Fatal("normal strike followed fleeing player")
	}
}
