package simulation

import (
	"dungeonforge/internal/ai"
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"math"
	"testing"
)

func pursuitEnemy(w *World, p *Player, id protocol.EntityID, kind protocol.EnemyKind, pos protocol.Vec2) *Enemy {
	stats := config.Monsters[kind]
	e := &Enemy{ID: id, RoomID: "hall", Kind: kind, TargetID: p.ID, Position: pos, Radius: stats.Radius, HP: stats.MaxHP, MaxHP: stats.MaxHP, Damage: stats.Damage, Threat: make(map[protocol.EntityID]float32)}
	if kind == protocol.SkeletonArcher {
		e.Brain = ai.NewArcherBrain(int64(id))
	}
	w.Enemies[id] = e
	return e
}

func TestWarriorsInterceptCirclingRanger(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	room := w.Dungeon.Room("hall")
	w.startRoom(room)
	for id, e := range w.Enemies {
		if e.Kind != protocol.SkeletonWarrior {
			delete(w.Enemies, id)
		}
	}
	p.Position = room.Bounds.Center().Add(protocol.Vec2{X: 6})
	for i := 0; i < 240; i++ {
		a := float64(i) * float64(config.PlayerSpeed*config.FixedDelta) / 6
		p.Input.Move = protocol.Vec2{X: -float32(math.Sin(a)), Y: float32(math.Cos(a))}
		p.InputAge = 0
		var closest *Enemy
		for _, e := range w.Enemies {
			if !e.Dead && (closest == nil || e.Position.Distance(p.Position) < closest.Position.Distance(p.Position)) {
				closest = e
			}
		}
		if closest == nil {
			break
		}
		p.Input.Aim = closest.Position.Sub(p.Position).Normalize()
		if p.AttackCooldown <= 0 {
			w.attack(p)
		}
		w.Step(config.FixedDelta)
		if p.Resources.HP < p.Resources.MaxHP {
			t.Logf("first hit at %.2fs", w.Time)
			return
		}
	}
	t.Fatal("ranger could circle the pair and shoot without a hit")
}

func TestWarriorsCloseAfterFlanking(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Position = protocol.Vec2{Y: 19}
	a := pursuitEnemy(w, p, 10, protocol.SkeletonWarrior, protocol.Vec2{X: -3, Y: 26})
	b := pursuitEnemy(w, p, 11, protocol.SkeletonWarrior, protocol.Vec2{X: 3, Y: 26})
	for i := 0; i < 75; i++ {
		for _, e := range []*Enemy{a, b} {
			w.updateWarrior(e, p, config.FixedDelta)
		}
		w.resolveEnemyCollisions()
	}
	if p.Resources.HP >= p.Resources.MaxHP || a.Position.X*b.Position.X >= 0 {
		t.Fatalf("pair failed to converge on opposite sides: %+v %+v hp %.1f", a.Position, b.Position, p.Resources.HP)
	}
}

func TestWarriorPursuitAndSidestep(t *testing.T) {
	for _, dodge := range []bool{false, true} {
		w, p := newTestWorld(t, protocol.Ranger)
		p.Position = protocol.Vec2{X: -4, Y: 22}
		e := pursuitEnemy(w, p, 10, protocol.SkeletonWarrior, protocol.Vec2{X: -7, Y: 22})
		for i := 0; i < 65 && !e.AttackHitDone; i++ {
			p.Velocity = protocol.Vec2{X: config.PlayerSpeed}
			if dodge && e.AttackPending {
				p.Velocity = protocol.Vec2{Y: config.PlayerSpeed}
			}
			p.Position = w.Dungeon.Move(p.Position, p.Velocity.Mul(config.FixedDelta), config.PlayerRadius)
			w.updateWarrior(e, p, config.FixedDelta)
		}
		if !e.AttackHitDone || (p.Resources.HP < p.Resources.MaxHP) == dodge {
			t.Errorf("dodge %v, warrior %+v target %+v hp %.1f", dodge, e.Position, p.Position, p.Resources.HP)
		}
	}
}

func TestArcherWalksOutOfCornerDuringRetreatCooldown(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	e := pursuitEnemy(w, p, 50, protocol.SkeletonArcher, protocol.Vec2{Y: 22})
	p.Position = protocol.Vec2{Y: 20}
	w.updateArcher(e, p, config.FixedDelta)
	e.Position = protocol.Vec2{X: 8.38, Y: 27.5}
	p.Position = protocol.Vec2{X: 6.4, Y: 26}
	start := e.Position
	for i := 0; i < 32; i++ {
		w.Time += config.FixedDelta
		w.updateArcher(e, p, config.FixedDelta)
		if !w.Dungeon.CanOccupy(e.Position, e.Radius) {
			t.Fatalf("walked through terrain at %+v", e.Position)
		}
	}
	if start.Distance(e.Position) < 2.5 || e.Position.X > 7.5 {
		t.Fatalf("still pinned: %+v", e.Position)
	}
}

func TestArcherTracksMovingPlayer(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		hits := 0
		for seed := 10; seed < 30; seed++ {
			w, p := newTestWorld(t, protocol.Ranger)
			p.Position = protocol.Vec2{X: -5, Y: 18}
			e := pursuitEnemy(w, p, protocol.EntityID(seed), protocol.SkeletonArcher, protocol.Vec2{Y: 26})
			for i := 0; i < 68; i++ {
				w.Time += config.FixedDelta
				p.Velocity = protocol.Vec2{X: config.PlayerSpeed}
				if reverse && i >= 36 {
					p.Velocity.X = -config.PlayerSpeed
				}
				p.Position = p.Position.Add(p.Velocity.Mul(config.FixedDelta))
				w.updateArcher(e, p, config.FixedDelta)
				w.updateProjectiles(config.FixedDelta)
			}
			if p.Resources.HP < p.Resources.MaxHP {
				hits++
			}
		}
		t.Logf("first volley, late reversal=%v: %d/20", reverse, hits)
		if !reverse && hits < 16 {
			t.Error("missed predictable movement")
		}
		if reverse && hits > 5 {
			t.Error("late reversal should evade most volleys")
		}
	}
}
