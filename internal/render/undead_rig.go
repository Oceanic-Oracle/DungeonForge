package render

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Vertex-painted pieces in the same model space for the colour and depth passes.
// Voxel mode stacks rectangular cross sections at the same anatomical landmarks.
type carving struct {
	sculpture
	voxel bool
}

func (b *carving) form(c uint32, center point3, rings ...section) {
	if !b.voxel {
		b.loft(c, center, 10, rings...)
		return
	}
	for i := 1; i < len(rings); i++ {
		a, z := rings[i-1], rings[i]
		b.box(c, rl.Vector3Add(center, v3(0, (a.y+z.y)*.5, (a.offset+z.offset)*.5)), a.x+z.x, z.y-a.y, a.z+z.z)
	}
}

func (b *carving) spine(c uint32, width float32, points ...point3) {
	for i := 1; i < len(points); i++ {
		b.rod(c, points[i-1], points[i], width, width, 5)
	}
}

type carvedRig struct {
	g       *PrimitiveGeometry
	scene   *StylizedScene
	parts   []rl.Mesh
	root    rl.Matrix
	shadow  bool
	opacity uint8
}

func rigFor(g *PrimitiveGeometry, s *StylizedScene, kit *[2][]rl.Mesh, build func(bool) []carving, root rl.Matrix) carvedRig {
	mode := 0
	if s == nil {
		mode = 1
	}
	if kit[mode] == nil {
		for _, part := range build(s == nil) {
			kit[mode] = append(kit[mode], part.upload())
		}
	}
	return meshRig(g, s, kit[mode], root)
}

func meshRig(g *PrimitiveGeometry, s *StylizedScene, parts []rl.Mesh, root rl.Matrix) carvedRig {
	r := carvedRig{g, s, parts, root, s != nil && s.shadowPass, 255}
	if s != nil && !r.shadow {
		s.setInt("useNormalMap", 0)
		s.setFloat("actorLight", 1)
		s.setFloat("specularStrength", surfaceStyles[materialBone].specular)
	}
	return r
}

func (r carvedRig) finish() {
	if r.shadow {
		return
	}
	if r.scene != nil {
		r.scene.setFloat("actorLight", 0)
		r.scene.setFloat("swarmGlow", 0)
	} else {
		rl.SetShaderValue(r.g.shader, r.g.skullGlow, []float32{0}, rl.ShaderUniformFloat)
	}
}

func (r carvedRig) draw(part int, local rl.Matrix, glow float32) {
	mat := r.g.material
	if r.shadow {
		mat = r.scene.depthMaterial
		r.scene.shadowDraws++
	} else {
		if r.scene != nil {
			mat = r.scene.materials[materialBone]
			r.scene.setFloat("swarmGlow", glow)
		} else {
			rl.SetShaderValue(r.g.shader, r.g.skullGlow, []float32{glow}, rl.ShaderUniformFloat)
		}
		tint := rl.White
		tint.A = r.opacity
		mat.GetMap(rl.MapDiffuse).Color = tint
	}
	if r.scene != nil {
		r.scene.drawCalls++
	}
	rl.DrawMesh(r.parts[part], mat, rl.MatrixMultiply(local, r.root))
}

// +Z is the front. Pitch rolls the top of a joint towards the target.
func jointAt(p point3, yaw, pitch float32) rl.Matrix {
	sin, cos := float32(math.Sin(float64(yaw))), float32(math.Cos(float64(yaw)))
	a, b := float32(math.Sin(float64(pitch))), float32(math.Cos(float64(pitch)))
	return rl.Matrix{M0: cos, M2: -sin, M4: sin * a, M5: b, M6: cos * a, M8: sin * b, M9: -a, M10: cos * b, M12: p.X, M13: p.Y, M14: p.Z, M15: 1}
}

func jointPoint(m rl.Matrix, x, y, z float32) point3 { return rl.Vector3Transform(v3(x, y, z), m) }

// Limb meshes run from 0 to 1 along local Y, with a circular joint at each end.
func (r carvedRig) limb(part int, from, to point3, glow float32) {
	d := rl.Vector3Subtract(to, from)
	if rl.Vector3LengthSqr(d) < .00001 {
		return
	}
	r.draw(part, kingAxis(from, d, rl.Vector3Length(d), 1), glow)
}

func animStep(t float32) float32 { t = min(1, max(0, t)); return t * t * (3 - 2*t) }
func animSin(a float32) float32  { return float32(math.Sin(float64(a))) }

// All idle frequencies are multiples of 0.01. Wrap after 100 cycles so
// breathing, cloth and hands cross the boundary together without a jump.
func undeadIdlePhase(phase float64) float32 {
	return float32(math.Mod(phase, 200*math.Pi))
}
