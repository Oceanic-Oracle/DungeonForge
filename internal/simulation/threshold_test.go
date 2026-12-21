package simulation

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestMazeBasin(t *testing.T) {
	seen := map[protocol.Vec2]bool{}
	for seed := int64(1); seed <= 64; seed++ {
		g, err := dungeon.GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		w := layoutWorld(t, seed, g.Layout)
		w.EnableCurse(true)
		d := w.Dungeon
		room := d.Room(w.curse.Room)
		e := d.Neighbors(room.ID)[0]
		gate := d.Opening(e)
		d.SetRoomDoors(room, true)
		if !d.CanOccupy(w.curse.Position, .55) || gate.Near(w.curse.Position) || d.FindRoom(w.curse.Position) != room.ID {
			t.Fatal(seed)
		}
		seen[gate.Inward] = true
	}
	if len(seen) != 4 {
		t.Fatal(seen)
	}
}
func TestThresholds(t *testing.T) {
	g, err := dungeon.GenerateMaze(1)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 1, g.Layout)
	d := w.Dungeon
	if err = w.AddPlayer(1, "Scout", protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(2, "Tank", protocol.Guardian); err != nil {
		t.Fatal(err)
	}
	w.curse = protocol.Curse{Room: "m46", WithRune: true}
	s := w.Snapshot()
	if len(s.Thresholds) != 2 || s.Curse != (protocol.Curse{}) {
		t.Fatal(s.Thresholds)
	}
	for _, h := range s.Thresholds {
		if h.Room == "m01" && h.Bones != 3 || h.Room == "m03" && h.Bones != 1 || h.Blood || h.Horde {
			t.Fatal(h)
		}
	}
	gate := d.Opening(d.Neighbors("m01")[0])
	w.Players[1].Position = gate.Position.Sub(gate.Inward)
	other := w.Players[2].Position
	w.Step(1.0 / 30)
	if w.inCombat() || w.Players[2].Position != other || d.Room("m01").Visited || len(w.Players[1].Used) > 0 {
		t.Fatal("inspection triggered entry")
	}
	seen := map[uint8]bool{}
	for _, r := range d.Rooms {
		r.Visited = true
	}
	for _, r := range d.Rooms {
		if r.Role == dungeon.RoleStart {
			continue
		}
		r.Visited = false
		signs := w.Snapshot().Thresholds
		if len(signs) != 1 {
			t.Fatal(r.ID, signs)
		}
		h := signs[0]
		danger, _ := r.InitialDanger()
		want := map[dungeon.DangerBand]uint8{"": 1, dungeon.Low: 1, dungeon.Medium: 2, dungeon.High: 3}[danger.Band]
		if h != (protocol.Threshold{Room: r.ID, Bones: want, Horde: danger.Horde, Blood: r.ID == "m46"}) {
			t.Fatal(h)
		}
		seen[h.Bones] = true
		r.Visited = true
	}
	if len(seen) != 3 || len(w.Snapshot().Thresholds) != 0 {
		t.Fatal(seen)
	}
}
