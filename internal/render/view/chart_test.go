package view

import (
	"reflect"
	"testing"

	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

func TestDiscover(t *testing.T) {
	w, err := simulation.NewWorldWithLayout(1, dungeon.GraphLayout())
	if err != nil {
		t.Fatal(err)
	}
	d := w.Dungeon
	s := w.Snapshot()
	chart := func() Chart { return Discover(d, s, 1) }
	start := chart()
	if len(start.Rooms) != 1 || len(start.Exits) != 2 || len(start.Doors) != 2 || len(start.Links)+len(start.Springs) != 0 {
		t.Fatal(start)
	}
	for _, x := range start.Exits {
		if x.From.Distance(x.Tip) != 3 {
			t.Fatal(x)
		}
	}
	// Replace the unseen final, remove a distant branch and change its geometry.
	d.Room("h").Role, d.Room("g").Role = dungeon.RoleCombat, dungeon.RoleFinal
	d.Room("h").Bounds.Max.Y += 17
	links := d.Transitions
	d.Transitions = links[:len(links)-1]
	if !reflect.DeepEqual(start, chart()) {
		t.Fatal("hidden layout leaked")
	}
	d.Transitions = links
	gate := d.Doors[d.Neighbors("s")[0].Entry]
	s.Players = []protocol.PlayerState{{ID: 1}, {ID: 2, Position: d.Corridors[0].Center()}}
	for _, p := range []protocol.Vec2{d.Corridors[0].Center(), gate.Position.Add(gate.Inward.Mul(.2))} {
		s.Players[0].Position = p
		c := chart()
		if c.Hero != p || c.Allies[0] != s.Players[1].Position {
			t.Fatal(c)
		}
		c.Hero = protocol.Vec2{}
		c.Allies = nil
		if !reflect.DeepEqual(start, c) {
			t.Fatal("premature discovery")
		}
	}
	visit := func(id protocol.RoomID, state string) {
		for i, r := range s.Rooms {
			if r.ID == id {
				s.Rooms[i].Visited = true
				s.Rooms[i].State = state
			}
		}
	}
	visit("a", dungeon.RoomActive)
	for i, g := range s.Doors {
		s.Doors[i].Closed = g.ID == gate.ID
	}
	c := chart()
	if len(c.Rooms) != 2 || !c.Rooms[1].Fighting || len(c.Links) != 1 || !c.Doors[2].Closed {
		t.Fatal(c)
	}
	visit("a", dungeon.RoomCleared)
	for i := range s.Doors {
		s.Doors[i].Closed = false
	}
	s.Players[0].Position = d.Start
	c = chart()
	if len(c.Links) != 1 || c.Rooms[1].Fighting || c.Doors[2].Closed {
		t.Fatal("backtracking", c)
	}
	for _, id := range []protocol.RoomID{"f", "b", "c", "d", "g"} {
		visit(id, dungeon.RoomCleared)
	}
	c = chart()
	if len(c.Links) != 7 || len(c.Exits) != 1 || len(c.Springs) != 1 || c.Springs[0].Used {
		t.Fatal("loop and dead end", c)
	}
	s.Fountains[0].Active = true
	if chart().Springs[0].Used {
		t.Fatal("activation spent reward")
	}
	s.Players[0].Used = map[string]bool{s.Fountains[0].ID: true}
	if !chart().Springs[0].Used || Discover(d, s, 2).Springs[0].Used {
		t.Fatal("personal use")
	}
}

func TestChartLayouts(t *testing.T) {
	gen, err := dungeon.Generate(42)
	if err != nil {
		t.Fatal(err)
	}
	maze, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []dungeon.Layout{dungeon.StandardLayout(), gen.Layout, dungeon.GraphLayout(), maze.Layout} {
		w, err := simulation.NewWorldWithLayout(1, l)
		if err != nil {
			t.Fatal(err)
		}
		s := w.Snapshot()
		d := w.Dungeon
		if len(Discover(d, s, 1).Rooms) != 1 {
			t.Fatal("start")
		}
		for i := range s.Rooms {
			s.Rooms[i].Visited = true
		}
		c := Discover(d, s, 1)
		if len(c.Rooms) != len(d.Rooms) || len(c.Links) != len(d.Transitions) || len(c.Exits) != 0 || len(c.Springs) != len(d.Fountains) || len(c.Doors) != len(d.Doors) {
			t.Fatal("incomplete chart", len(d.Rooms))
		}
	}
}

func TestPersonalChestOnChart(t *testing.T) {
	w := simulation.NewWorld(42)
	s := w.Snapshot()
	s.Players = []protocol.PlayerState{{ID: 1}, {ID: 2}}
	room := &s.Rooms[0]
	pos := w.Dungeon.Room(room.ID).Bounds.Center()
	s.Chests = []protocol.Chest{{Room: room.ID, Position: pos}}
	room.Visited = false
	if len(Discover(w.Dungeon, s, 1).Chests) != 0 {
		t.Fatal("hidden chest")
	}
	room.Visited = true
	s.Players[0].Relics = &protocol.Relics{History: []protocol.RelicDrop{{Room: room.ID}}}
	if len(Discover(w.Dungeon, s, 1).Chests) != 0 || len(Discover(w.Dungeon, s, 2).Chests) != 1 {
		t.Fatal("personal chest claim")
	}
}
