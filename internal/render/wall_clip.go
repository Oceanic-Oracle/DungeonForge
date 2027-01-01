package render

import rl "github.com/gen2brain/raylib-go/raylib"

// The ornate arcade is reused in every wall span. Skip its color draw only
// when its complete, transformed mesh is outside one side of the current
// viewport. A section off the main camera can still cast a visible shadow.
type wallClip struct {
	bounds           rl.BoundingBox
	view, projection rl.Matrix
	enabled          bool
}

func currentWallClip(bounds rl.BoundingBox, shadow bool) wallClip {
	if shadow || bounds.Min == bounds.Max || rl.IsStereoRenderEnabled() || rl.GetMatrixTransform() != rl.MatrixIdentity() {
		return wallClip{}
	}
	return wallClip{bounds: bounds, view: rl.GetMatrixModelview(), projection: rl.GetMatrixProjection(), enabled: true}
}

func (c *wallClip) outside(transform rl.Matrix) bool {
	if !c.enabled {
		return false
	}
	// Same multiplication order as DrawMesh: MVP = projection * view * model.
	// The supplied model includes each passage's shear and each bay's yaw.
	m := rl.MatrixMultiply(rl.MatrixMultiply(transform, c.view), c.projection)
	box := c.bounds
	// We deliberately keep near/far straddlers. Reject only a box wholly
	// outside a common side plane (x/y +/- w), never an individual vertex.
	// A generous relative clip-space margin makes edge-on rounding a draw.
	mask := uint8(15)
	for _, x := range [...]float32{box.Min.X, box.Max.X} {
		for _, y := range [...]float32{box.Min.Y, box.Max.Y} {
			for _, z := range [...]float32{box.Min.Z, box.Max.Z} {
				px := m.M0*x + m.M4*y + m.M8*z + m.M12
				py := m.M1*x + m.M5*y + m.M9*z + m.M13
				pw := m.M3*x + m.M7*y + m.M11*z + m.M15
				eps := float32(.0001) * (1 + max(px, -px) + max(py, -py) + max(pw, -pw))
				var outside uint8
				if px < -pw-eps {
					outside |= 1
				}
				if px > pw+eps {
					outside |= 2
				}
				if py < -pw-eps {
					outside |= 4
				}
				if py > pw+eps {
					outside |= 8
				}
				mask &= outside
				if mask == 0 {
					return false
				}
			}
		}
	}
	return mask != 0
}
