package render

import (
	"math"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// The beast's grounded fist/feet crush only the stones near the landing.
// This is an impact, not a second forward fissure or a painted damage disk.
// Its deterministic geometry is generated at the authoritative contact,
// remains stationary as the boss runs away, and settles back into the floor.
type landingChip struct {
	start, end              p.Vec2
	lift, size, delay, life float32
	ice                     bool
}
type landingPuff struct {
	start, end p.Vec2
	delay      float32
}

type landingPlan struct {
	faults                           [24]faultEdge
	plates                           [10]faultStone
	chips                            [18]landingChip
	puffs                            [8]landingPuff
	nFaults, nPlates, nChips, nPuffs int
}
type landingGround struct {
	d      *dungeon.Dungeon
	room   p.RoomID
	origin p.Vec2
}

func (g landingGround) clear(q p.Vec2, margin float32) bool {
	v := q.Sub(g.origin)
	dist := v.Length()
	if dist+margin > config.KingLeapRadius {
		return false
	}
	if dist < .008 {
		return g.d.CanOccupy(q, margin)
	}
	side := v.Normalize().Perp().Mul(margin)
	reach := dist + margin
	for _, o := range [...]p.Vec2{g.origin, g.origin.Add(side), g.origin.Sub(side)} {
		if g.d.GroundReach(g.room, o, v, reach)+.0001 < reach {
			return false
		}
	}
	return true
}
func (g landingGround) clipped(a, b p.Vec2, margin float32) (p.Vec2, bool) {
	if !g.clear(a, margin) {
		return a, false
	}
	if g.clear(b, margin) {
		return b, true
	}
	lo, hi := float32(0), float32(1)
	for range 9 {
		u := (lo + hi) * .5
		if g.clear(mixFloor(a, b, u), margin) {
			lo = u
		} else {
			hi = u
		}
	}
	q := mixFloor(a, b, lo)
	return q, q.Distance(a) > .06
}
func (b *landingPlan) build(d *dungeon.Dungeon, impact p.KingImpact) {
	b.nFaults, b.nPlates, b.nChips, b.nPuffs = 0, 0, 0, 0
	if d == nil {
		return
	}
	id := d.FindRoom(impact.Origin)
	if id == "" {
		return
	}
	g := landingGround{d, id, impact.Origin}
	seed := faultSeed(uint32(impact.Contact) ^ 0xd552cf2d)
	forward := impact.Direction.Normalize()
	if forward.Dot(forward) < .9 {
		forward = p.Vec2{Y: 1}
	}
	radial := func(a float32) p.Vec2 { return forward.Mul(kingCos(a)).Add(forward.Perp().Mul(kingSin(a))) }
	// The local free gauntlet (opposite the shoulder sword) lands ahead
	// of the bent torso. The damage itself remains centered on Origin.
	fist := impact.Origin.Add(forward.Mul(.47)).Sub(forward.Perp().Mul(.18))
	if !g.clear(fist, .10) {
		fist = impact.Origin
	}
	for n := 0; n < 6; n++ {
		a := float32(n)*math.Pi/3 + (.1 + .52*seed.next())
		dir := radial(a)
		start := fist
		if n%2 == 0 {
			start = mixFloor(impact.Origin, fist, .25)
		}
		end := impact.Origin.Add(dir.Mul(.74 + .7*seed.next()))
		mid := mixFloor(start, end, .46).Add(dir.Perp().Mul((seed.next() - .5) * .24))
		pts := [3]p.Vec2{start, mid, end}
		sizes := [3]float32{.042 + .044*seed.next(), .029 + .021*seed.next(), .005}
		for i := 0; i < 2; i++ {
			a, c := pts[i], pts[i+1]
			var ok bool
			c, ok = g.clipped(a, c, sizes[i]+.012)
			if !ok {
				continue
			}
			dir := c.Sub(a).Normalize().Perp()
			b.faults[b.nFaults] = faultEdge{a: a, b: c, lipA: dir.Mul(sizes[i]), lipB: dir.Mul(sizes[i+1]), delay: .32 * float32(i)}
			b.nFaults++
			// Some cracks fork and die out in the fractured flagstones.
			if i == 1 && n%2 == 0 {
				branch := mixFloor(a, c, .32)
				q := branch.Add(dir.Mul(.28 + .16*seed.next()))
				if q, ok = g.clipped(branch, q, .04); ok {
					side := q.Sub(branch).Normalize().Perp()
					b.faults[b.nFaults] = faultEdge{a: branch, b: q, lipA: side.Mul(.023), lipB: side.Mul(.004), delay: .68}
					b.nFaults++
				}
			}
		}
	}
	for i := 0; i < 9; i++ {
		dir := radial(float32(i)*.698132 + seed.next()*.59)
		offset := .20 + .65*seed.next()
		center := impact.Origin.Add(dir.Mul(offset))
		size := .17 + .19*seed.next()
		plate := faultStone{center: center, high: .13 + .29*seed.next(), delay: seed.next() * .95, shade: uint32(seed.next() * 4)}
		good := true
		for j := range plate.corners {
			v := radial(float32(j)*1.256637 + float32(i)*.53).Mul(size * (.82 + .37*seed.next()))
			plate.corners[j] = center.Add(v)
			if !g.clear(plate.corners[j], .025) {
				good = false
			}
		}
		if good {
			b.plates[b.nPlates] = plate
			b.nPlates++
		}
	}
	for i := 0; i < 15; i++ {
		dir := radial(float32(i)*.418879 + seed.next()*.63)
		start := mixFloor(impact.Origin, fist, .30+.50*seed.next()).Add(dir.Mul(.12 + .15*seed.next()))
		target := impact.Origin.Add(dir.Mul(.74 + .58*seed.next()))
		if end, ok := g.clipped(start, target, .16); ok {
			chip := landingChip{start: start, end: end, lift: .30 + .46*seed.next(), size: .045 + .068*seed.next(), delay: seed.next() * 1.05, life: 8 + 4*seed.next(), ice: i%3 == 0}
			if chip.ice {
				chip.lift += .27
				chip.size *= 1.08
			}
			b.chips[b.nChips] = chip
			b.nChips++
			if i%2 == 0 {
				// Leave enough actual room for the expanding feathered
				// billboard, not merely its center, before caching it.
				a, z := mixFloor(start, end, .38), mixFloor(start, end, .86)
				if end, ok := g.clipped(a, z, .43); ok {
					b.puffs[b.nPuffs] = landingPuff{start: a, end: end, delay: b.chips[b.nChips-1].delay}
					b.nPuffs++
				}
			}
		}
	}
}
func landingOpen(age, delay float32) float32 {
	return faultEase((age-delay+1.1)/2.0) * (1 - faultEase((age-5)/(config.KingLeapBurstTicks-5)))
}
func (b *landingPlan) stoneMesh(mesh *kingFractureFX, age float32, mode Mode) {
	mesh.count = 0
	if age < 0 || age >= config.KingLeapBurstTicks {
		return
	}
	mesh.storage()
	floor, stone := float32(.023), uint32(0x77746b)
	if mode == ModeVoxel {
		floor, stone = -.016, 0x584447
	}
	for _, f := range b.faults[:b.nFaults] {
		h := landingOpen(age, f.delay)
		if h < .01 {
			continue
		}
		a, c := f.lipA.Mul(h), f.lipB.Mul(h)
		l0, r0 := worldPosition(f.a.Add(a), floor), worldPosition(f.a.Sub(a), floor)
		l1, r1 := worldPosition(f.b.Add(c), floor), worldPosition(f.b.Sub(c), floor)
		mesh.quad(l0, r0, r1, l1, 0x15151a)
		mesh.quad(l0, l1, worldPosition(f.b.Add(c.Mul(.56)), floor+c.Length()*.22), worldPosition(f.a.Add(a.Mul(.59)), floor+a.Length()*.28), 0x554b47)
	}
	for _, plate := range b.plates[:b.nPlates] {
		h := landingOpen(age, plate.delay)
		if h < .012 {
			continue
		}
		rise := h * plate.high
		bed := floor - .10*(1-h)
		var top, bottom [5]point3
		for i, q := range plate.corners {
			top[i] = worldPosition(q, bed+rise*[5]float32{.17, .54, 1, .65, .09}[i])
			bottom[i] = worldPosition(mixFloor(plate.center, q, .95), floor-.04)
		}
		center := worldPosition(plate.center, bed+rise*.54)
		for i := range top {
			j := (i + 1) % 5
			mesh.tri(top[i], top[j], center, stone+plate.shade*0x030303+uint32(i%3)*0x020202)
			mesh.quad(top[i], bottom[i], bottom[j], top[j], 0x383435+uint32((i+int(plate.shade))%3)*0x030303)
		}
	}
	for _, chip := range b.chips[:b.nChips] {
		u := (age + .35 - chip.delay) / chip.life
		if u < 0 || u >= 1 {
			continue
		}
		size := chip.size * (1 - faultEase((u-.71)/.29))
		h := floor + .045 + 4*u*(1-u)*chip.lift
		q := mixFloor(chip.start, chip.end, u)
		dir := chip.end.Sub(chip.start).Normalize()
		side := dir.Perp()
		s, c := kingSin(u*7.3+chip.size*31), kingCos(u*7.3+chip.size*31)
		a := worldPosition(q.Add(side.Mul(size*c)).Add(dir.Mul(-size*.52)), h+size*s)
		v := worldPosition(q.Sub(side.Mul(size*c)).Add(dir.Mul(-size*.49)), h-size*s)
		w := worldPosition(q.Add(dir.Mul(size*.93)), h-size*.25)
		tip := worldPosition(q, h+size*(1.12+.4*s))
		cols := [3]uint32{stone + 0x10100c, 0x514b49, 0x66615d}
		if chip.ice {
			cols = [3]uint32{0xb3e9ff, 0x4788c5, 0x74adc9}
			tip.Y += size * .6
		}
		mesh.tri(a, v, tip, cols[0])
		mesh.tri(v, w, tip, cols[1])
		mesh.tri(w, a, tip, cols[2])
		mesh.tri(w, v, a, cols[1])
	}
}

// Soft icy dust billows a fraction of a metre above the heaved flagstones.
// The alpha source is a handful of irregular puffs, not a radius outline.
// They use the existing wake VBO and normal depth testing, not emitters.
func (b *landingPlan) dustMesh(mesh *kingWakeFX, age float32, camera rl.Camera3D, origin p.Vec2) {
	mesh.count = 0
	b.appendDust(mesh, age, camera, origin)
}
func (b *landingPlan) appendDust(mesh *kingWakeFX, age float32, camera rl.Camera3D, origin p.Vec2) {
	if age < 0 || age >= 11 {
		return
	}
	mesh.storage()
	eye := rl.Vector3Normalize(rl.Vector3Subtract(camera.Position, worldPosition(origin, .25)))
	right := rl.Vector3Normalize(rl.Vector3CrossProduct(v3(0, 1, 0), eye))
	if rl.Vector3LengthSqr(right) < .1 {
		right = v3(1, 0, 0)
	}
	up := rl.Vector3Normalize(rl.Vector3CrossProduct(eye, right))
	for i, ch := range b.puffs[:b.nPuffs] {
		u := (age + .5 - ch.delay) / 10.5
		if u <= 0 || u >= 1 {
			continue
		}
		alpha := .51 * (1 - u) * swingEase((age+.85)/1.8)
		at := mixFloor(ch.start, ch.end, u)
		center := worldPosition(at, .17+.31*u)
		size := .16 + .22*u
		ring := [6]wakeVertex{}
		inner := [6]wakeVertex{}
		core := wakeVertex{center, wakeColor(0xbeE5f5, alpha)}
		for j := range ring {
			theta := float32(j)*math.Pi/3 + float32(i)*.58
			dx, dy := kingCos(theta)*size*(1+.11*kingSin(float32(i+j)*2.1)), kingSin(theta)*size*.58
			offset := rl.Vector3Add(rl.Vector3Scale(right, dx), rl.Vector3Scale(up, dy))
			ring[j] = wakeVertex{rl.Vector3Add(center, offset), wakeColor(0x7196ad, 0)}
			inner[j] = wakeVertex{rl.Vector3Add(center, rl.Vector3Scale(offset, .46)), wakeColor(0x9ec9da, alpha*.54)}
		}
		for j := range ring {
			k := (j + 1) % 6
			mesh.tri(core, inner[j], inner[k])
			mesh.quad(inner[j], ring[j], ring[k], inner[k])
		}
	}
	// Brief glints along the trajectories of the physical icy chips:
	// their small hot centers fade to blue and then transparent. These
	// shoot up and out, instead of marking a circle across the floor.
	for _, ch := range b.chips[:b.nChips] {
		if !ch.ice {
			continue
		}
		u := (age + .35 - ch.delay) / ch.life
		if u < .01 || u > .72 {
			continue
		}
		at := func(t float32) point3 { return worldPosition(mixFloor(ch.start, ch.end, t), .065+4*t*(1-t)*ch.lift) }
		head, tail := at(u), at(max(0, u-.15))
		tangent := rl.Vector3Normalize(rl.Vector3Subtract(head, tail))
		side := rl.Vector3Normalize(rl.Vector3CrossProduct(tangent, eye))
		mid := rl.Vector3Lerp(tail, head, .74)
		side = rl.Vector3Scale(side, .038*(1-u))
		center := wakeVertex{mid, wakeColor(0xe6faff, .86*swingEase((.72-u)/.26))}
		rim := wakeColor(0x5ca7dc, 0)
		tips := [4]wakeVertex{{head, rim}, {rl.Vector3Add(mid, side), rim}, {tail, rim}, {rl.Vector3Subtract(mid, side), rim}}
		for i := range tips {
			mesh.tri(center, tips[i], tips[(i+1)%4])
		}
	}
}

type kingLandingFX struct {
	plan    landingPlan
	impact  p.KingImpact
	dungeon *dungeon.Dungeon
}

func (b *kingLandingFX) draw(r *Renderer, s p.Snapshot) {
	f := s.King.LeapImpact
	if s.Tick < f.Contact {
		return
	}
	age := float32(s.Tick-f.Contact) + s.FrameOffset*p.TickRate
	if age < 0 || age >= config.KingLeapImpactTicks {
		return
	}
	if b.dungeon != r.dungeon || b.impact != *f {
		b.plan.build(r.dungeon, *f)
		b.dungeon = r.dungeon
		b.impact = *f
	}
	b.plan.stoneMesh(&r.fracture, age, r.mode)
	r.fracture.drawMesh(r)
	b.plan.scarMesh(&r.kingWake, age, r.mode, r.camera, f.Origin)
	b.plan.appendDust(&r.kingWake, age, r.camera, f.Origin)
	r.kingWake.drawMesh()
}
