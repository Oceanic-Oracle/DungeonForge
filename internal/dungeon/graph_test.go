package dungeon

import (
	"bytes"
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"slices"
	"testing"
)

func TestGraphTopology(t *testing.T) {
	l := GraphLayout()
	d, err := l.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Neighbors("f")) != 4 || len(d.AllRooms()) != 8 || len(d.Transitions) != 8 || d.Route() != nil {
		t.Fatal("topology")
	}
	data, h, err := d.Public().Encode()
	if err != nil || bytes.Contains(data, []byte("Spawns")) || bytes.Contains(data, []byte("Waves")) {
		t.Fatal("public", err)
	}
	installed, err := DecodeMap(data)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(l.Rooms)
	slices.Reverse(l.Transitions)
	slices.Reverse(l.Corridors)
	for i := range l.Transitions {
		e := &l.Transitions[i]
		e.From, e.To = e.To, e.From
		e.Entry, e.Exit = e.Exit, e.Entry
		e.Corridor = len(l.Corridors) - 1 - e.Corridor
	}
	other, err := l.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	for _, copy := range []*Dungeon{installed, other} {
		_, hash, err := copy.Public().Encode()
		if err != nil || hash != h {
			t.Fatal("unstable map", err)
		}
	}
	d.SetStartLocked(true)
	d.Room("a").Spawns[0].Position.X++
	if other.StartExits()[0].Blocked() || other.Room("a").Spawns[0] == d.Room("a").Spawns[0] {
		t.Fatal("shared map")
	}
}
func TestGraphInvalid(t *testing.T) {
	for name, change := range map[string]func(*Layout){
		"loop":    func(l *Layout) { l.Transitions[0].To = "s" },
		"extra":   func(l *Layout) { l.Corridors = append(l.Corridors, l.Corridors[0]) },
		"wall":    func(l *Layout) { l.Corridors[2].Min.X++ },
		"width":   func(l *Layout) { l.Corridors[2].Max.Y++ },
		"overlap": func(l *Layout) { l.Rooms[1].Bounds.Max.X += 14 },
		"door":    func(l *Layout) { l.Transitions[2].Exit = l.Transitions[0].Exit },
		"blocked": func(l *Layout) { l.Props = append(l.Props, Prop{Position: protocol.Vec2{X: 8}, Radius: 2}) },
	} {
		l := GraphLayout()
		change(&l)
		if _, err := l.NewDungeon(); err == nil {
			t.Error(name)
		}
	}
}
func TestGraphDoors(t *testing.T) {
	d, err := GraphLayout().NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	for _, door := range d.Doors {
		for _, sign := range []float32{-1, 1} {
			v := door.Inward.Mul(2 * sign)
			a, b := door.Position.Add(v), door.Position.Sub(v)
			for _, closed := range []bool{false, true} {
				door.Closed = closed
				if d.LineClear(a, b) == closed || (d.Move(a, b.Sub(a), config.PlayerRadius).Distance(b) < .01) == closed {
					t.Fatal(door.ID, closed)
				}
			}
			door.Closed = false
		}
	}
}
