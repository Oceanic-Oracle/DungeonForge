package render

import (
	"slices"
	"testing"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// No GL context: genuinely install successive public topologies and apply their
// snapshots. A presentation lookup must preserve the exact BFS order and live
// Room pointers; it must not freeze discovery or retain an old parked map.
func TestFrameRoomOrderFollowsInstalledMap(t *testing.T) {
	r := Renderer{stylized: &StylizedScene{}}
	var previous *exploration
	for i, seed := range []int64{15, 37, 93} {
		g, err := dungeon.GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		d, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		d, err = d.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		want := d.AllRooms()
		if len(want) < 4 {
			t.Fatal(seed, "too few rooms")
		}
		if i > 0 {
			r.parked3D, r.stylized = r.stylized, nil
			if previous.layout == d || !slices.Equal(previous.rooms(d), want) {
				t.Fatal(seed, "wrong stale-view fallback")
			}
		}
		r.InstallMap(1, d) // server can legitimately repeat the run number after a reconnect
		if r.exploration != nil || r.parked3D != nil && r.parked3D.exploration != nil {
			t.Fatal(seed, "stale discovery after map installation")
		}
		if !slices.Equal(r.exploration.rooms(d), want) {
			t.Fatal(seed, "before first snapshot")
		}
		if r.parked3D != nil {
			r.stylized, r.parked3D = r.parked3D, nil
		}
		r.updateRoomLighting(p.Snapshot{})
		v := r.exploration
		if r.stylized.exploration != v || !slices.Equal(v.rooms(d), want) || previous == v {
			t.Fatal(seed, "installed order or map ownership")
		}
		fresh := d.Doors[d.Transitions[0].Exit]
		wasClosed := fresh.Closed
		r.updateRoomLighting(p.Snapshot{Doors: []p.DoorState{{ID: fresh.ID, Closed: !wasClosed}}})
		if fresh.Closed == wasClosed {
			t.Fatal(seed, "stale live door state")
		}
		if r.exploration != v {
			t.Fatal(seed, "door state rebuilt fixed topology")
		}
		want[1].State = dungeon.RoomActive
		if v.rooms(d)[1].State != dungeon.RoomActive {
			t.Fatal(seed, "room is a stale copy")
		}
		r.updateRoomLighting(p.Snapshot{Rooms: []p.RoomState{{ID: want[1].ID, Visited: true}}})
		if r.exploration == v || !r.exploration.rooms(d)[1].Visited || !slices.Equal(r.exploration.rooms(d), want) {
			t.Fatal(seed, "visited update lost room identity/order")
		}
		r.ResetSession()
		if !slices.Equal(r.exploration.rooms(d), want) {
			t.Fatal(seed, "session reset changed topology")
		}
		if got := testing.AllocsPerRun(30, func() {
			if len(r.exploration.rooms(d)) != len(want) {
				panic("room length")
			}
		}); got != 0 {
			t.Fatal("allocations on an unchanged frame", got)
		}
		previous = r.exploration
	}
}
