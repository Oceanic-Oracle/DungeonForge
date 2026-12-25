package render

import (
	"math"

	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

const lichAnchorGemHeight = float32(1.02)

// A real breakable reliquary, visually unrelated to the turquoise ward
// crystals. A heavy stone plinth anchors four carved skeletal ribs and
// their upper iron crown; a dark red-violet soul is locked inside.
// This cached sculpture is normal opaque world geometry (including
// shadows), not a floor effect pretending to be an attackable object.
func carveLichAnchor(voxel bool) (parts [2]sculpture) {
	const (
		stone = 0x28212e
		bevel = 0x4c3b4e
		iron  = 0x544353
		bone  = 0x9b839c
		ivory = 0xc5acbb
		ink   = 0x2a172e
	)
	n := 8
	if voxel {
		n = 4
	}
	base := &parts[0]
	// Wide square/octagonal weight and a recessed stone pedestal.
	base.loft(stone, point3{}, n, section{.025, .42, .42, 0}, section{.10, .49, .49, 0}, section{.20, .46, .46, 0}, section{.32, .34, .34, 0})
	base.loft(bevel, point3{}, n, section{.095, .481, .481, 0}, section{.145, .468, .468, 0})
	base.loft(iron, point3{}, n, section{.28, .34, .34, 0}, section{.36, .34, .34, 0}, section{.45, .25, .25, 0})
	// A narrow dark inner column, deliberately not the floating shard
	// shape of a ward crystal. Curved bones make a vault around it.
	base.loft(ink, point3{}, n, section{.39, .20, .20, 0}, section{.58, .22, .22, 0}, section{.71, .16, .16, 0})
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi/2 + math.Pi/4
		d := radial(a)
		p0 := v3(d.X*.29, .30, d.Z*.29)
		p1 := v3(d.X*.43, .56, d.Z*.43)
		p2 := v3(d.X*.405, 1.08, d.Z*.405)
		p3 := v3(d.X*.23, 1.40, d.Z*.23)
		p4 := v3(d.X*.055, 1.50, d.Z*.055)
		base.rod(iron, p0, p1, .083, .086, n/2+2)
		base.rod(bone, p1, p2, .079, .077, n/2+2)
		base.rod(ivory, p2, p3, .073, .059, n/2+2)
		base.rod(bone, p3, p4, .058, .012, n/2+2)
		// Bone joint and thorn at each rib's knee; modest but clearly
		// sculpted rather than another generic crystal pedestal.
		base.rod(ivory, v3(d.X*.36, .51, d.Z*.36), v3(d.X*.49, .67, d.Z*.49), .058, .012, 4)
		base.rod(bevel, v3(d.X*.41, .75, d.Z*.41), v3(d.X*.29, .89, d.Z*.29), .034, .046, 4)
		base.rod(ink, v3(d.X*.44, .20, d.Z*.44), v3(d.X*.22, .39, d.Z*.22), .046, .028, 4)
	}
	base.loft(iron, point3{}, n, section{1.36, .22, .22, 0}, section{1.43, .22, .22, 0}, section{1.49, .12, .12, 0})
	base.loft(bevel, point3{}, n, section{1.49, .11, .11, 0}, section{1.56, .075, .075, 0})
	// Soul shaped as a deep garnet heart with brighter facets, visible
	// between ribs from the real top-down camera. The center is the
	// exact cable socket; never floats independently of the object.
	gem := &parts[1]
	lichGem(gem, v3(0, lichAnchorGemHeight, 0), .237, .38, .237, max(4, n/2), 0x6a244d, 0xc35398, 0xf5aacd)
	return
}

func lichAnchorLive(s p.Snapshot, e p.EnemyState, now float64) (thread *p.LichThreadState, active bool) {
	if e.Dead || e.Kind != p.LichAnchor || s.Lich == nil || s.Lich.Thread == nil {
		return nil, false
	}
	t := s.Lich.Thread
	if t.Anchor != e.ID || now < float64(t.Start) || now >= float64(t.End) {
		return nil, false
	}
	return t, now >= float64(t.Active)
}

// Shared normal and shadow pass: two cached meshes and no transient
// allocations or fake actors. Actual actor death removes the reliquary
// immediately; the thread effect follows this same living entity.
func drawLichAnchor(g *PrimitiveGeometry, e p.EnemyState, s p.Snapshot, scene *StylizedScene) {
	if e.Kind != p.LichAnchor || e.Dead {
		return
	}
	mode := 0
	if scene == nil {
		mode = 1
	}
	kit := &g.lichAnchor[mode]
	if kit[0].VertexCount == 0 {
		for i, b := range carveLichAnchor(mode == 1) {
			kit[i] = b.upload()
		}
	}
	shadow := scene != nil && scene.shadowPass
	material := g.material
	if scene != nil {
		material = scene.materials[materialRoyal]
		if shadow {
			material = scene.depthMaterial
		} else {
			scene.setInt("useNormalMap", 0)
			scene.setFloat("actorLight", 1)
			defer scene.setFloat("actorLight", 0)
			defer scene.setFloat("swarmGlow", 0)
		}
	}
	if !shadow {
		material.GetMap(rl.MapDiffuse).Color = rl.White
		defer func() { material.GetMap(rl.MapDiffuse).Color = rl.White }()
		if scene == nil {
			defer rl.SetShaderValue(g.shader, g.skullGlow, []float32{0}, rl.ShaderUniformFloat)
		}
	}
	t := float32(lichNow(s) / p.TickRate)
	thread, active := lichAnchorLive(s, e, lichNow(s))
	glow := float32(.08)
	if thread != nil {
		glow = .22
	}
	if active {
		glow = .62 + .07*kingSin(t*6.4)
	}
	for i, m := range kit {
		model := modelTransform(worldPosition(e.Position, 0), v3(1, 1, 1), float32(e.ID%37)*.13)
		if i == 1 {
			model = modelTransform(worldPosition(e.Position, 0), v3(1, 1, 1), t*.45)
		}
		if !shadow {
			emission := float32(.035)
			if i == 1 {
				emission = glow
			}
			if scene != nil {
				scene.setFloat("swarmGlow", emission)
				scene.setFloat("specularStrength", .36)
			} else {
				rl.SetShaderValue(g.shader, g.skullGlow, []float32{emission}, rl.ShaderUniformFloat)
			}
		}
		rl.DrawMesh(m, material, model)
		if scene != nil {
			scene.drawCalls++
			if shadow {
				scene.shadowDraws++
			}
		}
	}
}
