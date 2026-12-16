package dungeon

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestPropCollisionAndSpawns(t *testing.T) {
	d := Standard()
	seen := map[PropKind]bool{}
	for _, p := range d.Props {
		seen[p.Kind] = true
		if d.CanOccupy(p.Position, .55) {
			t.Errorf("walkable prop %+v", p)
		}
	}
	for _, k := range []PropKind{Brazier, Cage, Throne, Sarcophagus, Basin} {
		if !seen[k] {
			t.Errorf("missing prop kind %v", k)
		}
	}
	if !d.CanOccupy(d.Start, .55) {
		t.Error("start blocked")
	}
	for _, room := range d.Rooms {
		for _, s := range room.Spawns {
			if !d.CanOccupy(s.Position, .55) {
				t.Errorf("blocked spawn %+v in %s", s, room.ID)
			}
		}
	}
	end := d.Move(protocol.Vec2{X: 4}, protocol.Vec2{X: 3}, .55)
	if end.X < 5.2 || end.X > 5.5 {
		t.Errorf("dash into tomb ended at %+v", end)
	}
}
