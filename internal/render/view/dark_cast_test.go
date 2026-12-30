package view

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestDarkCastSampling(t *testing.T) {
	before := p.EnemyState{ID: 1, Kind: p.Mimic, State: p.MimicLeap, PhaseTick: 12, ImpactTick: 40}
	after := before
	after.Position.X = 1
	for _, f := range []float32{0, .25, .5, .75, 1} {
		got := interpolateEnemies([]p.EnemyState{before}, []p.EnemyState{after}, f, 26, 28)[0]
		if got.Position.X != f {
			t.Fatalf("jump sampled at %v instead of %v", got.Position.X, f)
		}
	}
	after.State, after.ImpactTick, after.PhaseTick = "move", 0, 40
	got := interpolateEnemies([]p.EnemyState{before}, []p.EnemyState{after}, .5, 38, 40)[0]
	if got.State != p.MimicLeap || got.Position.X != .5 {
		t.Fatal("early landing", got)
	}
	a := p.PlayerState{ID: 1}
	b := a
	b.Position.X = 90
	if interpolatePlayers([]p.PlayerState{a}, []p.PlayerState{b}, .3)[0].Position != b.Position {
		t.Fatal("portal trip crossed walls")
	}
}
