package render

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestMapChange(t *testing.T) {
	for _, mode := range []Mode{ModeVoxel, ModeStylized} {
		s := &StylizedScene{}
		r := Renderer{mode: mode}
		if mode == ModeVoxel {
			r.parked3D = s
		} else {
			r.stylized = s
		}
		for i := uint64(1); i <= 3; i++ {
			d := dungeon.Standard()
			if i == 2 {
				d.Props = d.Props[1:]
				d.Rooms[0].Bounds.Max.X++
				d.Corridors[0].Max.X++
			}
			r.InstallMap(i, d)
			r.AddSnapshot(protocol.Snapshot{RunID: i - 1, Tick: 100})
			if r.Ready() {
				t.Fatal("stale frame")
			}
			r.AddSnapshot(protocol.Snapshot{RunID: i, Tick: 1})
			n := 0
			for _, p := range d.Props {
				if p.Kind == dungeon.Brazier {
					n++
				}
			}
			if !r.Ready() || len(s.torches) != n || s.torches[0].room != d.Rooms[0] {
				t.Fatal("stale torches")
			}
			var right float32
			horizontalWalls(d, d.Rooms[0].Bounds, func(x, y, w float32) {
				if y == 6 && x > 0 {
					right = x - w/2
				}
			})
			if right != d.Corridors[0].Max.X {
				t.Fatal(right)
			}
		}
	}
}
