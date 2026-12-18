package simulation

import (
	"fmt"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

func reorderedLayout() dungeon.Layout {
	l := dungeon.StandardLayout()
	rooms := map[protocol.RoomID]protocol.RoomID{}
	doors := map[string]string{}
	for i, r := range l.Rooms {
		rooms[r.ID] = protocol.RoomID(fmt.Sprintf("node%d", i))
		r.ID = rooms[r.ID]
		for j, id := range r.DoorIDs {
			key := fmt.Sprintf("gate%d-%d", i, j)
			doors[id] = key
			door := l.Doors[id]
			delete(l.Doors, id)
			door.ID = key
			l.Doors[key] = door
			r.DoorIDs[j] = key
		}
		slices.Reverse(r.DoorIDs)
	}
	for i := range l.Transitions {
		e := &l.Transitions[i]
		e.From, e.To = rooms[e.From], rooms[e.To]
		e.Entry, e.Exit = doors[e.Entry], doors[e.Exit]
	}
	slices.Reverse(l.Rooms)
	slices.Reverse(l.Transitions)
	return l
}

func TestReorderedVictory(t *testing.T) {
	w := layoutWorld(t, 42, reorderedLayout())
	if err := w.AddPlayer(1, "Guard", protocol.Guardian); err != nil {
		t.Fatal(err)
	}
	runToVictory(t, w, w.Players[1])
}

func TestReorderedParty(t *testing.T) {
	w := layoutWorld(t, 42, reorderedLayout())
	d := w.Dungeon
	if err := w.AddPlayer(1, "Guard", protocol.Guardian); err != nil {
		t.Fatal(err)
	}
	if err := w.AddPlayer(2, "Healer", protocol.Cleric); err != nil {
		t.Fatal(err)
	}
	g, c := w.Players[1], w.Players[2]
	first, rest, second := d.Room("node1"), d.Room("node2"), d.Room("node3")
	check := func(id string, closed bool) {
		t.Helper()
		door := d.Doors[id]
		a, b := door.Position.Add(protocol.Vec2{Y: -2}), door.Position.Add(protocol.Vec2{Y: 2})
		if d.LineClear(a, b) == closed || (d.Move(a, b.Sub(a), config.PlayerRadius).Y < door.Position.Y) != closed {
			t.Fatalf("collision for %s expected closed=%v", id, closed)
		}
		s := w.Snapshot()
		if len(s.Doors) != len(d.Doors) || s.Rooms[0].ID != "node0" {
			t.Fatal("snapshot order or count")
		}
		for _, state := range s.Doors {
			if state.ID == id && state.Closed == closed {
				return
			}
		}
		t.Fatalf("snapshot for %s expected closed=%v", id, closed)
	}
	clear := func() {
		for _, e := range w.Enemies {
			w.damageEnemy(e, 10000, g.ID)
		}
		w.Step(config.FixedDelta)
	}
	g.Position = first.Bounds.Center()
	w.Step(config.FixedDelta)
	if c.RoomID != first.ID || first.State != dungeon.RoomActive {
		t.Fatal("party not gathered")
	}
	check("gate1-0", true)
	check("gate1-1", true)
	w.damagePlayer(c, 999)
	clear()
	check("gate1-0", false)
	check("gate1-1", false)
	if !c.Dead {
		t.Fatal("early revival")
	}
	g.Position = rest.Bounds.Center().Add(protocol.Vec2{Y: -2})
	w.Step(config.FixedDelta)
	if c.Dead || c.Resources.HP != .3*c.Resources.MaxHP || c.RoomID != rest.ID {
		t.Fatal("first fountain did not revive cleric")
	}
	if err := w.ActivateFountain(g.ID); err != nil {
		t.Fatal(err)
	}
	offer := g.Offer
	check("gate3-0", true)
	grantDash(c, "Legendary")
	c.Position = protocol.Vec2{Y: second.Bounds.Min.Y - 2}
	c.Input.Move = protocol.Vec2{Y: 1}
	if err := w.dash(c); err != nil {
		t.Fatal(err)
	}
	w.Step(config.FixedDelta)
	if c.Position.Y+config.PlayerRadius >= second.Bounds.Min.Y || second.Visited {
		t.Fatal("teleport crossed reward gate")
	}
	w.RemovePlayer(g.ID)
	check("gate3-0", false)
	c.Position = second.Bounds.Center()
	w.Step(config.FixedDelta)
	if second.State != dungeon.RoomActive {
		t.Fatal("offline player blocked combat")
	}
	if err := w.AddPlayer(3, "Guard", protocol.Guardian); err != nil {
		t.Fatal(err)
	}
	g = w.Players[3]
	if g.RoomID != second.ID || g.Offer != offer || w.Snapshot().WaitingForReward {
		t.Fatal("offer not deferred")
	}
	check("gate3-0", true)
	clear()
	if !w.Snapshot().WaitingForReward || g.Offer != offer {
		t.Fatal("offer not restored")
	}
	chooseFirstReward(t, w, g)
	check("gate3-0", false)
	check("gate3-1", false)
}
