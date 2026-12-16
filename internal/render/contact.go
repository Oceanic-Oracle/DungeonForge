package render

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

// A soft ambient shadow fills the gap left by depth bias at contact points.
// Use a shared radial mesh so no extra shadow texture is needed.
type contactShadow struct {
	mesh     rl.Mesh
	material rl.Material
}

func makeContactShadow() contactShadow {
	var b sculpture
	const n = 24
	for i := 0; i < n; i++ {
		a, d := radial(float64(i)*2*math.Pi/n), radial(float64(i+1)*2*math.Pi/n)
		b.face(0x040505, point3{}, a, d)
	}
	for i := 0; i < len(b.paint); i += 12 {
		b.paint[i+7] = 0
		b.paint[i+11] = 0
	}
	return contactShadow{b.upload(), rl.LoadMaterialDefault()}
}
func (c contactShadow) close() {
	releaseSculpture(c.mesh)
	rl.UnloadMaterial(c.material)
}
func (s *StylizedScene) contact(at point3, w, d, yaw float32, alpha uint8) {
	if s.shadowPass || alpha == 0 {
		return
	}
	at.Y = .027
	m := s.ambientShadow.material
	m.GetMap(rl.MapDiffuse).Color = rl.White
	m.GetMap(rl.MapDiffuse).Color.A = alpha
	rl.DisableDepthMask()
	rl.DrawMesh(s.ambientShadow.mesh, m, modelTransform(at, v3(w, 1, d), yaw))
	rl.EnableDepthMask()
	s.drawCalls++
}
