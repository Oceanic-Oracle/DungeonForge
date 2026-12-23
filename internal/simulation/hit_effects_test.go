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

func TestIncomingDamageAndAbsorption(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	before := p.Resources.HP
	e := &Enemy{ID: 9001, Position: p.Position.Sub(protocol.Vec2{X: 3, Y: 4})}
	w.Enemies[e.ID] = e
	var lost float32
	w.onEnemyHit = func(_, _ protocol.EntityID, damage float32) { lost += damage }
	p.AvatarUntil, p.TemporaryHP = w.Time+3, 25
	w.enemyHit(e.ID, p, 15)
	if len(w.HitEffects) != 1 || p.TemporaryHP != 10 || p.Resources.HP != before || lost != 0 {
		t.Fatal("absorption counted as damage", w.HitEffects, lost)
	}
	e.Position = p.Position.Add(protocol.Vec2{X: 3})
	w.enemyHit(e.ID, p, 42)
	if len(w.HitEffects) != 2 || lost != 32 || p.Resources.HP != before-32 || p.TemporaryHP != 0 {
		t.Fatal("partial absorption", w.HitEffects, lost)
	}
	block, blow := w.HitEffects[0], w.HitEffects[1]
	if block.Damage != 0 || block.Absorbed != 15 || block.Incoming.Distance(protocol.Vec2{X: .6, Y: .8}) > .0001 ||
		blow.ID <= block.ID || blow.Incoming != (protocol.Vec2{X: -1}) || !blow.Heavy || blow.Damage != 32 || blow.Absorbed != 10 {
		t.Fatal(block, blow)
	}
	w.damagePlayer(p, 3)
	if tick := w.HitEffects[2]; tick.Incoming != (protocol.Vec2{}) || tick.Damage != 3 {
		t.Fatal(tick)
	}
	p.InvulnerableUntil = w.Time + 1
	w.enemyHit(e.ID, p, 30)
	if len(w.HitEffects) != 3 {
		t.Fatal("invulnerability emitted a hit")
	}
}
