package render

import (
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// A wide column of spectral matter with a dense inner tongue and soft
// torn edges. Five rows x four quads (96 vertices) replace a set of tiny
// glow particles. The base is planted at a real cursed tile / floor seam,
// and its tip lashes upward and drifts only within the affected ground.
// Nothing paints a radial border or persists after the true hazard ends.
func (g *lichSpellMesh) flame(at protocol.Vec2, angle, height, width, time, alpha float32, tint, shade uint32) {
	if height <= .03 || alpha <= .002 {
		return
	}
	_, side, _ := g.cameraAxes(worldPosition(at, height*.45))
	forward := lichAxis(angle)
	var prev [5]wakeVertex
	for i := 0; i < 5; i++ {
		u := [...]float32{0, .20, .47, .77, 1}[i]
		w := width * [...]float32{.53, 1, .80, .36, .025}[i]
		opacity := alpha * [...]float32{.65, 1, .88, .57, 0}[i]
		curl := forward.Mul(u * u * (.13 + .14*kingSin(time*5.2+angle)))
		center := worldPosition(at.Add(curl), .08+height*u)
		center = rl.Vector3Add(center, rl.Vector3Scale(side, u*u*.14*kingSin(time*4.8+angle+u*5)))
		soft := rl.Vector3Scale(side, w)
		inner := rl.Vector3Scale(side, w*.42)
		row := [5]wakeVertex{lichV(rl.Vector3Subtract(center, soft), shade, 0), lichV(rl.Vector3Subtract(center, inner), shade, opacity*.84), lichV(center, tint, opacity), lichV(rl.Vector3Add(center, inner), shade, opacity*.84), lichV(rl.Vector3Add(center, soft), shade, 0)}
		if i > 0 {
			for j := 0; j < 4; j++ {
				g.quad(prev[j], prev[j+1], row[j+1], row[j])
			}
		}
		prev = row
	}
}
