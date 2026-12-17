package dungeon

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestStandardLayout(t *testing.T) {
	d := Standard()
	if len(d.Rooms) != 14 {
		t.Fatalf("got %d rooms", len(d.Rooms))
	}
	combat := 0
	for _, r := range d.Rooms {
		if len(r.Spawns) > 0 {
			combat++
		}
	}
	if combat != 7 {
		t.Fatalf("got %d combat rooms", combat)
	}
	if len(d.Fountains) != 7 {
		t.Fatal("missing fountain")
	}
}

func TestClosedDoorBlocksDashAndLine(t *testing.T) {
	d := Standard()
	d.Doors["warrior_in"].Closed = true
	from := protocol.Vec2{X: 0, Y: 11}
	got := d.Move(from, protocol.Vec2{Y: 6}, .55)
	if got.Y >= 13.5 {
		t.Fatalf("crossed closed door: %+v", got)
	}
	if d.LineClear(from, protocol.Vec2{X: 0, Y: 16}) {
		t.Fatal("line crossed closed door")
	}
	d.Doors["warrior_in"].Closed = false
	got = d.Move(from, protocol.Vec2{Y: 6}, .55)
	if got.Y < 16.9 {
		t.Fatalf("open door blocked movement: %+v", got)
	}
}

func TestWallBlocksMovement(t *testing.T) {
	d := Standard()
	got := d.Move(protocol.Vec2{X: 7, Y: 0}, protocol.Vec2{X: 5}, .55)
	if got.X > 7.46 {
		t.Fatalf("crossed wall: %v", got.X)
	}
}
