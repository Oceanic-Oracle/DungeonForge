package render

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// All three stages share one authoritative encounter clock.  None of
// these presentation constants changes targetability, damage or stun.
const (
	lichArrivalForm     = float32(.43)
	lichArrivalGathered = float32(.625)
	lichArrivalBurst    = float32(.76)
	lichArrivalSphereY  = float32(1.74)
	lichArrivalSphereR  = float32(1.38)
)

// The effect uses the same server ticks as the invisible/targetable body.
// A late join or reconnect immediately gets the correct stage; no local
// particle queue, wall-clock timer, replay or duplicate entrance.
func lichArrivalOpacity(s p.Snapshot) float32 {
	k := s.Lich
	if k == nil || k.IntroEnd <= k.IntroStart {
		return 1
	}
	u := lichFraction(lichTime(s), k.IntroStart, k.IntroEnd)
	return easeKing((u - lichArrivalBurst) / .028)
}

type arrivalRoom struct {
	room   *dungeon.Room
	origin p.Vec2
	phase  float32
}

// Never inspect hidden boss placements. The server only discloses a room's
// Boss after it is discovered. Pending discovered rooms can carry a quiet
// idle haze, and the actual Lich intro uses its real stationary anchor.
func lichArrivalRoom(d *dungeon.Dungeon, s p.Snapshot) (arrivalRoom, bool) {
	if d == nil || s.Defeat || s.Victory {
		return arrivalRoom{}, false
	}
	now := lichNow(s)
	if k := s.Lich; k != nil {
		if k.IntroEnd <= k.IntroStart || now >= float64(k.IntroEnd) {
			return arrivalRoom{}, false
		}
		for _, e := range s.Enemies {
			if e.ID != k.ID || e.Kind != p.Lich || e.Dead {
				continue
			}
			if room := d.Room(e.RoomID); room != nil && room.Visited {
				return arrivalRoom{room: room, origin: e.Position, phase: lichFraction(now, k.IntroStart, k.IntroEnd)}, true
			}
		}
		return arrivalRoom{}, false
	}
	for _, state := range s.Rooms {
		if !state.Visited || state.Boss != p.Lich || state.State == dungeon.RoomCleared {
			continue
		}
		if room := d.Room(state.ID); room != nil && room.Visited {
			return arrivalRoom{room: room, origin: room.Bounds.Center()}, true
		}
	}
	return arrivalRoom{}, false
}

func arrivalHash(n uint32) float32 {
	n ^= n >> 16
	n *= 0x7feb352d
	n ^= n >> 15
	n *= 0x846ca68b
	n ^= n >> 16
	return float32(n&0xffffff) / float32(0xffffff)
}
func arrivalRoomSeed(id p.RoomID) uint32 {
	var h uint32 = 2166136261
	for _, c := range []byte(id) {
		h = (h ^ uint32(c)) * 16777619
	}
	return h
}

// A coherent 3D smoke filament, distributed through a stratified room
// tile. The same particles curve inward and arrive at the compact orb;
// no flat radial puddles appear or disappear underneath the actors.
type arrivalSmoke struct {
	center         point3
	width, opacity float32
}

func arrivalTint(a, b uint32, t float32) uint32 {
	t = max(0, min(1, t))
	ch := func(shift uint) uint32 { return uint32(mixKing(float32((a>>shift)&255), float32((b>>shift)&255), t)) }
	return ch(16)<<16 | ch(8)<<8 | ch(0)
}

func arrivalCurrent(bounds dungeon.Rect, origin p.Vec2, nx, ny, i int, seed uint32, time, u, v float32) arrivalSmoke {
	sid := seed + uint32(i)*7919 + 71
	h := func(q uint32) float32 { return arrivalHash(sid + q*2777) }
	w, l := bounds.Max.X-bounds.Min.X, bounds.Max.Y-bounds.Min.Y
	x, z := i%nx, i/nx
	center := p.Vec2{X: bounds.Min.X + w*(float32(x)+.15+.70*h(1))/float32(nx), Y: bounds.Min.Y + l*(float32(z)+.15+.70*h(2))/float32(ny)}
	// Long, twisting continuous ribbons rather than individual blotches.
	// Adjacent filaments drift at different heights and curl into eddies.
	a := h(3)*2*math.Pi + .34*kingSin(time*.7+h(4)*6.28)
	dir := lichAxis(a)
	side := p.Vec2{X: -dir.Y, Y: dir.X}
	length := 3.5 + 3.1*h(5)
	curl := .72*kingSin(v*5.7+h(6)*6.28+time*.84) + .34*kingSin(v*11.2-time*.57+h(7)*6.28)
	base := center.Add(dir.Mul((v-.5)*length + .43*kingSin(time*.61+h(8)*6.28))).Add(side.Mul(curl))
	base.X = max(bounds.Min.X+.12, min(bounds.Max.X-.12, base.X))
	base.Y = max(bounds.Min.Y+.12, min(bounds.Max.Y-.12, base.Y))
	// There is a quiet interval to see the haze, then a continuous
	// tightening helix toward a real stationary spawn. By 0.625 the
	// room is clear, and all that energy is compact within the sphere.
	start := .09 + .085*h(9)
	collect := easeKing((u - start) / (lichArrivalGathered - start))
	rel := base.Sub(origin)
	turn := 1.52 * collect * (.75 + .5*h(10))
	cs, sn := kingCos(turn), kingSin(turn)
	rel = p.Vec2{X: rel.X*cs - rel.Y*sn, Y: rel.X*sn + rel.Y*cs}.Mul(1 - collect)
	// Stretch each wisp along the inward spiral while the mist is
	// being pulled, then compact again at the actual orb.
	if rel.Length() > .2 {
		along := rel.Normalize()
		across := p.Vec2{X: -along.Y, Y: along.X}
		pull := 2.5 * kingSin(math.Pi*collect) * (v - .5)
		rel = rel.Add(along.Mul(pull)).Add(across.Mul(-.48 * pull))
	}
	shell := h(11)*2*math.Pi + v*1.7 + time*.53
	rad := .45 + .50*h(12)
	pos := origin.Add(rel).Add(lichAxis(shell).Mul(rad * collect))
	pos.X = max(bounds.Min.X+.1, min(bounds.Max.X-.1, pos.X))
	pos.Y = max(bounds.Min.Y+.1, min(bounds.Max.Y-.1, pos.Y))
	y0 := .47 + 1.00*h(13) + .29*kingSin(v*6.5+time*.92+h(14)*6.28)
	y1 := lichArrivalSphereY + .64*kingSin(shell+h(15)*6.28)
	// Thick soft waft, thin twisting tips and stratified vertical shape.
	taper := float32(math.Pow(float64(max(0, kingSin(math.Pi*v))), .66))
	detail := .77 + .23*kingSin(v*16+h(16)*6.28+time*.93)
	width := mixKing(.88+.72*h(17), .16+.16*h(18), collect) * (.24 + .76*taper) * detail
	opacity := (.29 + .14*h(19)) * taper * (.81 + .19*kingSin(v*13+h(20)*6.28-time*.8))
	opacity *= 1 - easeKing((u-.505)/(lichArrivalGathered-.505))
	return arrivalSmoke{worldPosition(pos, max(.18, mixKing(y0, y1, collect))), width, opacity}
}

// Follow the continuous winding current with many *overlapping* soft
// anisotropic lobes. This gives it a cloudy segmented volume without
// folding broad strips through themselves at a bend (which produced
// visible triangular seams). Each lobe has fully transparent edges.
func (g *lichSpellMesh) arrivalRibbon(path []arrivalSmoke, seed uint32, time float32, tint uint32) {
	if len(path) < 2 {
		return
	}
	for i, m := range path {
		if m.opacity < .003 || i == 0 || i == len(path)-1 {
			continue
		}
		v := float32(i) / float32(len(path)-1)
		before, after := path[i-1].center, path[i+1].center
		delta := rl.Vector3Subtract(after, before)
		eye, right, up := g.cameraAxes(m.center)
		tangent := rl.Vector3Subtract(delta, rl.Vector3Scale(eye, rl.Vector3DotProduct(eye, delta)))
		if rl.Vector3LengthSqr(tangent) < .025 {
			tangent = right
		}
		tangent = rl.Vector3Normalize(tangent)
		side := rl.Vector3Normalize(rl.Vector3CrossProduct(tangent, eye))
		if rl.Vector3LengthSqr(side) < .01 {
			side = up
		}
		// Overlap along the path regardless of local speed/curvature;
		// the cross section gently widens and constricts like a plume.
		along := max(m.width*.85, .47*rl.Vector3Length(delta)+.27*m.width)
		cross := m.width * .79
		tone := arrivalTint(0x8250b9, tint, .67+.33*kingSin(v*8.6+time*1.4+float32(seed%61)))
		power := m.opacity * .65
		core := lichV(m.center, tone, power)
		var rim [12]wakeVertex
		for j := range rim {
			a := float32(j) * 2 * math.Pi / 12
			lobe := .91 + .13*kingSin(a*3+v*13+float32(seed%29)+time*1.22)
			off := rl.Vector3Add(rl.Vector3Scale(tangent, along*lobe*kingCos(a)), rl.Vector3Scale(side, cross*lobe*kingSin(a)))
			rim[j] = lichV(rl.Vector3Add(m.center, off), tone, 0)
		}
		for j := range rim {
			g.tri(core, rim[j], rim[(j+1)%len(rim)])
		}
	}
}

func arrivalSphereRadius(u float32) float32 {
	grow := easeKing((u - lichArrivalForm) / (lichArrivalGathered - lichArrivalForm))
	// Draw the shell in sharply just before it breaks.
	swell := 1 + .15*easeKing((u-.56)/.12) - .21*easeKing((u-.70)/(lichArrivalBurst-.70))
	return lichArrivalSphereR * mixKing(.20, 1, grow) * swell
}
func arrivalSphereOpacity(u float32) float32 {
	if u >= lichArrivalBurst {
		return 1 - easeKing((u-lichArrivalBurst)/.035)
	}
	return easeKing((u - lichArrivalForm) / (lichArrivalGathered - lichArrivalForm))
}

// A real sphere surface in world space, sampled over its visible
// hemisphere. Procedural turbulent color and rim lighting give dense
// internal smoke a three-dimensional volume and an unmistakably round
// silhouette; the transparent outside feather is not a floor ring.
func (g *lichSpellMesh) arrivalSphere(anchor p.Vec2, u, time float32) {
	opacity := arrivalSphereOpacity(u)
	if opacity < .003 {
		return
	}
	center := worldPosition(anchor, lichArrivalSphereY)
	radius := arrivalSphereRadius(u)
	eye, right, up := g.cameraAxes(center)
	if u >= lichArrivalBurst {
		radius *= 1 + .22*easeKing((u-lichArrivalBurst)/.035)
	}
	const slices = 40
	const rings = 15
	var prev [slices + 1]wakeVertex
	// Far halo behind the solid face: low contrast, visibly levitating.
	g.glow(center, radius*1.29, radius*1.29, .21*opacity, 0x9356e2)
	lamp := rl.Vector3Normalize(v3(-.6, .9, -.35))
	point := func(theta, a float32) wakeVertex {
		radial := rl.Vector3Add(rl.Vector3Scale(right, kingCos(a)), rl.Vector3Scale(up, kingSin(a)))
		n := rl.Vector3Add(rl.Vector3Scale(eye, kingCos(theta)), rl.Vector3Scale(radial, kingSin(theta)))
		pt := rl.Vector3Add(center, rl.Vector3Scale(n, radius))
		// Smooth advected turbulence in the 3D normal; it rotates
		// through the volume instead of drawing equatorial neon bands.
		spin := time * 1.66
		x := n.X*kingCos(spin) - n.Z*kingSin(spin)
		z := n.X*kingSin(spin) + n.Z*kingCos(spin)
		y := n.Y
		warp := kingSin(6*x+4*y+2*z+time*1.1) + .46*kingSin(12*z-5*x+8*y-time*.8)
		noise := .5 + .25*kingSin(12*x-7*y+5*z+2.7*warp) + .15*kingSin(21*y+13*z+3.4*warp) + .10*kingSin(29*x-17*z+warp)
		light := max(0, rl.Vector3DotProduct(n, lamp))
		rim := float32(math.Pow(float64(max(0, 1-kingCos(theta))), 1.8))
		col := arrivalTint(0x281140, 0x9c53d8, min(1, noise*.88+.20*light))
		veins := max(0, noise-.53) * 1.58
		col = arrivalTint(col, 0xe5b7ff, min(.85, veins+.42*rim+.18*light))
		fade := opacity * (.91 + .09*light) * (1 - .20*rim)
		return lichV(pt, col, fade)
	}
	for j := 0; j <= rings; j++ {
		theta := float32(j) / rings * math.Pi * .5
		var row [slices + 1]wakeVertex
		for i := range row {
			row[i] = point(theta, float32(i)*2*math.Pi/slices)
		}
		if j > 0 {
			for i := 0; i < slices; i++ {
				g.quad(prev[i], prev[i+1], row[i+1], row[i])
			}
		}
		prev = row
	}
	// Feather the contour outward through a thin, uneven vapor mantle.
	for i := 0; i < slices; i++ {
		rim := func(k int) wakeVertex {
			a := float32(k) * 2 * math.Pi / slices
			radial := rl.Vector3Add(rl.Vector3Scale(right, kingCos(a)), rl.Vector3Scale(up, kingSin(a)))
			width := 1.09 + .045*kingSin(a*7-time*3) + .033*kingSin(a*11+time*2)
			return lichV(rl.Vector3Add(center, rl.Vector3Scale(radial, radius*width)), 0xb17ae0, 0)
		}
		g.quad(prev[i], prev[i+1], rim(i+1), rim(i))
	}
}

// Each released streamer has a deterministic 3D path, starting on the
// sphere's edge and moving quickly outward before losing momentum and
// dissolving. This is purely visual: no entity, hit, area or shockwave.
func arrivalBurstCurrent(anchor p.Vec2, i int, seed uint32, time, b, v float32) arrivalSmoke {
	sid := seed + uint32(i)*9811 + 137
	h := func(q uint32) float32 { return arrivalHash(sid + q*2777) }
	a := float32(i)*2.399963 + .55*h(1)
	// The stream's tail begins a little behind its head; unlike a
	// circular expanding ring, heights and travel distances vary.
	progress := max(0, b-(1-v)*(.22+.17*h(2)))
	flight := 1 - float32(math.Pow(float64(1-progress), 2.15))
	angle := a + (.32+.39*h(3))*flight + .20*kingSin(v*8+h(4)*6.28)*flight
	start := lichArrivalSphereR * (.60 + .49*h(5))
	dist := start + (4.5+4.0*h(6))*flight
	y0 := lichArrivalSphereY + (.91*h(7) - .45)
	y := max(.20, y0+(.35+1.6*h(8))*kingSin(flight*2.25)-.9*flight*flight+.29*kingSin(v*8+time*3+h(9)*6.28)*flight)
	pos := anchor.Add(lichAxis(angle).Mul(dist))
	taper := float32(math.Pow(float64(max(0, kingSin(math.Pi*v))), .5))
	alpha := (.26 + .26*h(10)) * (.15 + .85*taper) * easeKing(b/.055) * (1 - easeKing((b-.24)/.76))
	width := (.21 + .28*h(11) + (.43+.28*h(12))*flight) * (.24 + .76*taper)
	return arrivalSmoke{worldPosition(pos, y), width, alpha}
}

func (g *lichSpellMesh) arrivalBurst(anchor p.Vec2, seed uint32, time, u float32) {
	b := (u - lichArrivalBurst) / (1 - lichArrivalBurst)
	if b <= 0 || b >= 1 {
		return
	}
	// A compact bright light released from the sphere hides the split,
	// then broad torn smoke curls fly outward at varied elevations.
	flash := easeKing(b/.035) * (1 - easeKing((b-.10)/.32))
	g.glow(worldPosition(anchor, lichArrivalSphereY), 1.35+2.2*b, 1.35+1.65*b, .88*flash, 0xebd2ff)
	g.glow(worldPosition(anchor, lichArrivalSphereY), 2.2+3.2*b, 2.1+2.3*b, .35*flash, 0xaa64ef)
	for i := 0; i < 32; i++ {
		var path [12]arrivalSmoke
		for j := range path {
			path[j] = arrivalBurstCurrent(anchor, i, seed, time, b, float32(j)/float32(len(path)-1))
		}
		tint := arrivalTint(0x9963d1, 0xd3a4ff, arrivalHash(seed+uint32(i)*113))
		g.arrivalRibbon(path[:], seed+uint32(i)*137, time, tint)
	}
	// Sparse hot purple grains run through the turbulent stream heads.
	// They're flecks of dissolving haze, not gameplay projectiles.
	for i := 0; i < 16; i++ {
		m := arrivalBurstCurrent(anchor, i*2, seed, time, b, .83)
		g.glow(m.center, .16+.15*b, .18+.12*b, min(.58, m.opacity*1.8), 0xe6b8ff)
	}
}

func (g *lichSpellMesh) arrivalMist(room arrivalRoom, now float64) {
	bounds, anchor, u := room.room.Bounds, room.origin, room.phase
	w, h := bounds.Max.X-bounds.Min.X, bounds.Max.Y-bounds.Min.Y
	nx, ny := max(4, min(8, int(math.Ceil(float64(w/3.8))))), max(4, min(8, int(math.Ceil(float64(h/3.8)))))
	time := float32(now / p.TickRate)
	seed := arrivalRoomSeed(room.room.ID)
	if u < lichArrivalGathered {
		for i := 0; i < nx*ny; i++ {
			var path [13]arrivalSmoke
			for j := range path {
				path[j] = arrivalCurrent(bounds, anchor, nx, ny, i, seed, time, u, float32(j)/float32(len(path)-1))
			}
			tint := arrivalTint(0x8c4ac4, 0xc394ee, arrivalHash(seed+uint32(i)*2777))
			g.arrivalRibbon(path[:], seed+uint32(i)*7919, time, tint)
		}
	}
	if u >= lichArrivalForm && u < lichArrivalBurst+.035 {
		g.arrivalSphere(anchor, u, time)
	}
	if u >= lichArrivalBurst {
		g.arrivalBurst(anchor, seed, time, u)
	}
}

func (r *Renderer) drawLichArrival(s p.Snapshot) bool {
	room, ok := lichArrivalRoom(r.dungeon, s)
	if !ok {
		return false
	}
	g := newLichSpellMesh(&r.kingWake, r.camera, r.dungeon, room.room.ID, room.origin, true)
	now := lichNow(s)
	if r.lichArrival.shader.ID != 0 {
		time := float32(now / p.TickRate)
		r.lichArrival.draw(&g, room, time)
		g.arrivalSparks(room, time)
		g.arrivalSpirits(room, time)
		g.arrivalFragments(room, time)
		g.arrivalSoulPillars(room, time)
	} else {
		g.arrivalMist(room, now)
	}
	g.flush()
	return true
}
