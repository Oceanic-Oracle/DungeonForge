package view

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestShortSpringTakeoff(t *testing.T) {
	a := protocol.EnemyState{ID: 1, Kind: protocol.BoneRat, State: "spring", PhaseTick: 4, ImpactTick: 4 + config.RatWindupTicks + config.RatShortFlightTicks}
	b := a
	b.State = "pounce"
	b.Position.X = .6
	launch := a.PhaseTick + config.RatWindupTicks
	for _, u := range []float32{0, .25, .5, .75, 1} {
		got := interpolateEnemies([]protocol.EnemyState{a}, []protocol.EnemyState{b}, u, launch-1, launch+1)[0]
		if got.Position.X != .6*max(0, 2*u-1) || (got.State == "spring") != (u <= .5) {
			t.Fatal("model moved before takeoff", u, got)
		}
	}
}

func TestCommittedSwarmPose(t *testing.T) {
	for _, kind := range []protocol.EnemyKind{protocol.BoneRat, protocol.ExplodingSkull} {
		old := protocol.EnemyState{ID: 1, Kind: kind, Velocity: protocol.Vec2{Y: 3}}
		now := protocol.EnemyState{ID: 1, Kind: kind, ImpactTick: 42, Position: protocol.Vec2{X: 1}, Aim: protocol.Vec2{X: 2}}
		got := interpolateEnemies([]protocol.EnemyState{old}, []protocol.EnemyState{now}, .2, 30, 32)[0]
		if got.Position.X != .2 || got.ImpactTick != 42 {
			t.Fatal("warning drifted", got)
		}
	}
}

func TestSwarmTurnAcrossPi(t *testing.T) {
	a := protocol.EnemyState{ID: 1, Kind: protocol.BoneRat, Aim: protocol.Vec2{X: .1, Y: -1}}
	b := a
	b.Position.X = 1
	b.Aim.X = .9
	mid := interpolateEnemies([]protocol.EnemyState{a}, []protocol.EnemyState{b}, .5, 1, 3)[0]
	if mid.Aim.Sub(mid.Position).Distance(protocol.Vec2{Y: -1}) > .001 {
		t.Fatal(mid)
	}
	b.Aim = b.Position
	end := interpolateEnemies([]protocol.EnemyState{a}, []protocol.EnemyState{b}, 1, 1, 3)[0]
	if end.Aim.Sub(end.Position).Distance(a.Aim.Normalize()) > .001 {
		t.Fatal("lost facing", end)
	}
}

func TestFlightSampling(t *testing.T) {
	for _, fps := range []int{30, 60} {
		for _, kind := range []protocol.EnemyKind{protocol.BoneRat, protocol.ExplodingSkull} {
			a := protocol.EnemyState{ID: 1, Kind: kind, PhaseTick: 1, ImpactTick: 23, State: "pounce", Aim: protocol.Vec2{X: 1}}
			if kind == protocol.ExplodingSkull {
				a.State = "dive"
			}
			frames, held, repeats := 0, 0, 0
			var prev float32
			for tick := 14; tick < 20; tick += 2 {
				b := a
				b.Position.X += 1
				b.Aim.X += 1
				for j := 1; j <= fps/15; j++ {
					x := interpolateEnemies([]protocol.EnemyState{a}, []protocol.EnemyState{b}, float32(j)/float32(fps/15), uint64(tick), uint64(tick+2))[0].Position.X
					if x <= prev {
						repeats++
					}
					if j > 1 {
						held++
					}
					frames++
					prev = x
				}
				a = b
			}
			t.Log(kind, fps, frames, held, repeats)
			if repeats != 0 {
				t.Fatal("stutter")
			}
			b := a
			b.Position.X++
			b.PhaseTick = 21
			b.State = "recover"
			b.ImpactTick = 0
			if kind == protocol.ExplodingSkull {
				b.Dead = true
				b.State = "exploded"
				b.ImpactTick = 21
			}
			for _, u := range []float32{.25, .5, .75, 1} {
				e := interpolateEnemies([]protocol.EnemyState{a}, []protocol.EnemyState{b}, u, 20, 22)[0]
				if e.Position.X != 3+min(1, 2*u) || (e.State == b.State) != (u >= .5) {
					t.Fatal(u, e)
				}
			}
		}
	}
}
