package simulation

import (
	"testing"

	c "dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestReconnectPreservesRealAccumulatedEnemyThreat(t *testing.T) {
	s := cqScene(t, cqv(0, 0), cqv(-1.5, 0), cqv(-4, 0), cqv(0, 6))
	w, scout, tank := s.w, s.ranger, s.guard
	s.place(tank, cqv(-1.5, 0))
	s.place(scout, cqv(-4, 0))
	s.place(s.cleric, cqv(0, 6))
	s.begin()
	enemy := s.monster(p.SkeletonWarrior, cqv(0, 0))
	enemy.RootUntil, enemy.AttackCooldown = 1000, 1000 // stationary, durable ordinary target
	if picked := w.selectTarget(enemy); picked != tank {
		t.Fatal("fixture closer tank should initially be selected", picked)
	}
	// Real accepted ordinary arrows, real projectile resolution and AI
	// updates. The stationary durable enemy is only a controlled fixture.
	for i := 0; i < 650 && enemy.Threat[scout.ID] < 120; i++ {
		footInput(t, w, scout, p.Vec2{}, enemy.Position.Sub(scout.Position).Normalize())
		if scout.AttackCooldown <= 0 && !scout.AttackPending {
			if err := w.ApplyAction(scout.ID, p.Action{Kind: p.ActionAttack, Sequence: scout.LastActionSequence + 1}); err != nil {
				t.Fatal("ordinary attack", err)
			}
		}
		w.Step(c.FixedDelta)
	}
	old := scout.ID
	threat := enemy.Threat[old]
	if threat < 120 || enemy.Dead || enemy.HP >= enemy.MaxHP {
		t.Fatal("failed actual threat fixture", threat, enemy.HP)
	}
	for i := 0; i < 30 && enemy.TargetID != old; i++ {
		w.Step(c.FixedDelta)
	}
	if enemy.TargetID != old {
		t.Fatal("normal AI did not select accumulated threat", enemy.TargetID, old, threat)
	}
	before := scout.Position
	t.Logf("actual arrows generated threat=%.3f and enemy target=%x at tick%d", threat, old, w.Tick)
	w.RemovePlayer(old)
	newID := p.EntityID(1<<32 + 999)
	if err := w.AddPlayer(newID, scout.Name, scout.Class); err != nil {
		t.Fatal(err)
	}
	if w.Players[newID] != scout || scout.Position.Distance(before) > .01 {
		t.Fatal("fixture reconnect changed hero/position", before, scout.Position)
	}
	w.Step(c.FixedDelta)
	if enemy.Threat[newID] != threat || enemy.Threat[old] != 0 || enemy.TargetID != newID {
		t.Fatalf("same hero lost real threat after reconnect: old %.3f new %.3f expected %.3f target %x expected %x", enemy.Threat[old], enemy.Threat[newID], threat, enemy.TargetID, newID)
	}
	// While genuinely absent, the enemy may attack the other party member.
	// On a later return, its normal target cooldown and re-selection remain.
	w.RemovePlayer(newID)
	for range 10 {
		w.Step(c.FixedDelta)
	}
	if enemy.TargetID != tank.ID {
		t.Fatal("absent hero stayed targeted", enemy.TargetID)
	}
	thirdID := p.EntityID(1<<32 + 1000)
	if err := w.AddPlayer(thirdID, scout.Name, scout.Class); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30 && enemy.TargetID != thirdID; i++ {
		w.Step(c.FixedDelta)
	}
	if enemy.Threat[thirdID] != threat || enemy.Threat[newID] != 0 || enemy.TargetID != thirdID {
		t.Fatal("second reconnect did not transfer once", enemy.Threat, enemy.TargetID)
	}
	// A local caller restoring exactly the same ID does not double or erase.
	w.RemovePlayer(thirdID)
	if err := w.AddPlayer(thirdID, scout.Name, scout.Class); err != nil {
		t.Fatal(err)
	}
	if enemy.Threat[thirdID] != threat {
		t.Fatal("same-id reconnect changed threat", enemy.Threat)
	}
}
