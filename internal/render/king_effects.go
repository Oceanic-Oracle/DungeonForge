package render

import (
	"math"
	"unsafe"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// A scar belongs to one authoritative impact, not to the moving actor. Its
// topology is built once. During playback only the opening of each fault,
// the lift of the stone hinges and the travel of the loose chips change.
const fractureVerts = 3456

type faultEdge struct {
	a, b       p.Vec2
	lipA, lipB p.Vec2
	delay      float32
}
type faultStone struct {
	corners     [5]p.Vec2
	center      p.Vec2
	high, delay float32
	shade       uint32
}
type faultChip struct {
	at, travel          p.Vec2
	lift, radius, delay float32
}
type fracturePlan struct {
	segments                [56]faultEdge
	stones                  [36]faultStone
	chips                   [36]faultChip
	nEdges, nStones, nChips int
}
type fractureRoom struct {
	d           *dungeon.Dungeon
	room        p.RoomID
	origin, dir p.Vec2
}

func (r fractureRoom) clear(q p.Vec2, margin float32) bool {
	v := q.Sub(r.origin)
	dist := v.Length()
	if dist > config.KingHewReach || v.Dot(r.dir) < dist*float32(math.Cos(config.KingHewHalfAngle)) {
		return false
	}
	// Use server collision, not a local approximation. Three parallel rays
	// leave room for the corners of a slab/loose chip near a wall or prop.
	side := v.Normalize().Perp().Mul(margin)
	reach := dist + margin
	for _, o := range [...]p.Vec2{r.origin, r.origin.Add(side), r.origin.Sub(side)} {
		if r.d.GroundReach(r.room, o, v, reach)+.0001 < reach {
			return false
		}
	}
	return true
}

type faultSeed uint32

func (s *faultSeed) next() float32 {
	*s = *s*1664525 + 1013904223
	return float32(*s>>8) * (1. / 16777216)
}
func mixFloor(a, b p.Vec2, t float32) p.Vec2 { return a.Add(b.Sub(a).Mul(t)) }
func (g *fracturePlan) build(d *dungeon.Dungeon, f p.KingFracture) {
	g.nEdges, g.nStones, g.nChips = 0, 0, 0
	if d == nil {
		return
	}
	room := d.Room(d.FindRoom(f.Origin))
	if room == nil {
		return
	}
	dir := f.Direction.Normalize()
	if dir.Dot(dir) < .95 {
		return
	}
	r := fractureRoom{d, room.ID, f.Origin, dir}
	seed := faultSeed(uint32(f.Contact) ^ 0xd887f231)
	// The trunk splits at different stones; the forks meander independently
	// and end at irregular distances. There is deliberately no outer arc.
	radial := func(angle, dist float32) p.Vec2 {
		sn, cs := math.Sincos(float64(angle) * config.KingHewHalfAngle)
		return r.origin.Add(dir.Mul(float32(cs) * dist)).Add(dir.Perp().Mul(float32(sn) * dist))
	}
	var trunk [9]p.Vec2
	trace := func(start, end p.Vec2, steps int, width float32, bank float32, store bool) {
		var line [9]p.Vec2
		var lips [9]p.Vec2
		cross := end.Sub(start).Normalize().Perp()
		for i := 0; i <= steps; i++ {
			u := float32(i) / float32(steps)
			line[i] = mixFloor(start, end, u)
			noise := seed.next() - .5
			if i > 0 && i < steps {
				line[i] = line[i].Add(cross.Mul(noise * (.58 + .53*u)))
			}
			if store {
				trunk[i] = line[i]
			}
		}
		for i := 0; i <= steps; i++ {
			tangent := line[min(i+1, steps)].Sub(line[max(0, i-1)]).Normalize()
			u := float32(i) / float32(steps)
			w := width * (.72 + .42*seed.next()) * (1 - .45*u)
			if i == steps {
				w *= .10
			}
			lips[i] = tangent.Perp().Mul(w)
		}
		for i := 0; i < steps; i++ {
			a, b := line[i], line[i+1]
			la, lb := lips[i], lips[i+1]
			if !r.clear(a.Add(la), .08) || !r.clear(a.Sub(la), .08) {
				continue
			}
			// Trim a terminal rock face at the first blocker instead of
			// stretching a crack on the far side or through an open doorway.
			if !r.clear(b.Add(lb), .08) || !r.clear(b.Sub(lb), .08) {
				lo, hi := float32(0), float32(1)
				for range 8 {
					m := (lo + hi) * .5
					test := mixFloor(a, b, m)
					off := mixFloor(la, lb, m)
					if r.clear(test.Add(off), .08) && r.clear(test.Sub(off), .08) {
						lo = m
					} else {
						hi = m
					}
				}
				b, lb = mixFloor(a, b, lo), mixFloor(la, lb, lo)
				if b.Distance(a) < .16 {
					continue
				}
			}
			center := mixFloor(a, b, .5)
			delay := .48 * center.Distance(f.Origin)
			g.segments[g.nEdges] = faultEdge{a, b, la, lb, delay}
			g.nEdges++
			// Broken flags lean away from the split on the outside banks;
			// scattered plates in the centre interrupt the hairline cracks.
			if i == 0 && !store || (bank == 0 && i%3 != 1) {
				continue
			}
			side := bank
			if side == 0 {
				side = 1
				if i%2 != 0 {
					side = -1
				}
			}
			ta := b.Sub(a)
			n := ta.Normalize().Perp().Mul(side)
			near := .85 * width
			wide := near + .42 + .48*seed.next()
			if bank != 0 {
				wide += .19
			}
			at := func(t, w float32) p.Vec2 { return a.Add(ta.Mul(t)).Add(n.Mul(w)) }
			s := faultStone{corners: [5]p.Vec2{at(.035+.22*seed.next(), near), at(.79+.16*seed.next(), near*(.69+.38*seed.next())), at(.93+.12*seed.next(), wide*(.42+.26*seed.next())), at(.43+.4*seed.next(), wide), at(-.11+.17*seed.next(), wide*(.71+.25*seed.next()))}, delay: delay, high: .35 + .41*seed.next(), shade: uint32(seed.next() * 5)}
			good := true
			for _, pt := range s.corners {
				if !r.clear(pt, .17) {
					good = false
				}
				s.center = s.center.Add(pt.Mul(.2))
			}
			if !good {
				continue
			}
			g.stones[g.nStones] = s
			g.nStones++
			p0 := mixFloor(s.corners[0], s.corners[1], seed.next())
			off := ta.Normalize().Mul((seed.next() - .5) * .8).Add(n.Mul((seed.next() - .5) * .65))
			if r.clear(p0, .21) && r.clear(p0.Add(off), .22) {
				g.chips[g.nChips] = faultChip{p0, off, .34 + .53*seed.next(), .07 + .065*seed.next(), delay}
				g.nChips++
			}
		}
	}
	reach := float32(config.KingHewReach)
	trace(radial(0, .27), radial(.035, reach*.997), 8, .20, 0, true)
	for _, sign := range [...]float32{-1, 1} {
		trace(trunk[1], radial(sign*(.93+.055*seed.next()), reach*(.94+.045*seed.next())), 7, .14, -sign, false)
		root := 2
		if sign > 0 {
			root = 3
		}
		trace(trunk[root], radial(sign*(.45+.13*seed.next()), reach*(.79+.14*seed.next())), 5, .093, 0, false)
	}
}

// The VBO is retained by the renderer and reused even across graphics-mode
// switches. One draw with reusable position, normal and color buffers; no emitters,
// per-stone draw calls, per-frame mesh creation, or temporary GL resources.
type kingFractureFX struct {
	plan     fracturePlan
	fracture p.KingFracture
	dungeon  *dungeon.Dungeon
	mesh     rl.Mesh
	normal   []float32
	xyz      []float32
	rgba     []byte
	count    int
}

func (b *kingFractureFX) storage() {
	if b.xyz == nil {
		b.xyz = make([]float32, 3*fractureVerts)
		b.normal = make([]float32, 3*fractureVerts)
		b.rgba = make([]byte, 4*fractureVerts)
	}
}
func (b *kingFractureFX) close() {
	if b.mesh.VertexCount != 0 {
		releaseSculpture(b.mesh)
		b.mesh = rl.Mesh{}
	}
}
func (b *kingFractureFX) vertex(pt, n point3, c uint32) {
	i := b.count
	b.normal[3*i], b.normal[3*i+1], b.normal[3*i+2] = n.X, n.Y, n.Z
	b.xyz[i*3], b.xyz[i*3+1], b.xyz[i*3+2] = pt.X, pt.Y, pt.Z
	b.rgba[i*4], b.rgba[i*4+1], b.rgba[i*4+2], b.rgba[i*4+3] = byte(c>>16), byte(c>>8), byte(c), 255
	b.count++
}
func (b *kingFractureFX) tri(a, c, d point3, col uint32) {
	n := rl.Vector3Normalize(rl.Vector3CrossProduct(rl.Vector3Subtract(c, a), rl.Vector3Subtract(d, a)))
	if n.Y < 0 {
		n = rl.Vector3Scale(n, -1)
	}
	b.vertex(a, n, col)
	b.vertex(c, n, col)
	b.vertex(d, n, col)
}
func (b *kingFractureFX) quad(a, c, d, e point3, col uint32) {
	b.tri(a, c, d, col)
	b.tri(a, d, e, col)
}
func faultEase(f float32) float32 { f = min(float32(1), max(float32(0), f)); return f * f * (3 - 2*f) }
func faultOpenness(age, delay float32) float32 {
	return faultEase((age-delay+1.25)/2.5) * (1 - faultEase((age-18-delay*.4)/(config.KingFractureTicks-18-delay*.4)))
}
func (b *kingFractureFX) animate(age float32, mode Mode) {
	b.count = 0
	if age < 0 || age >= config.KingFractureTicks {
		return
	}
	b.storage()
	floor := float32(.022)
	topColor := uint32(0x77746b)
	if mode == ModeVoxel {
		floor = -.017
		// Match the active room’s muted red basalt, rather than blue rocks laid on top.
		topColor = 0x584447
	}
	for _, s := range b.plan.segments[:b.plan.nEdges] {
		h := faultOpenness(age, s.delay)
		if h < .012 {
			continue
		}
		al, bl := s.lipA.Mul(h), s.lipB.Mul(h)
		la, ra := worldPosition(s.a.Add(al), floor), worldPosition(s.a.Sub(al), floor)
		lb, rb := worldPosition(s.b.Add(bl), floor), worldPosition(s.b.Sub(bl), floor)
		// Black bed and two asymmetric mineral seams, never a bright
		// border outlining the damage cone. Width closes back to zero.
		b.quad(la, ra, rb, lb, 0x15151a)
		// A chipped lip is real geometry: it rises a few centimetres as
		// plates separate, and catches the same light as the intact floor.
		edge := worldPosition(s.a.Add(al.Mul(.80)), floor+al.Length()*.29)
		edgeB := worldPosition(s.b.Add(bl.Mul(.85)), floor+bl.Length()*.25)
		b.quad(la, lb, edgeB, edge, 0x645c54)
		b.quad(edge, edgeB, worldPosition(s.b.Add(bl.Mul(.54)), floor+.002), worldPosition(s.a.Add(al.Mul(.50)), floor+.002), 0x433d3a)
	}
	for _, s := range b.plan.stones[:b.plan.nStones] {
		open := faultOpenness(age, s.delay)
		if open < .015 {
			continue
		}
		rise := open * (1 - .37*faultEase((age-s.delay-6)/9))
		var top, base, belt [5]point3
		// Two corners on the sheared edge rise; the outside remains hinged.
		// Retract below the original floor instead of popping flat caps off.
		rot := rise * s.high
		bed := floor - .10*(1-open)
		tint := topColor + s.shade*0x030303
		midpoint := worldPosition(s.center, bed+rot*.49)
		for i, q := range s.corners {
			y := rot * [5]float32{1, .79, .43, .045, .11}[i]
			top[i] = worldPosition(q, bed+y)
			base[i] = worldPosition(mixFloor(s.center, q, .96), floor-.031)
			belt[i] = worldPosition(mixFloor(s.center, q, .985), bed+y*.72)
		}
		for i := range top {
			j := (i + 1) % 5
			b.tri(top[i], top[j], midpoint, tint+uint32((i+int(s.shade))%3)*0x030302)
			b.quad(top[i], belt[i], belt[j], top[j], 0x423e3d+s.shade*0x020202)
			b.quad(belt[i], base[i], base[j], belt[j], 0x2a292b+uint32((i+1)%3)*0x040403)
		}
	}
	for _, ch := range b.plan.chips[:b.plan.nChips] {
		u := (age - ch.delay) / 14
		if u < 0 || u >= 1 {
			continue
		}
		h := 4 * u * (1 - u)
		size := ch.radius * (1 - faultEase((u-.74)/.26))
		q := ch.at.Add(ch.travel.Mul(u))
		y := floor + ch.lift*h
		a := worldPosition(q.Add(p.Vec2{X: -size, Y: -.4 * size}), y)
		c := worldPosition(q.Add(p.Vec2{X: size, Y: -.75 * size}), y-size*.21)
		d := worldPosition(q.Add(p.Vec2{X: .33 * size, Y: 1.04 * size}), y+.12*size)
		tip := worldPosition(q, y+size*1.16)
		b.tri(a, c, tip, 0x81796e)
		b.tri(c, d, tip, 0x5a5550)
		b.tri(d, a, tip, 0x686663)
		b.tri(d, c, a, 0x3e3a39)
	}
}
func (b *kingFractureFX) draw(r *Renderer, s p.Snapshot) {
	d, mode := r.dungeon, r.mode
	f := s.King.Fracture
	if s.Tick < f.Contact {
		return
	}
	age := float32(s.Tick-f.Contact) + s.FrameOffset*p.TickRate
	if age < 0 || age >= config.KingFractureTicks {
		return
	}
	if b.dungeon != d || b.fracture != *f {
		b.plan.build(d, *f)
		b.dungeon = d
		b.fracture = *f
	}
	b.animate(age, mode)
	b.drawMesh(r)
}

// The two impact types share a retained mesh. Each animation writes its
// own transient geometry before rendering; no permanent floor changes.
func (b *kingFractureFX) drawMesh(r *Renderer) {
	if b.count == 0 {
		return
	}
	if b.mesh.VertexCount == 0 {
		b.mesh = rl.Mesh{VertexCount: fractureVerts, TriangleCount: fractureVerts / 3, Vertices: &b.xyz[0], Normals: &b.normal[0], Colors: &b.rgba[0]}
		rl.UploadMesh(&b.mesh, true)
	}
	m := b.mesh
	m.VertexCount = int32(b.count)
	m.TriangleCount = m.VertexCount / 3
	rl.UpdateMeshBuffer(m, 0, unsafe.Slice((*byte)(unsafe.Pointer(&b.xyz[0])), 12*b.count), 0)
	rl.UpdateMeshBuffer(m, 2, unsafe.Slice((*byte)(unsafe.Pointer(&b.normal[0])), 12*b.count), 0)
	rl.UpdateMeshBuffer(m, 3, b.rgba[:4*b.count], 0)
	rl.DrawRenderBatchActive()
	rl.DisableBackfaceCulling()
	// Shade these faces as real floor stone in both modes. The 3D dungeon's
	// material applies the same world-space stone grain, shadows and lights.
	mat := r.geometry.material
	if r.stylized != nil {
		mat = r.stylized.materials[materialCloth]
		r.stylized.setInt("useNormalMap", 0)
		r.stylized.setFloat("specularStrength", .24)
	}
	diffuse := mat.GetMap(rl.MapDiffuse)
	saved := diffuse.Color
	diffuse.Color = rl.White
	rl.DrawMesh(m, mat, rl.MatrixIdentity())
	diffuse.Color = saved
	rl.EnableBackfaceCulling()
}
