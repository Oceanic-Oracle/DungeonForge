package render

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"slices"
	"testing"
)

func TestOpenGateWallClearance(t *testing.T) {
	d := dungeon.Standard()
	checked := 0
	for _, c := range d.Corridors {
		center, length := corridorWallSpan(d, c)
		if length <= 0 {
			t.Fatal("overlapping gate recesses")
		}
		for _, door := range d.Doors {
			y := door.Position.Y
			if y != c.Min.Y && y != c.Max.Y {
				continue
			}
			checked++
			state := protocol.DoorState{ID: door.ID, Position: door.Position, Width: door.Width}
			arch := modelTransform(worldPosition(door.Position, 0), v3(1, 1, 1), gateArchYaw(d, state))
			end := rl.Vector3Transform(v3(0, 0, -gateRecessLength), arch)
			if abs32(abs32(end.Z-center)-length/2) > .001 {
				t.Errorf("%s recess does not join corridor", door.ID)
			}
			for _, leaf := range gateTransforms(d, state, 1) {
				tip := rl.Vector3Transform(v3(2, 0, 0), leaf)
				if abs32(tip.Z-center) < length/2+.424 {
					t.Errorf("%s intersects next pillar", door.ID)
				}
				if (tip.Z-y)*(end.Z-y) <= 0 {
					t.Errorf("%s swings away from recess", door.ID)
				}
			}
		}
	}
	if checked != len(d.Doors) {
		t.Fatalf("checked %d of %d doors", checked, len(d.Doors))
	}
}

func TestReorderedLightingAndExit(t *testing.T) {
	l := dungeon.StandardLayout()
	gate := l.Doors["start_out"]
	delete(l.Doors, gate.ID)
	gate.ID = "arch"
	l.Doors[gate.ID] = gate
	l.Rooms[0].DoorIDs = []string{gate.ID}
	l.Transitions[0].Exit = gate.ID
	slices.Reverse(l.Rooms)
	d, err := l.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	if gateArchYaw(d, protocol.DoorState{ID: gate.ID}) == 0 {
		t.Fatal("renamed gate faces the wrong way")
	}
	for _, room := range d.Route() {
		if !room.Visited && (len(explored(d).thresholds[room.ID]) != 4 || explored(d).thresholds[room.ID][1] != room.Bounds.Min.Y) {
			t.Fatalf("wrong light boundary at %s", room.ID)
		}
		room.Visited = true
	}
	if len(explored(d).thresholds) != 0 {
		t.Fatal("darkness remains after final visit")
	}
}

func TestGateSweep(t *testing.T) {
	layout := dungeon.Standard()
	for id, dir := range map[string]float32{"hall_in": -1, "hall_out": 1} {
		d := protocol.DoorState{ID: id, Width: 4}
		for _, tr := range gateTransforms(layout, d, 1) {
			tip := rl.Vector3Transform(v3(2, 0, 0), tr)
			if tip.Z*dir < 1.99 {
				t.Errorf("%s swung into arena: %+v", id, tip)
			}
		}
		for _, tr := range gateTransforms(layout, d, 0) {
			if rl.Vector3Length(rl.Vector3Transform(v3(2, 0, 0), tr)) > .001 {
				t.Errorf("%s leaves do not meet", id)
			}
		}
	}
}
func TestGateSlam(t *testing.T) {
	m := gateMotion{from: 1, angle: 1}
	impacts := 0
	for i := 0; i < 60; i++ {
		if m.step(true, 1.0/60) {
			impacts++
		}
	}
	if impacts != 1 || m.angle != 0 {
		t.Errorf("impacts=%d, angle=%f", impacts, m.angle)
	}
	m.step(false, .4)
	if m.angle <= 0 || m.angle >= 1 {
		t.Error("expected gradual opening")
	}
	m.step(false, .5)
	if m.angle != 1 {
		t.Error("failed to reopen")
	}
}

func TestGraphSideGate(t *testing.T) {
	d, err := dungeon.GraphLayout().NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	for _, door := range d.Doors {
		if door.Inward.X == 0 {
			continue
		}
		state := protocol.DoorState{ID: door.ID, Position: door.Position, Width: door.Width}
		for _, tr := range gateTransforms(d, state, 1) {
			tip := rl.Vector3Transform(v3(2, 0, 0), tr)
			if (tip.X-door.Position.X)*door.Inward.X > -1.99 {
				t.Fatal("swing", door.ID, tip)
			}
		}
		for _, tr := range gateTransforms(d, state, 0) {
			tip := rl.Vector3Transform(v3(2, 0, 0), tr)
			if rl.Vector3Distance(tip, worldPosition(door.Position, 0)) > .001 {
				t.Fatal("gap", door.ID, tip)
			}
		}
	}
	wallSegments(d, d.Room("f").Bounds, true, func(x, y, w float32) {
		if abs32(y-52) < w/2+1.99 {
			t.Fatal("blocked fountain")
		}
	})
}
