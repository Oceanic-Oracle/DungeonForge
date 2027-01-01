package network

import (
	"context"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
	"time"
)

// The polygon is solo in production. For the wire check, put the identical
// authored arena in an ordinary multiplayer session, using real local QUIC.
func TestGolemReleaseReconnectQUIC50E(t *testing.T) {
	q := &spearQAClock{t: t, s: NewServer("127.0.0.1:0", 15)}
	q.s.layout = dungeon.TrainingLayout(15)
	if err := q.s.Listen(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.s.Close)
	var cancel context.CancelFunc
	q.ctx, cancel = context.WithTimeout(context.Background(), 25*time.Second)
	t.Cleanup(cancel)
	go q.s.acceptLoop(q.ctx)
	for _, class := range []p.ClassID{p.Guardian, p.Ranger} {
		q.clients = append(q.clients, q.connect(class))
	}
	q.room = q.s.membership[q.clients[0].PlayerID()]
	if err := q.clients[0].SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	q.pump(func() bool { return q.room.started })
	q.w = q.room.world
	q.arena = q.w.Dungeon.Room("bone_golem")
	c := q.arena.Bounds.Center()
	target := q.player(0)
	q.move(target, c.Add(p.Vec2{Y: 1.55}))
	q.move(q.player(1), c.Add(p.Vec2{Y: 7}))
	q.w.Step(config.FixedDelta)
	var bits uint8
	for range 600 {
		s := q.room.snapshot()
		var golem p.EnemyState
		for _, e := range s.Enemies {
			if e.Kind == p.BoneGolem {
				golem = e
				break
			}
		}
		if golem.ID == 0 {
			t.Fatal("missing golem")
		}
		if golem.GolemBreaks != bits {
			bits = golem.GolemBreaks
			verify := func(v p.Snapshot) {
				var count int
				found := false
				for _, m := range v.Enemies {
					if m.Kind == p.SkeletonWarrior {
						count++
					}
					if m.ID == golem.ID {
						found = true
						if m.GolemBreaks != bits || m.GolemMantleTick != golem.GolemMantleTick || m.GolemBreastTick != golem.GolemBreastTick || m.Aim != golem.Aim || m.HP != golem.HP {
							t.Fatal("split state changed in transit")
						}
					}
				}
				want := 1
				if bits == 3 {
					want = 2
				}
				if !found || count != want {
					t.Fatal("unstable summon roster", bits, count)
				}
			}
			q.broadcast(s, verify)
			if bits == 1 {
				verify(q.rejoin(1, s))
			}
			if bits == 3 {
				return
			}
		}
		aim := golem.Position.Sub(target.Position).Normalize()
		if target.AttackCooldown <= 0 && target.StunnedUntil <= q.w.Time {
			q.input(0, p.Vec2{}, aim)
			q.action(0, p.Action{Kind: p.ActionAttack, AimPoint: golem.Position, HasAim: true})
		}
		q.w.Step(config.FixedDelta)
	}
	t.Fatal("failed to cross thresholds via ordinary attacks", bits)
}
