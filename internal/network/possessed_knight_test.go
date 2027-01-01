package network

import (
	c "dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"testing"
)

// A real, local QUIC group with the actual training roster and a controlled clock.
// Commands and snapshots cross the wire; the training-only solo lobby is unchanged.
func TestKnightParryReconnectQUIC50C(t *testing.T) {
	for _, n := range []int{1, 2, 3} {
		cs := []p.ClassID{p.Ranger, p.Cleric, p.Guardian}[:n]
		t.Run(string(cs[n-1]), func(t *testing.T) {
			q := trainingActorClock(t, "possessed_knight", 1, cs...)
			w := q.w
			center := q.arena.Bounds.Center()
			q.move(q.player(0), center.Add(p.Vec2{Y: 1.75}))
			q.player(0).InvulnerableUntil = 0
			for i := 1; i < n; i++ {
				q.move(q.player(i), center.Add(p.Vec2{X: float32(-4+i) * 1.7, Y: 2}))
				q.player(i).InvulnerableUntil = 0
			}
			var eID p.EntityID
			for id, e := range w.Enemies {
				if e.Kind == p.PossessedKnight {
					eID = id
				}
			}
			e := w.Enemies[eID]
			if e == nil {
				t.Fatal("no real knight")
			}
			for i := 0; i < 60 && e.State != c.KnightGuard; i++ {
				w.Step(c.FixedDelta)
			}
			if e.State != c.KnightGuard {
				t.Fatal(e.State)
			}
			for w.Tick < e.PhaseTick+12 {
				w.Step(c.FixedDelta)
			}
			dir := e.Position.Sub(q.player(0).Position).Normalize()
			q.input(0, p.Vec2{}, dir)
			q.action(0, p.Action{Kind: p.ActionAttack})
			for i := 0; i < 22 && e.State != c.KnightRiposte; i++ {
				w.Step(c.FixedDelta)
			}
			if e.State != c.KnightRiposte || e.HP != e.MaxHP {
				t.Fatal("ordinary arrow not parried", e.State, e.HP)
			}
			state, start, d := e.State, e.PhaseTick, e.Aim.Sub(e.Position)
			check := func(s p.Snapshot) {
				got := spearEnemyState(t, s, eID)
				if got.Kind != p.PossessedKnight || got.State != state || got.PhaseTick != start || got.Aim.Sub(got.Position).Distance(d) > .0001 || got.HP != e.MaxHP {
					t.Fatal("replicated attack changed", got)
				}
			}
			q.broadcast(q.room.snapshot(), check)
			w.Step(c.FixedDelta)
			q.broadcast(q.room.snapshot(), check)
			if n > 1 {
				check(q.rejoin(0, q.room.snapshot()))
			}
			// The original shooter dodges sideways; reply keeps its bearing and ends without hit.
			q.input(0, d.Perp(), d.Mul(-1))
			q.action(0, p.Action{Kind: p.ActionDash})
			if q.player(0).DashCooldown <= 0 {
				t.Fatal("dash rejected")
			}
			q.input(0, p.Vec2{}, dir)
			hp := q.player(0).Resources.HP
			for w.Tick < start+34 {
				w.Step(c.FixedDelta)
			}
			if e.State != c.KnightOpen || q.player(0).Resources.HP != hp {
				t.Fatal(e.State, q.player(0).Resources.HP, hp)
			}
			q.broadcast(q.room.snapshot(), func(s p.Snapshot) {
				got := spearEnemyState(t, s, eID)
				if got.State != c.KnightOpen || got.PhaseTick != start+34 {
					t.Fatal("recovery differed", got)
				}
			})
		})
	}
}
