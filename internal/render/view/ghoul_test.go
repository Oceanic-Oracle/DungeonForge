package view

import (
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestDevourKeepsBodyUntilImpact(t *testing.T) {
	g := p.EnemyState{ID: 1, Kind: p.Ghoul, State: "devour", HealTargetID: 2, PhaseTick: 10, ImpactTick: 52}
	body := p.EnemyState{ID: 2, Kind: p.BoneRat, Dead: true, PhaseTick: 6}
	old := []p.EnemyState{g, body}
	g.State, g.PhaseTick, g.ImpactTick, g.HealTargetID = "recover", 52, 0, 0
	for _, interrupted := range []bool{false, true} {
		current := []p.EnemyState{g}
		if interrupted {
			current = append(current, body)
		}
		before := interpolateEnemies(old, current, .25, 50, 54)
		if len(before) != 2 || before[0].State != "devour" || before[1].ID != before[0].HealTargetID {
			t.Fatal("body disappeared early", before)
		}
		after := interpolateEnemies(old, current, .5, 50, 54)
		if len(after) != len(current) || after[0].State != "recover" {
			t.Fatal("wrong body after meal", after)
		}
	}
}

func TestGhoulBufferedContacts(t *testing.T) {
	before := p.EnemyState{ID: 5, Kind: p.Ghoul, State: "bite_ready", PhaseTick: 1, ImpactTick: 1 + config.GhoulWindup + config.GhoulFlight}
	leap := before
	leap.State = "leap"
	leap.Position.X = .6
	leap.Velocity.X = 18
	sample := func(a, b p.EnemyState, from uint64, u float32) p.EnemyState {
		return interpolateEnemies([]p.EnemyState{a}, []p.EnemyState{b}, u, from, from+2)[0]
	}
	if got := sample(before, leap, config.GhoulWindup, .4); got.State != "bite_ready" || got.Position.X != 0 {
		t.Fatal(got)
	}
	if got := sample(before, leap, config.GhoulWindup, .75); got.State != "leap" || got.Position.X != .3 {
		t.Fatal(got)
	}
	land := leap
	land.Position.X = 1.2
	land.Velocity.X = 0
	land.State, land.PhaseTick, land.ImpactTick = "land", leap.ImpactTick, 0
	if got := sample(leap, land, leap.ImpactTick-1, .25); got.State != "leap" || got.Velocity.X != 18 {
		t.Fatal(got)
	}
	if got := sample(leap, land, leap.ImpactTick-1, .5); got.State != "land" || got.Position.X != land.Position.X {
		t.Fatal(got)
	}
	a := land
	a.State, a.PhaseTick, a.ImpactTick = "claw", 70, 80
	b := a
	b.State, b.PhaseTick, b.ImpactTick = "claw_return", 80, 91
	if got := sample(a, b, 79, .49); got.State != "claw" || got.ImpactTick != 80 {
		t.Fatal(got)
	}
	if got := sample(a, b, 79, .5); got.State != "claw_return" || got.ImpactTick != 91 {
		t.Fatal(got)
	}
}

func TestUndeadBufferedLockAndRelease(t *testing.T) {
	lock := uint64(1 + config.GhoulTrackTicks)
	before := p.EnemyState{ID: 5, Kind: p.Ghoul, State: "bite_ready", PhaseTick: 1, ImpactTick: 1 + config.GhoulWindup + config.GhoulFlight}
	after := before
	after.SwarmPoint.X = 1
	for _, u := range []float32{0, .25, .5, .75, 1} {
		got := interpolateEnemies([]p.EnemyState{before}, []p.EnemyState{after}, u, lock-1, lock+1)[0]
		if got.SwarmPoint.X != min(1, 2*u) {
			t.Fatal("bite mark", u, got.SwarmPoint)
		}
	}
	before = p.EnemyState{ID: 6, Kind: p.Spirit, State: "scream", PhaseTick: 1, ImpactTick: 1 + config.SpiritScreamWindup}
	after = before
	after.State, after.PhaseTick, after.ImpactTick = "scream_end", before.ImpactTick, 0
	for _, u := range []float32{0, .25, .5, .75, 1} {
		got := interpolateEnemies([]p.EnemyState{before}, []p.EnemyState{after}, u, before.ImpactTick-1, before.ImpactTick+1)[0]
		if (u < .5 && got != before) || (u >= .5 && got != after) {
			t.Fatal("premature recovery", u, got)
		}
	}
}
