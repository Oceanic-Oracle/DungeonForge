package render

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestThresholdLabel(t *testing.T) {
	snap := protocol.Snapshot{Rooms: []protocol.RoomState{{ID: "spring", State: dungeon.RoomCleared, Name: "Spring"}}}
	if visitedRoomLabel(snap, "spring") != "" {
		t.Fatal("unvisited name")
	}
	snap.Rooms[0].Visited = true
	if visitedRoomLabel(snap, "spring") == "" {
		t.Fatal("missing visited name")
	}
}

func TestNeighborDiscovery(t *testing.T) {
	g, err := dungeon.GenerateMaze(42)
	if err != nil {
		t.Fatal(err)
	}
	d, err := g.Layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	r := Renderer{}
	r.InstallMap(1, d)
	// Two unknown neighbors viewed from already explored branches.
	for _, e := range d.Transitions {
		a, b := d.Room(e.From), d.Room(e.To)
		if a.Role == dungeon.RoleStart || b.Role == dungeon.RoleStart || len(d.Neighbors(a.ID)) < 2 || len(d.Neighbors(b.ID)) < 2 {
			continue
		}
		snap := protocol.Snapshot{RunID: 1}
		for _, room := range d.AllRooms() {
			snap.Rooms = append(snap.Rooms, protocol.RoomState{ID: room.ID, Visited: room != a && room != b})
		}
		r.updateRoomLighting(snap)
		if len(r.exploration.thresholds[a.ID]) == 0 || len(r.exploration.thresholds[b.ID]) == 0 {
			t.Fatal("missing parallel thresholds")
		}
		for i := range snap.Rooms {
			if snap.Rooms[i].ID == a.ID {
				snap.Rooms[i].Visited = true
			}
		}
		r.updateRoomLighting(snap)
		if !d.Lit(a.Bounds.Center()) || d.Lit(b.Bounds.Center()) || !r.exploration.gates[e.Entry] || len(r.exploration.thresholds[b.ID]) != 4*len(d.Neighbors(b.ID)) {
			t.Fatal("discovery leaked or missing gate")
		}
		r.InstallMap(1, d)
		r.updateRoomLighting(snap)
		if !a.Visited || b.Visited {
			t.Fatal("reconnect")
		}
		r.InstallMap(2, d)
		r.AddSnapshot(snap)
		if a.Visited || r.Ready() || r.exploration != nil {
			t.Fatal("stale discovery")
		}
		return
	}
	t.Fatal("no neighboring rooms")
}
