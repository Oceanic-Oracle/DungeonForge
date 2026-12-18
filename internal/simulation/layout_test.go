package simulation

import (
	"reflect"
	"testing"

	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

func layoutWorld(t *testing.T, seed int64, l dungeon.Layout) *World {
	t.Helper()
	w, err := NewWorldWithLayout(seed, l)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestIndependentLayouts(t *testing.T) {
	l := dungeon.StandardLayout()
	l.Start.X = 1
	l.Rooms[1].Name = "Custom"
	l.Rooms[1].Spawns[0].Position.X = 1
	a, b := layoutWorld(t, 0, l), layoutWorld(t, 1, l)
	if a.Checkpoint != l.Start || a.Dungeon.Rooms[1].Name != "Custom" || a.Dungeon.Rooms[1].Spawns[0].Position.X != 1 || a.Seed() != 1 || a.rng.Int63() != b.rng.Int63() {
		t.Fatal("layout or seed ignored")
	}
	mutate := func(d *dungeon.Dungeon) {
		d.Rooms[1].Visited = true
		d.Rooms[1].DoorIDs[0] = "changed"
		d.Rooms[1].Spawns[0].Position.X++
		d.Doors["warrior_in"].Closed = true
		delete(d.Doors, "warrior_out")
		d.Fountains[0].Active = true
		d.Props[0].Position.X++
		d.Corridors[0].Min.Y++
		d.Transitions[0].Entry = "changed"
	}
	original := layoutWorld(t, 1, l)
	mutate(a.Dungeon)
	if !reflect.DeepEqual(b.Dungeon, original.Dungeon) || !reflect.DeepEqual(dungeon.Layout(*b.Dungeon), l) {
		t.Fatal("world changed sibling or layout")
	}
	mutate((*dungeon.Dungeon)(&l))
	if !reflect.DeepEqual(b.Dungeon, original.Dungeon) {
		t.Fatal("layout changed world")
	}
}

func TestLayoutVictory(t *testing.T) {
	l := dungeon.StandardLayout()
	w, other := layoutWorld(t, 0, l), layoutWorld(t, 1, l)
	if err := w.AddPlayer(1, "Tester", protocol.Guardian); err != nil {
		t.Fatal(err)
	}
	runToVictory(t, w, w.Players[1])
	if other.Victory || !reflect.DeepEqual(other.Dungeon, dungeon.Standard()) || !reflect.DeepEqual(l, dungeon.StandardLayout()) {
		t.Fatal("progress leaked")
	}
}
