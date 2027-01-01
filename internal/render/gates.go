package render

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

// Leave space for the two-unit leaf, the next arcade pillar and its trim.
const gateRecessLength = float32(2.65)

func corridorWallSpan(d *dungeon.Dungeon, c dungeon.Rect) (center, length float32) {
	lo, hi := c.Min.Y, c.Max.Y
	horizontal := d.Horizontal(c)
	if horizontal {
		lo, hi = c.Min.X, c.Max.X
	}
	for _, door := range d.Doors {
		if !c.Contains(door.Position) {
			continue
		}
		recess := gateRecessLength + (door.Width-4)/2
		p := door.Position.Y
		if horizontal {
			p = door.Position.X
		}
		if p == lo {
			lo += recess
		} else if p == hi {
			hi -= recess
		}
	}
	return (lo + hi) / 2, hi - lo
}
func gateArchYaw(layout *dungeon.Dungeon, d protocol.DoorState) float32 {
	n := layout.Doors[d.ID].Inward
	if n.X != 0 {
		return n.X * math.Pi / 2
	}
	if n.Y < 0 {
		return math.Pi
	}
	return 0
}

// Both faces are visible from the corridor and from the arena. The origin
// is the hinge, and the curved top follows the stone arch.
func gateLeaf() rl.Mesh {
	var b sculpture
	top := func(x float32) float32 { return 2.08 + 1.23*float32(math.Sqrt(float64((x+.15)/2.15))) }
	wood := []uint32{0x68351f, 0x81442a, 0x713720, 0x5b2b1d, 0x784026}
	for i := 0; i < 10; i++ {
		x := float32(i) * .2
		h := top(x + .1)
		b.box(wood[i%5], v3(x+.1, h/2+.015, 0), .194, h-.03, .158)
		for _, z := range []float32{-.081, .081} {
			for j := 0; j < 3; j++ {
				u := x + .032 + .064*float32(j)
				y := .1 + .19*float32((i*3+j*5)%9)
				b.rod(0x48251b, v3(u, y, z), v3(u+.012, y+.53, z), .008, 0, 4)
			}
		}
	}
	for _, side := range []float32{-1, 1} {
		for _, x := range []float32{.075, 1.92} {
			h := top(x)
			b.box(0x343438, v3(x, h/2, side*.102), .14, h, .062)
		}
		for j := 0; j < 10; j++ {
			a, c := float32(j)*.2, float32(j+1)*.2
			b.rod(0x413b36, v3(a, top(a)-.075, side*.1), v3(c, top(c)-.075, side*.1), .093, .093, 6)
		}
		for _, y := range []float32{.2, 1.32, 2.18} {
			b.box(0x353439, v3(1, y, side*.14), 1.99, .148, .058)
			b.box(oldGold, v3(1, y-.057, side*.174), 1.97, .016, .018)
			for j := 0; j < 7; j++ {
				x := .09 + float32(j)*.302
				b.rod(0xbb8b51, v3(x, y, side*.167), v3(x, y, side*.197), .038, .021, 6)
			}
		}
		// Forged braces and a split sunburst at the meeting edges.
		for _, y := range []float32{.29, 2.09} {
			b.rod(0x454143, v3(.1, y, side*.102), v3(1.81, 1.32, side*.102), .069, .069, 6)
		}
		for j := -4; j <= 4; j++ {
			a := float64(j) * math.Pi / 9
			x, y := float32(math.Cos(a)), float32(math.Sin(a))
			l := .51 + float32((j+4)%2)*.24
			b.rod(0xb38249, v3(1.99-.29*x, 1.32+.29*y, side*.186), v3(1.99-l*x, 1.32+l*y, side*.186), .052, 0, 5)
		}
		for j := 0; j < 16; j++ {
			point := func(i int) point3 {
				a := math.Pi * float64(i) / 16
				return v3(1.98-.354*float32(math.Sin(a)), 1.32+.354*float32(math.Cos(a)), side*.205)
			}
			b.rod(oldGold, point(j), point(j+1), .032, .032, 6)
		}
		b.rod(0xd0a361, v3(1.84, 1.32, side*.18), v3(1.84, 1.32, side*.285), .14, .074, 8)
	}
	return b.upload()
}

type gateMotion struct {
	closed               bool
	from, angle, elapsed float32
}

func (m *gateMotion) step(closed bool, dt float32) bool {
	if closed != m.closed {
		m.closed = closed
		m.from = m.angle
		m.elapsed = 0
	}
	before := m.elapsed
	m.elapsed += dt
	if !closed {
		t := min(1, m.elapsed/.85)
		m.angle = m.from + (1-m.from)*t*t*(3-2*t)
		return false
	}
	const impact = .38
	t := min(1, m.elapsed/impact)
	m.angle = m.from * (1 - t*t)
	if m.elapsed > impact {
		u := min(1, (m.elapsed-impact)/.13)
		m.angle = .042 * m.from * 4 * u * (1 - u)
	}
	return before < impact && m.elapsed >= impact && m.from > 0
}

type gateSet struct {
	arch, leaf                   rl.Mesh
	bossArch, bossLeaf, bossProp [2]rl.Mesh
	motion                       map[string]gateMotion
}

func (r *Renderer) updateGates(doors []protocol.DoorState, dt float32) {
	for _, d := range doors {
		m, ok := r.gates.motion[d.ID]
		if !ok {
			m.closed = d.Closed
			if !d.Closed {
				m.angle = 1
				m.from = 1
			}
		}
		if m.step(d.Closed, dt) && r.stylized != nil && r.exploration.gates[d.ID] {
			for j := 0; j < 18; j++ {
				n := uint32(j)
				axis := r.dungeon.Doors[d.ID].Inward
				offset := axis.Perp().Mul(particleNoise(n, 1)*1.6 - .8)
				p := worldPosition(d.Position.Add(offset), .07)
				v := worldPosition(offset.Add(axis.Mul(particleNoise(n, 3)*3-1.5)), .4+particleNoise(n, 2))
				r.stylized.emitParticle(p, v, .28+.21*particleNoise(n, 4), .065, 2.5, rgb(0x927c65))
			}
		}
		r.gates.motion[d.ID] = m
	}
}

func gateYaw(open float32) float32 {
	// Fold into the corridor so the closing sweep stays outside the room.
	return open * math.Pi / 2
}

func gateArchTransform(layout *dungeon.Dungeon, d protocol.DoorState) rl.Matrix {
	m := modelTransform(worldPosition(d.Position, 0), v3(d.Width/4, 1, 1), gateArchYaw(layout, d))
	return passageTransform(m, layout.Doors[d.ID].PassageSlope, d.Position)
}

func gateTransforms(layout *dungeon.Dungeon, d protocol.DoorState, open float32) [2]rl.Matrix {
	a := gateYaw(open)
	base := gateArchYaw(layout, d)
	side := layout.Doors[d.ID].Inward.Perp().Mul(-d.Width / 2)
	scale := v3(d.Width/4, 1, 1)
	slope := layout.Doors[d.ID].PassageSlope
	return [2]rl.Matrix{
		passageTransform(modelTransform(worldPosition(d.Position.Sub(side), 0), scale, base+a), slope, d.Position),
		passageTransform(modelTransform(worldPosition(d.Position.Add(side), 0), scale, base+math.Pi-a), slope, d.Position),
	}
}

func (r *Renderer) drawVoxelDoor(d protocol.DoorState) {
	if theme := r.dungeon.DoorTheme(d.ID); theme != "" {
		mat := r.geometry.material
		mat.GetMap(rl.MapDiffuse).Color = rl.White
		transform := gateArchTransform(r.dungeon, d)
		r.geometry.mask.withRoomStone(r.dungeon, d.Position, func() {
			rl.DrawMesh(r.gates.arch, mat, transform)
		})
		rl.DrawMesh(r.gates.themeArch(theme), mat, transform)
		for _, leaf := range gateTransforms(r.dungeon, d, r.gates.motion[d.ID].angle) {
			rl.DrawMesh(r.gates.themeLeaf(theme), mat, leaf)
		}
		return
	}
	// Inset the hinges so the open leaves clear the flat corridor walls.
	const inset = .25
	yaw := gateYaw(r.gates.motion[d.ID].angle)
	width := d.Width/2 - inset
	base := gateArchYaw(r.dungeon, d)
	across := r.dungeon.Doors[d.ID].Inward.Perp()
	r.geometry.mask.withRoomStone(r.dungeon, d.Position, func() {
		reveal := false
		if r.foreground.door(d.ID, "", false) {
			reveal = r.geometry.foregroundUniforms.begin(r.foreground, false)
		}
		defer r.geometry.foregroundUniforms.end(reveal)
		for _, side := range []float32{-1, 1} {
			post := worldPosition(d.Position.Add(across.Mul(-side*(width+inset/2))), 1.05)
			r.geometry.Draw(ShapeCube, post, v3(.29, 2.2, .37), base, rgb(0x5c595e))
		}
	})
	for _, side := range []float32{-1, 1} {
		hinge := worldPosition(d.Position.Add(across.Mul(-side*width)), 1)
		angle := base - side*yaw
		transform := modelTransform(hinge, v3(1, 1, 1), angle)
		center := rl.Vector3Transform(v3(-side*width/2, 0, 0), transform)
		draw := func(scale point3, tint uint32) {
			m := passageTransform(modelTransform(center, scale, angle), r.dungeon.Doors[d.ID].PassageSlope, d.Position)
			r.geometry.drawTransformed(ShapeCube, m, rgb(tint))
		}
		draw(v3(width-.04, 1.96, .14), 0x694e40)
		for _, y := range []float32{.43, 1.57} {
			center.Y = y
			draw(v3(width-.06, .13, .19), 0x39383e)
		}
	}
}
