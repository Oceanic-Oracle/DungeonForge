package dungeon

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"testing"
)

// Prove the carved room's geometry with the same disk footprint as movement.
// This is an eight-neighbour flood from the actual door, not a centerpoint check.
func TestGargoyleCourtPublicReachability(t *testing.T) {
	dun, err := TrainingLayout(15).NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	pub, err := dun.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r := dun.Room("gargoyle")
	if r == nil || len(r.Spawns) != 1 || r.Spawns[0].Kind != p.Gargoyle {
		t.Fatal("missing training actor")
	}
	gate := dun.RoomDoors(r)[0]
	start := gate.Position.Add(gate.Inward.Mul(2))
	c := r.Bounds.Center()
	if !r.Bounds.Contains(start) {
		t.Fatal(gate.Inward, start)
	}
	type pt struct{ x, y int }
	seen := map[pt]bool{{}: true}
	q := []pt{{}}
	at := func(k pt) p.Vec2 { return start.Add(p.Vec2{X: float32(k.x) * .5, Y: float32(k.y) * .5}) }
	far := float32(0)
	for idx := 0; idx < len(q); idx++ {
		n := q[idx]
		pos := at(n)
		far = max(far, pos.Distance(start))
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				next := pt{n.x + dx, n.y + dy}
				v := at(next)
				if seen[next] || !r.Bounds.Contains(v) || !dun.CanOccupy(v, config.PlayerRadius) || dun.Move(pos, v.Sub(pos), config.PlayerRadius).Distance(v) > .02 {
					continue
				}
				if !pub.CanOccupy(v, config.PlayerRadius) {
					t.Fatal("public/server collision mismatch", v)
				}
				q = append(q, next)
				seen[next] = true
			}
		}
	}
	inert, dais := 0, 0
	for _, p := range pub.Props {
		if p.Kind != GargoyleEffigy && p.Kind != GargoyleDais {
			continue
		}
		if p.Position.Distance(gate.Position) < 4 {
			t.Fatal("gargoyle at entrance")
		}
		if p.Kind == GargoyleEffigy {
			inert++
		} else {
			dais++
			if !dun.CanOccupy(p.Position, .62) {
				t.Fatal("plinth cannot be stepped on")
			}
		}
		best := float32(100)
		for _, n := range q {
			best = min(best, at(n).Distance(p.Position))
		}
		if best > 1.8 {
			t.Fatal("inaccessible statue", p.Position, best)
		}
	}
	if len(q) < 900 || far < 14 || inert != 3 || dais != 1 || !dun.CanOccupy(c, .62) || !pub.CanOccupy(c, .62) {
		t.Fatal(len(q), far, inert, dais)
	}
	t.Logf("%d connected 0.5m cells from the actual threshold; all 4 plinths approachable; client/server disc footprints agree", len(q))
}
