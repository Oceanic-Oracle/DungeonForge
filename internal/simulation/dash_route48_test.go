package simulation

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"slices"
	"testing"
)

// Visual-only corner data must match actual reachable positions, including
// the clipped end at a shut door and the Cleric's independent damage trail.
func TestDash48WireCornersAndEvasion(t *testing.T) {
	w, h := newTestWorld(t, p.Cleric)
	grantDash(h, "Rare")
	h.Position = p.Vec2{Y: 28}
	h.Aim = p.Vec2{Y: 1}
	if err := w.dash(h); err != nil {
		t.Fatal(err)
	}
	first := w.Snapshot().Dashes[0]
	if first.To != h.Position || first.To.Y >= 30-config.PlayerRadius || len(first.Bends) != 0 {
		t.Fatal("door endpoint", first)
	}
	h.DashCooldown = 0
	h.Position = p.Vec2{X: 8, Y: 66}
	h.Aim = p.Vec2{X: 1, Y: 1}
	if err := w.dash(h); err != nil {
		t.Fatal(err)
	}
	s := w.Snapshot()
	e := s.Dashes[len(s.Dashes)-1]
	path := w.Areas[len(w.Areas)-1].Path
	if len(path) < 3 || len(e.Bends) == 0 || e.To != h.Position || e.To != path[len(path)-1] || e.From != path[0] || !slices.Equal(e.Bends, path[1:len(path)-1]) {
		t.Fatal("wall slide", e, path)
	}
	w, _ = newTestWorld(t, p.Guardian)
	n := &Enemy{ID: 99, Kind: p.SkeletonArcher, HP: 18, MaxHP: 100, Radius: .5}
	w.Enemies[n.ID] = n
	w.Projectiles[53] = &Projectile{ID: 53, Position: p.Vec2{X: -3}, Velocity: p.Vec2{X: 10}, Radius: .18}
	w.evadeDirection(n, config.FixedDelta)
	s = w.Snapshot()
	if len(s.Dashes) != 1 || s.Dashes[0].EntityID != 99 || s.Dashes[0].To != n.Position || s.Dashes[0].To.Distance(s.Dashes[0].From) < 2 {
		t.Fatal("enemy evade", s.Dashes)
	}
}
