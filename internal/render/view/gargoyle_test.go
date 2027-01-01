package view

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

// A buffered client must not mark a statue just because a newer network packet
// has arrived. Duplicated snapshots and the depth pass observe the same tick.
func TestGargoyleInterpolationDoesNotLeakWake(t *testing.T) {
	a := p.EnemyState{ID: 42, Kind: p.Gargoyle, State: p.GargoyleStone, PhaseTick: 1, Position: p.Vec2{X: 1}}
	b := a
	b.State = p.GargoyleWake
	b.PhaseTick = 103
	b.ImpactTick = 135
	for _, hz := range []int{30, 60, 144} {
		for i := 0; i <= hz; i++ {
			f := float32(i) / float32(hz)
			e := interpolateEnemies([]p.EnemyState{a}, []p.EnemyState{b}, f, 100, 106)[0]
			want := p.GargoyleStone
			if f >= .5 {
				want = p.GargoyleWake
			}
			if e.State != want {
				t.Fatal(hz, i, e.State, want)
			}
		}
	}
}
