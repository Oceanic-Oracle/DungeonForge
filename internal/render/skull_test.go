package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestSkullTrailLifetime(t *testing.T) {
	e := protocol.EnemyState{Kind: protocol.ExplodingSkull, Velocity: protocol.Vec2{X: 9, Y: -12}}
	for _, state := range []string{"move", "track", "dive", "stunned", "fuse", "dead", "exploded", "move"} {
		e.State = state
		e.Dead = state == "dead" || state == "exploded"
		d := skullTrail(e)
		moving := state == "move" || state == "track" || state == "dive"
		if (d.Length() > 0) != moving || d.Length() > 1.651 || moving && (d.Dot(e.Velocity) >= 0 || abs32(d.Dot(e.Velocity.Perp())) > .001) {
			t.Fatal(state, d)
		}
	}
	e.Velocity = protocol.Vec2{}
	if skullTrail(e) != (protocol.Vec2{}) {
		t.Fatal("trail after stop")
	}
}

func TestSkullWaveClock(t *testing.T) {
	e := protocol.EnemyState{Kind: protocol.ExplodingSkull, State: "exploded", Dead: true, ImpactTick: 43}
	for _, tick := range []float64{42.9, 43, 43.5, 47, 51, 53, 57, 43} {
		age, r := skullWave(e, tick)
		if (r > 0) != (tick >= 43 && tick < 57) || r > config.BlastRadius || tick == 51 && r != config.BlastRadius || r > 0 && age != float32(tick-43) {
			t.Fatal(tick, age, r)
		}
	}
	for _, state := range []string{"dead", "stunned", "dive"} {
		e.State = state
		if _, r := skullWave(e, 43); r != 0 {
			t.Fatal("false blast", state)
		}
	}
}
