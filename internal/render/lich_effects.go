package render

import (
	"math"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// The Lich's magic is distinct from Morgrave's heavy steel/frost. Spectral
// mint and pale lilac illuminate the actual staff, bones and cursed stone.
// This pass shares the retained translucent VBO with other boss effects;
// it has no particle queue, no local event clock and no persistent GL state.
const (
	lichFXMint     = uint32(0x9cf3e5)
	lichFXTeal     = uint32(0x4eacba)
	lichFXViolet   = uint32(0xcbb1ff)
	lichFXAmethyst = uint32(0x9861ce)
	lichFXWhite    = uint32(0xe4f6ff)
	lichFXBone     = uint32(0xddd0b0)
	lichFXInk      = uint32(0x251e35)
)

type lichSpellMesh struct {
	mesh              *kingWakeFX
	camera            rl.Camera3D
	bounds            dungeon.Rect
	dungeon           *dungeon.Dungeon
	room              p.RoomID
	bounded, submit   bool
	scene             *StylizedScene
	mode              Mode
	batches, vertices int
}

func lichNow(s p.Snapshot) float64 {
	if s.SwarmTick > 0 {
		return s.SwarmTick
	}
	return float64(s.Tick) + float64(s.FrameOffset)*p.TickRate
}
func lichFraction(now float64, start, end uint64) float32 {
	if end <= start {
		return 0
	}
	return min(float32(1), max(float32(0), float32(now-float64(start))/float32(end-start)))
}
func newLichSpellMesh(b *kingWakeFX, camera rl.Camera3D, d *dungeon.Dungeon, room p.RoomID, origin p.Vec2, submit bool) lichSpellMesh {
	b.count = 0
	b.storage()
	g := lichSpellMesh{mesh: b, camera: camera, dungeon: d, room: room, submit: submit}
	if d != nil {
		if room == "" {
			room = d.FindRoom(origin)
			g.room = room
		}
		if r := d.Room(room); r != nil {
			g.bounded, g.bounds = true, r.Bounds
		}
	}
	return g
}
func (g *lichSpellMesh) flush() {
	n := g.mesh.count
	if n == 0 {
		return
	}
	if g.submit {
		g.mesh.drawMesh()
	}
	g.batches++
	g.vertices += n
	g.mesh.count = 0
}
func (g *lichSpellMesh) fit(n int) {
	if g.mesh.count+n > kingWakeVertices {
		g.flush()
	}
}
func (g *lichSpellMesh) point(q point3) point3 {
	if g.bounded {
		q.X = max(g.bounds.Min.X+.065, min(g.bounds.Max.X-.065, q.X))
		q.Z = max(g.bounds.Min.Y+.065, min(g.bounds.Max.Y-.065, q.Z))
	}
	q.Y = max(.018, q.Y)
	return q
}
func (g *lichSpellMesh) tri(a, b, c wakeVertex) {
	g.fit(3)
	a.pt, b.pt, c.pt = g.point(a.pt), g.point(b.pt), g.point(c.pt)
	g.mesh.tri(a, b, c)
}
func (g *lichSpellMesh) quad(a, b, c, d wakeVertex) {
	g.fit(6)
	a.pt, b.pt, c.pt, d.pt = g.point(a.pt), g.point(b.pt), g.point(c.pt), g.point(d.pt)
	g.mesh.quad(a, b, c, d)
}
func lichV(pt point3, tint uint32, alpha float32) wakeVertex {
	return wakeVertex{pt, wakeColor(tint, alpha)}
}
func lichAxis(a float32) p.Vec2 { return p.Vec2{X: kingCos(a), Y: kingSin(a)} }
func lichOffset(center p.Vec2, angle, radius, y float32) point3 {
	return worldPosition(center.Add(lichAxis(angle).Mul(radius)), y)
}
func lichMix3(a, b point3, t float32) point3 { return rl.Vector3Lerp(a, b, t) }
func (g *lichSpellMesh) cameraAxes(at point3) (eye, right, up point3) {
	eye = rl.Vector3Normalize(rl.Vector3Subtract(g.camera.Position, at))
	right = rl.Vector3Normalize(rl.Vector3CrossProduct(v3(0, 1, 0), eye))
	if rl.Vector3LengthSqr(right) < .05 {
		right = v3(1, 0, 0)
	}
	up = rl.Vector3Normalize(rl.Vector3CrossProduct(eye, right))
	if rl.Vector3LengthSqr(up) < .05 {
		up = v3(0, 1, 0)
	}
	return
}

// Soft feathered magic core in world space; this is always attached to a
// staff, an actual projectile, a spell glyph or a piece of ice/bone. Never
// a screen overlay or a flat radius painted on the floor.
func (g *lichSpellMesh) glow(at point3, radius, height, alpha float32, tint uint32) {
	if radius <= 0 || alpha <= .002 {
		return
	}
	_, right, up := g.cameraAxes(at)
	core := lichV(at, tint, alpha)
	var rim [8]wakeVertex
	for i := range rim {
		a := float32(i) * math.Pi / 4
		off := rl.Vector3Add(rl.Vector3Scale(right, kingCos(a)*radius), rl.Vector3Scale(up, kingSin(a)*height))
		rim[i] = lichV(rl.Vector3Add(at, off), tint, 0)
	}
	for i := range rim {
		g.tri(core, rim[i], rim[(i+1)%len(rim)])
	}
}

// A narrow six-sided spectral shard gives the magic a bright physical
// core. It flies with the actual socket/beam, not across the whole screen.
func (g *lichSpellMesh) shard(at, axis point3, size, length, alpha float32, tint uint32) {
	if size <= 0 || alpha <= .003 {
		return
	}
	axis = rl.Vector3Normalize(axis)
	if rl.Vector3LengthSqr(axis) < .1 {
		axis = v3(0, 1, 0)
	}
	eye, _, _ := g.cameraAxes(at)
	side := rl.Vector3Normalize(rl.Vector3CrossProduct(axis, eye))
	if rl.Vector3LengthSqr(side) < .1 {
		side = v3(1, 0, 0)
	}
	up := rl.Vector3CrossProduct(axis, side)
	head := rl.Vector3Add(at, rl.Vector3Scale(axis, length*.48))
	tail := rl.Vector3Subtract(at, rl.Vector3Scale(axis, length*.65))
	a := rl.Vector3Add(at, rl.Vector3Scale(side, size))
	b := rl.Vector3Add(at, rl.Vector3Scale(up, size*.60))
	c := rl.Vector3Subtract(at, rl.Vector3Scale(side, size))
	d := rl.Vector3Subtract(at, rl.Vector3Scale(up, size*.60))
	ring := [4]point3{a, b, c, d}
	for i, q := range ring {
		j := ring[(i+1)%4]
		g.tri(lichV(head, lichFXWhite, alpha*.85), lichV(q, tint, alpha*.82), lichV(j, tint, alpha*.47))
		g.tri(lichV(tail, tint, alpha*.1), lichV(j, tint, alpha*.45), lichV(q, tint, alpha*.7))
	}
}

// A physical, camera-facing strand with a feathered rim. Each row emits
// two quads, so arbitrary staff wisps and soul tethers share one batched
// mesh with a small deterministic count. Distinct endpoints stay sharp.
func (g *lichSpellMesh) stroke(points []point3, width, alpha float32, tint uint32, taper bool) {
	if len(points) < 2 || width <= 0 || alpha <= .002 {
		return
	}
	var prev [3]wakeVertex
	for i, point := range points {
		u := float32(i) / float32(len(points)-1)
		tangent := rl.Vector3Normalize(rl.Vector3Subtract(points[min(i+1, len(points)-1)], points[max(i-1, 0)]))
		eye, _, _ := g.cameraAxes(point)
		side := rl.Vector3Normalize(rl.Vector3CrossProduct(tangent, eye))
		if rl.Vector3LengthSqr(side) < .1 {
			side = v3(0, 1, 0)
		}
		power, w := alpha, width
		if taper {
			shape := kingSin(math.Pi * u)
			power *= .16 + .84*shape
			w *= .34 + .66*shape
		}
		side = rl.Vector3Scale(side, w)
		row := [3]wakeVertex{lichV(rl.Vector3Subtract(point, side), tint, 0), lichV(point, tint, power), lichV(rl.Vector3Add(point, side), tint, 0)}
		if i > 0 {
			g.quad(prev[0], prev[1], row[1], row[0])
			g.quad(prev[1], prev[2], row[2], row[1])
		}
		prev = row
	}
}

// Curved helix with lagging tails, used by projected apparitions and
// ritual summons. There is deliberately no closed horizontal ring.
func (g *lichSpellMesh) helix(center p.Vec2, radius, height, time, alpha float32, tint uint32, hand int) {
	var path [10]point3
	for i := range path {
		u := float32(i) / float32(len(path)-1)
		a := float32(hand)*2.399963 + time + (u * 4.9)
		rad := radius * (.54 + .46*kingSin(math.Pi*u))
		path[i] = lichOffset(center, a, rad, .07+height*u)
	}
	g.stroke(path[:], .055+.033*radius, alpha, tint, true)
}

// A curled straight-line tether with small moving grains of light. For
// a siphon, reverse the grain flow so souls visibly travel from target
// to the staff. Wards use the same path language but a distinct palette.
func (g *lichSpellMesh) tether(a, b point3, time, alpha, width float32, tint uint32, reverse bool) {
	delta := rl.Vector3Subtract(b, a)
	distance := rl.Vector3Length(delta)
	if distance < .05 || alpha <= .001 {
		return
	}
	normal := rl.Vector3Normalize(delta)
	side := rl.Vector3Normalize(rl.Vector3CrossProduct(normal, v3(0, 1, 0)))
	if rl.Vector3LengthSqr(side) < .01 {
		side = v3(1, 0, 0)
	}
	curve := func(u, offset float32) point3 {
		w := kingSin(math.Pi * u)
		p := lichMix3(a, b, u)
		p = rl.Vector3Add(p, rl.Vector3Scale(side, w*(.12*kingSin(time*5+u*12+offset)+.055*offset)))
		p.Y += w * (.18 + .08*kingCos(time*3+u*8+offset))
		return p
	}
	var path [12]point3
	for i := range path {
		path[i] = curve(float32(i)/float32(len(path)-1), 0)
	}
	g.stroke(path[:], width, alpha*.78, tint, false)
	for i := range path {
		path[i] = curve(float32(i)/float32(len(path)-1), 2.15)
	}
	g.stroke(path[:], width*.44, alpha*.82, lichFXWhite, true)
	n := min(7, max(2, int(distance*1.2)))
	for i := 0; i < n; i++ {
		u := time*1.38 + float32(i)/float32(n)
		u -= float32(math.Floor(float64(u)))
		if reverse {
			u = 1 - u
		}
		q := curve(u, 0)
		d := min(float32(1), u+.025)
		dir := rl.Vector3Subtract(curve(d, 0), q)
		if reverse {
			dir = rl.Vector3Scale(dir, -1)
		}
		g.shard(q, dir, width*.44, width*2.35, alpha*.78, tint)
	}
}

// Short etched strokes comprise individual angular spell glyphs. They
// never join into an outer circle or fill the hit area with a color wash.
func (g *lichSpellMesh) floorStroke(a, b p.Vec2, width, y, alpha float32, tint uint32) {
	dir := b.Sub(a)
	if dir.Dot(dir) < .000001 {
		return
	}
	side := dir.Normalize().Perp().Mul(width)
	l0, r0 := worldPosition(a.Add(side), y), worldPosition(a.Sub(side), y)
	l1, r1 := worldPosition(b.Add(side), y), worldPosition(b.Sub(side), y)
	p0, p1 := worldPosition(a, y+.001), worldPosition(b, y+.001)
	g.quad(lichV(l0, tint, 0), lichV(p0, tint, alpha), lichV(p1, tint, alpha), lichV(l1, tint, 0))
	g.quad(lichV(p0, tint, alpha), lichV(r0, tint, 0), lichV(r1, tint, 0), lichV(p1, tint, alpha))
}
func (g *lichSpellMesh) glyph(center p.Vec2, size, angle, alpha float32, tint uint32, variant int) {
	forward, side := lichAxis(angle), lichAxis(angle).Perp()
	at := func(x, y float32) p.Vec2 { return center.Add(side.Mul(size * x)).Add(forward.Mul(size * y)) }
	// A fractured spine and angular offshoots are a language of their
	// own, not a copied font or an existing game asset.
	switch variant % 3 {
	case 0:
		g.floorStroke(at(-.32, -.76), at(0, .82), .028, .034, alpha, tint)
		g.floorStroke(at(-.60, -.18), at(.29, .30), .026, .034, alpha*.86, tint)
		g.floorStroke(at(0, .30), at(.52, .72), .022, .034, alpha*.66, tint)
	case 1:
		g.floorStroke(at(-.58, .44), at(0, -.52), .029, .034, alpha, tint)
		g.floorStroke(at(0, -.52), at(.58, .44), .029, .034, alpha, tint)
		g.floorStroke(at(-.47, -.15), at(.47, -.15), .023, .034, alpha*.73, tint)
	default:
		g.floorStroke(at(-.52, -.65), at(.40, .16), .026, .034, alpha, tint)
		g.floorStroke(at(.40, .16), at(-.12, .77), .026, .034, alpha, tint)
		g.floorStroke(at(-.62, .12), at(.23, .12), .024, .034, alpha*.7, tint)
	}
}

func lichActionTint(action p.LichAction) uint32 {
	switch action {
	case p.LichVolley:
		return lichFXWhite
	case p.LichCurse:
		return lichFXViolet
	case p.LichTeleport:
		return 0x9ca8e6
	case p.LichSummon, p.LichCrystals:
		return lichFXMint
	case p.LichDrain:
		return 0xb7a6eb
	case p.LichRaise:
		return 0xb9a7e8
	case p.LichPrisonCast:
		return lichFXBone
	case p.LichReap:
		return 0xe4c3f6
	case p.LichCollapse:
		return 0xaa8be3
	case p.LichGrasp:
		return 0xc3a3e6
	case p.LichThread:
		return 0xdb539b
	default:
		return lichFXTeal
	}
}

// A frozen soul dart has a sharp bright body and three torn comet tails.
// It uses the actual projectile's world position, velocity and height;
// the cosmetic wake is clamped to distance already traveled since spawn.
func (g *lichSpellMesh) bolt(q p.ProjectileState, time float32) {
	dir := q.Velocity.Normalize()
	if g.dungeon != nil && !g.dungeon.Lit(q.Position) {
		return
	}
	if dir.Dot(dir) < .95 {
		dir = p.Vec2{Y: 1}
	}
	h := q.Height
	if h <= 0 {
		h = 1.1
	}
	at := worldPosition(q.Position, h)
	axis := worldPosition(dir, 0)
	// Strong comet head: saturated turquoise sheath around a sharp
	// near-white solid dart. The sharp head stays at the true projectile;
	// only the feathered light may extend softly outside its collider.
	radius := max(float32(.18), q.Radius)
	lag := (config.LichVolleySpeed - q.Velocity.Length()) / 4
	hue := arrivalTint(0x45dcd4, 0xde78ff, lag)
	g.glow(at, radius*1.76, radius*1.48, .55, hue)
	g.shard(at, axis, radius*.89, radius*2.74, 1, lichFXWhite)
	travel := max(float32(0), q.Position.Sub(q.SpawnPosition).Dot(dir))
	reach := threatWakeLength(g.dungeon, q, min(1.48, q.Velocity.Length()*.10), travel)
	if reach <= .025 {
		return
	}
	// Two close, swept wings and a bright spine. The compact tail stays
	// behind the live dart and never begins before its real origin.
	// 192 vertices versus the old ~300 despite a much stronger profile.
	seed := float32(q.ID%317) * .61
	for n := 0; n < 2; n++ {
		var path [6]point3
		for i := range path {
			u := float32(i) / float32(len(path)-1)
			w := kingSin(math.Pi * u)
			bend := float32(0)
			if !motion.reduced {
				bend = .035 * kingSin(seed+u*5.2+time*8)
			}
			side := dir.Perp().Mul(w * (float32(2*n-1)*.085 + bend))
			p := q.Position.Sub(dir.Mul(reach * u)).Add(side)
			path[i] = worldPosition(p, h+w*.065*kingCos(seed+float32(n)*2.09+u*3.4))
		}
		tint := hue
		if n == 1 {
			tint = 0x9faaf5
		}
		g.stroke(path[:], .095, .85, tint, true)
	}
	spine := [3]point3{at, worldPosition(q.Position.Sub(dir.Mul(reach*.36)), h), worldPosition(q.Position.Sub(dir.Mul(reach*.72)), h)}
	g.stroke(spine[:], .055, .92, 0xcaffff, true)
}

// A pair of hands gathers a different kind of soul energy for each spell.
// The wisps converge towards the actual animated staff gem, not an
// independent approximation to where the mage's model ought to be.
func (g *lichSpellMesh) charge(staff, hand point3, progress, time float32, tint uint32, phase int) {
	wind := swingEase(progress)
	alpha := .40 + .44*wind
	if phase >= 3 {
		alpha = min(1, alpha+.045)
	}
	scale := .125 + .18*wind
	// A dense jewel of power at the real socket, with converging plasma
	// instead of the previous scattered dust. No idle/cast-wide ground
	// ring and no future impact marker.
	g.glow(staff, scale*1.33, scale*1.48, alpha*.80, tint)
	g.glow(staff, scale*.51, scale*.68, alpha*.82, lichFXWhite)
	g.glow(hand, scale*.94, scale*1.04, alpha*.66, tint)
	for i := 0; i < 2; i++ {
		var path [8]point3
		for j := range path {
			u := float32(j) / float32(len(path)-1)
			a := float32(i)*3.141593 + .34*kingSin(time*5.1+float32(i)) + u*1.9
			radius := (.52+.28*wind)*(1-u) + .040
			path[j] = rl.Vector3Add(staff, v3(kingCos(a)*radius, (.48*kingSin(a*1.7)-.16)*(1-u), kingSin(a)*radius))
		}
		g.stroke(path[:], .075, alpha*.88, tint, true)
	}
	if wind > .25 {
		mid := lichMix3(hand, staff, .5)
		mid.Y += .15 + .18*kingSin(time*6)
		path := [4]point3{hand, lichMix3(hand, mid, .66), mid, staff}
		g.stroke(path[:], .095*wind, alpha*.75, tint, true)
	}
}

// A rift is upright and torn on both sides, with rising ribbons that
// converge into a narrow seam at the actual teleport destination. No
// circle beneath either character or placeholder platform is used.
func (g *lichSpellMesh) teleportVeil(at p.Vec2, time, alpha float32, emerging bool) {
	if alpha <= .004 {
		return
	}
	radius := float32(.64)
	if emerging {
		radius = .82
	}
	for i := 0; i < 3; i++ {
		g.helix(at, radius, 2.72, time*4.8+float32(i)*.7, alpha*.91, lichFXViolet, i)
	}
	// A soft split in the air with bright edges instead of an opaque
	// rectangle. Its light diffuses while the hood rematerializes.
	center := worldPosition(at, 1.5)
	_, right, up := g.cameraAxes(center)
	for _, side := range [...]float32{-1, 1} {
		var path [10]point3
		for i := range path {
			u := float32(i) / 9
			edge := side * (.12 + .41*kingSin(math.Pi*u) + .09*kingSin(9*u+time))
			q := rl.Vector3Add(center, rl.Vector3Scale(right, edge))
			path[i] = rl.Vector3Add(q, rl.Vector3Scale(up, (u-.5)*2.76))
		}
		g.stroke(path[:], .125, alpha*.94, lichFXMint, true)
	}
	g.glow(center, .62, 1.35, alpha*.44, lichFXAmethyst)
	g.glow(center, .16, 1.20, alpha*.76, lichFXViolet)
}

func lichTargetSocket(s p.Snapshot, k *p.LichState, room p.RoomID) (point3, bool) {
	for _, h := range s.Players {
		if h.ID == k.TargetID && !h.Dead && (room == "" || h.RoomID == room) {
			return worldPosition(h.Position, 1.16), true
		}
	}
	return worldPosition(k.Target, 1.05), false
}

// The threads end at the actual launch points. They do not predict flight.
func (g *lichSpellMesh) chargeVolley(s p.Snapshot, boss p.EnemyState, staff point3, progress, time float32) {
	k := s.Lich
	cross := combat.LichCrossfire(k)
	rig := buildLichPose(boss, s)
	for i := range config.LichVolleyCount {
		lane := i - config.LichVolleyCount/2
		from := staff
		if cross && lane != 0 {
			index := 0
			if lane > 0 {
				index++
			}
			if k.Phase == 3 && (lane == 1 || lane == -1) {
				index += 2
			}
			m, strength := lichTabletPose(rig, time, index)
			from = lichMix3(staff, jointPoint(m, 0, .03, .075), strength)
		}
		origin, dir, speed := combat.LichVolleyRay(k, g.dungeon, boss.RoomID, i)
		to := worldPosition(origin, 1.38)
		hue := arrivalTint(lichFXMint, 0xf092ff, (config.LichVolleySpeed-speed)/4)
		if !cross {
			width := float32(lane) * .44 * (1 - swingEase((progress-.7)/.3))
			to = rl.Vector3Add(to, worldPosition(k.Direction.Perp().Mul(width), abs32(width)*.57))
		}
		var path [9]point3
		for j := range path {
			u := float32(j) / 8 * swingEase(progress/.55)
			q := lichMix3(from, to, u)
			q.Y += kingSin(math.Pi*u) * (.29 + .13*kingSin(time*6+float32(i)))
			path[j] = q
		}
		head := path[len(path)-1]
		g.stroke(path[:], .076, .69*progress, hue, true)
		g.shard(head, worldPosition(dir, 0), .075+.09*progress, .21+.52*progress, .55+.45*progress, hue)
		g.glow(head, .26, .30, .68*progress, hue)
	}
}

func (g *lichSpellMesh) casts(s p.Snapshot, boss p.EnemyState, now float64) {
	k := s.Lich
	staff, hand, core := lichCastSockets(s, boss)
	time := float32(now / p.TickRate)
	// The native rig owns the quiet idle/hover. Only real spell casts
	// add localized magic; purposeful strafe/feints have no sparks.
	if k.Action != p.LichIdle && k.Action != p.LichRecover && k.Action != p.LichGlide && now >= float64(k.Start) && now < float64(k.End) {
		t := lichFraction(now, k.Start, k.End)
		tint := lichActionTint(k.Action)
		if k.Action != p.LichGrasp && k.Action != p.LichThread {
			g.charge(staff, hand, t, time, tint, k.Phase)
		}
		switch k.Action {
		case p.LichVolley:
			g.chargeVolley(s, boss, staff, t, time)
		case p.LichTeleport:
			g.teleportVeil(k.Origin, time, .30+.50*t, false)
			g.teleportVeil(k.Target, time+.7, .15+.64*t, true)
		case p.LichDrain:
			if target, ok := lichTargetSocket(s, k, boss.RoomID); ok {
				g.tether(staff, target, time, .73+.26*t, .17, 0xb488f3, true)
				g.glow(target, .38, .44, .36+.30*t, 0xc0adf3)
				g.glow(core, .44, .59, .32+.33*t, lichFXViolet)
			}
		case p.LichReap:
			g.glow(core, .54, .82, .31+.56*t, 0xe9a4f6)
		case p.LichCollapse:
			g.glow(worldPosition(boss.Position, .52), .68, .68, .32+.51*t, lichFXAmethyst)
		}
	} else if k.Action == p.LichRecover && k.Contact != 0 && now >= float64(k.Contact) {
		age := float32(now - float64(k.Contact))
		echo := float32(1) - swingEase(age/config.LichCastEcho)
		if age < config.LichCastEcho && echo > 0 && k.LastAction != p.LichGrasp && k.LastAction != p.LichThread && k.LastAction != p.LichGlide {
			tint := lichActionTint(k.LastAction)
			g.glow(staff, .17+.09*(1-echo), .18+.09*(1-echo), echo*.48, tint)
			switch k.LastAction {
			case p.LichTeleport:
				g.teleportVeil(k.Origin, time, echo*.70, false)
				g.teleportVeil(k.Target, time+.8, echo*.74, true)
			case p.LichDrain:
				if age < 7 {
					if target, ok := lichTargetSocket(s, k, boss.RoomID); ok {
						g.tether(staff, target, time, .66*(1-age/7), .060, 0xb7a0ed, true)
					}
				}
			case p.LichVolley:
				if age < 4 {
					for _, q := range s.Projectiles {
						if q.Kind != p.LichBolt || q.OwnerID != boss.ID || q.Life < 2.1 {
							continue
						}
						height := q.Height
						if height <= 0 {
							height = 1.38
						}
						origin := worldPosition(q.SpawnPosition, height)
						g.glow(origin, .28, .34, .78*(1-age/4), lichFXWhite)
					}
				}
				for i := 0; i < 5; i++ {
					d := lichAxis(float32(i)*1.256637 + time)
					at := rl.Vector3Add(staff, worldPosition(d.Mul(.12+age*.018), age*.014))
					g.shard(at, worldPosition(d, 0), .075*echo, .31, .75*echo, lichFXWhite)
				}
			}
		}
	}
	// Active crystals visibly channel the ward into the lich's chest;
	// removing either actual entity immediately removes its own beam.
	// The entire ward disappears when the authoritative Immune flag does.
	for _, e := range s.Enemies {
		if e.Dead || e.RoomID != boss.RoomID {
			continue
		}
		switch e.Kind {
		case p.LichCrystal:
			at := worldPosition(e.Position, .90+.07*kingSin(time*3.1+float32(e.ID%7)))
			g.glow(at, .35, .40, .48+.065*kingSin(time*7+float32(e.ID%71)), lichFXMint)
			if k.Immune {
				g.tether(at, core, time+float32(e.ID%29)*.07, .88, .093, lichFXTeal, false)
			}
		case p.LichPrison:
			g.glow(worldPosition(e.Position, .78), .22, .31, .32, lichFXBone)
			// Only a few upward spectral seams inside the solid bone cage;
			// the physical bars (and their HP) belong to the actor renderer.
			center := e.SwarmPoint
			if center.Distance(e.Position) < .1 {
				center = e.Aim
			}
			for i := 0; i < 3; i++ {
				a := float32(i)*2.094 + time*.55 + float32(e.ID%37)
				at := lichOffset(center, a, 1.25, 1.02+.27*kingSin(time*4+float32(i)))
				g.shard(at, v3(0, 1, 0), .038, .20, .52, lichFXBone)
			}
		}
	}
	if k.Immune {
		g.glow(core, .32, .38, .38, lichFXMint)
	}
	g.wardClericHeals(s, boss, core, now)
	g.graspHands(k, now)
	g.soulThread(s, boss, core, now)
}

// World-facing dispatch, all lifecycles from the synchronized snapshot.
// No spells persist after the boss dies or a cast is cancelled; the only
// independent survivors are explicitly authoritative zones/projectiles.
func (r *Renderer) drawLichEffects(s p.Snapshot) {
	r.drawLichThresholdMist(s)
	if r.drawLichArrival(s) || s.Lich != nil && s.Lich.Action == p.LichIntro {
		return
	}
	var boss p.EnemyState
	alive := false
	if s.Lich != nil {
		for _, e := range s.Enemies {
			if e.ID == s.Lich.ID && e.Kind == p.Lich && !e.Dead {
				boss = e
				alive = true
				break
			}
		}
	}
	hasBolts := false
	for _, q := range s.Projectiles {
		if q.Kind == p.LichBolt {
			hasBolts = true
			break
		}
	}
	if !alive && !hasBolts {
		return
	}
	now := lichNow(s)
	bounds := r.dungeon
	if !alive {
		bounds = nil
	}
	g := newLichSpellMesh(&r.kingWake, r.camera, bounds, boss.RoomID, boss.Position, true)
	g.dungeon = r.dungeon // retained live bolts still respect real walls after a boss dies
	g.scene, g.mode = r.stylized, r.mode
	for _, q := range s.Projectiles {
		if q.Kind == p.LichBolt {
			g.bolt(q, float32(now/p.TickRate))
		}
	}
	if alive {
		g.lichSoulFire(buildLichPose(boss, s), float32(now/p.TickRate))
		r.drawLichCollapseStone(&g, s, now)
		for _, z := range s.Lich.Zones {
			g.zone(z, now, s.Lich.PrisonLock)
		}
		g.casts(s, boss, now)
	}
	g.flush()
}
