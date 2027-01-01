package render

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Only a corridor incident to a discovered room can be approached.
// Store the threshold segments in world coordinates, independent of the camera.
type exploration struct {
	// Installed map topology is fixed. Keep the BFS order (including its paving
	// indices), never copies of mutable rooms, door states or discovery flags.
	layout     *dungeon.Dungeon
	ordered    []*dungeon.Room
	passages   []bool
	gates      map[string]bool
	thresholds map[protocol.RoomID][]float32
}

func explored(d *dungeon.Dungeon) *exploration {
	v := &exploration{
		layout: d, ordered: d.AllRooms(),
		passages: make([]bool, len(d.Corridors)),
		gates:    map[string]bool{}, thresholds: map[protocol.RoomID][]float32{},
	}
	for _, r := range d.Rooms {
		for _, e := range d.Neighbors(r.ID) {
			if !d.Room(e.To).Visited {
				continue
			}
			v.passages[e.Corridor] = true
			v.gates[e.Entry], v.gates[e.Exit] = true, true
			if !r.Visited {
				g := d.Opening(e)
				t := g.Inward.Perp().Mul(g.Width / 2)
				v.thresholds[r.ID] = append(v.thresholds[r.ID], g.Position.X, g.Position.Y, abs32(t.X), abs32(t.Y))
			}
		}
	}
	return v
}

// Standalone/diagnostic draws may precede the first visibility update.
func (v *exploration) rooms(d *dungeon.Dungeon) []*dungeon.Room {
	if v == nil || v.layout != d {
		return d.AllRooms()
	}
	return v.ordered
}

// Apply only while drawing the owning room's floor and walls. Gates,
// corridors and actors never inherit the mask, even at shared boundaries.
type roomMask struct {
	shader          rl.Shader
	count, segments int32
	material, ramp  int32
}

func newRoomMask(shader rl.Shader) roomMask {
	return roomMask{shader, rl.GetShaderLocation(shader, "thresholdCount"), rl.GetShaderLocation(shader, "thresholds[0]"), rl.GetShaderLocation(shader, "stoneRegions"), rl.GetShaderLocation(shader, "stoneRamp")}
}
func (m roomMask) set(segments []float32) {
	// All supported layouts have at most four openings. Bound the upload
	// even if a custom public layout supplies more.
	n := min(int32(len(segments)/4), 4)
	if n > 0 {
		rl.SetShaderValueV(m.shader, m.segments, segments, rl.ShaderUniformVec4, n)
	}
	rl.SetShaderValue(m.shader, m.count, []float32{float32(n)}, rl.ShaderUniformFloat)
}
