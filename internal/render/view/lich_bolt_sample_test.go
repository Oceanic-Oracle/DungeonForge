package view

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestLichBoltAppearsAtRealContact(t *testing.T) {
	origin := p.Vec2{X: 1, Y: 1}
	old := p.Snapshot{Tick: 40, Projectiles: []p.ProjectileState{{ID: 7, Kind: p.LichBolt, Position: p.Vec2{X: 4}}}}
	next := p.Snapshot{Tick: 42, Lich: &p.LichState{ID: 5, Action: p.LichRecover, LastAction: p.LichVolley, Contact: 41}, Projectiles: []p.ProjectileState{
		{ID: 7, Kind: p.LichBolt, Position: p.Vec2{X: 6}},
		{ID: 8, Kind: p.LichBolt, OwnerID: 5, SpawnPosition: origin, Position: origin.Add(p.Vec2{X: 1}), Velocity: p.Vec2{X: 30}, Life: 2.367},
		{ID: 9, Kind: p.Arrow, Position: p.Vec2{Y: 3}},
	}}
	for _, tc := range []struct {
		tick float64
		n    int
		x    float32
	}{{40.5, 2, 0}, {41, 3, 1}, {41.5, 3, 1.5}, {42, 3, 2}} {
		out := next
		out.SwarmTick = tc.tick
		out.Projectiles = interpolateProjectiles(old.Projectiles, next.Projectiles, float32((tc.tick-40)/2), nil, nil)
		sampleLichBolts(old, next, &out)
		if len(out.Projectiles) != tc.n {
			t.Fatalf("tick %g: %+v", tc.tick, out.Projectiles)
		}
		if out.Projectiles[0].ID != 7 || out.Projectiles[len(out.Projectiles)-1].ID != 9 {
			t.Fatal("unrelated projectile removed")
		}
		if tc.n == 3 && out.Projectiles[1].Position.X != tc.x {
			t.Fatalf("tick %g: got %+v", tc.tick, out.Projectiles[1])
		}
	}
	if len(next.Projectiles) != 3 || next.Projectiles[1].Position.X != 2 {
		t.Fatal("mutated packet")
	}
}
func TestLichBoltMissingRecoveryUsesActualFlightDistance(t *testing.T) {
	from := p.Vec2{X: 2, Y: 4}
	old := p.Snapshot{Tick: 30}
	next := p.Snapshot{Tick: 70, Lich: &p.LichState{ID: 5, Action: p.LichCurse, Start: 60, End: 80}, Projectiles: []p.ProjectileState{
		{ID: 9, Kind: p.LichBolt, OwnerID: 5, SpawnPosition: from, Position: from.Add(p.Vec2{Y: 10}), Velocity: p.Vec2{Y: 15}, Life: 1.7333},
	}}
	for _, tc := range []struct {
		tick    float64
		visible bool
		y       float32
	}{{49.5, false, 0}, {50, true, 4}, {55, true, 6.5}, {70, true, 14}} {
		out := next
		out.SwarmTick = tc.tick
		out.Projectiles = interpolateProjectiles(nil, next.Projectiles, float32((tc.tick-30)/40), nil, nil)
		sampleLichBolts(old, next, &out)
		if (len(out.Projectiles) > 0) != tc.visible {
			t.Fatalf("tick %g: %+v", tc.tick, out.Projectiles)
		}
		if tc.visible && out.Projectiles[0].Position.Y != tc.y {
			t.Fatalf("tick %g: %+v", tc.tick, out.Projectiles[0])
		}
	}
}
