package render

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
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
			arch := modelTransform(worldPosition(door.Position, 0), v3(1, 1, 1), gateArchYaw(state))
			end := rl.Vector3Transform(v3(0, 0, -gateRecessLength), arch)
			if abs32(abs32(end.Z-center)-length/2) > .001 {
				t.Errorf("%s recess does not join corridor", door.ID)
			}
			for _, leaf := range gateTransforms(state, 1) {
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

func TestGateSweep(t *testing.T) {
	for id, dir := range map[string]float32{"hall_in": -1, "hall_out": 1} {
		d := protocol.DoorState{ID: id, Width: 4}
		for _, tr := range gateTransforms(d, 1) {
			tip := rl.Vector3Transform(v3(2, 0, 0), tr)
			if tip.Z*dir < 1.99 {
				t.Errorf("%s swung into arena: %+v", id, tip)
			}
		}
		for _, tr := range gateTransforms(d, 0) {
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
