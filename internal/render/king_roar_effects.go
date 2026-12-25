package render

import (
	"math"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// The transformation is a physical, room-wide scream. The airborne
// pressure waves begin at the exact authoritative stun contact and end
// with that same stun. No pre-cast radius, permanent circle or rectangle
// is painted on the floor. All geometry goes through the retained wake
// mesh, and is recreated analytically from the buffered encounter clock.
const roarPulseGap = 13
const roarPulseLife = 32
const roarSectors = 48

type kingRoarFrame struct {
	root                    p.Vec2
	mouth                   point3
	bounds                  dungeon.Rect
	bounded                 bool
	age, fade, height, seed float32
}

func kingRoarEffectFrame(s p.Snapshot, e p.EnemyState, d *dungeon.Dungeon) (kingRoarFrame, bool) {
	if s.King == nil || e.Dead || s.King.ID != e.ID {
		return kingRoarFrame{}, false
	}
	s = morgraveClock(s)
	k := s.King
	if k.Phase != 2 || k.Action != p.Recover || k.LastAction != p.Roar || k.Contact == 0 || s.Tick < k.Contact {
		return kingRoarFrame{}, false
	}
	age := float32(s.Tick-k.Contact) + s.FrameOffset*p.TickRate
	if age < 0 || age >= config.KingStun {
		return kingRoarFrame{}, false
	}
	yaw := float32(math.Atan2(float64(k.Direction.X), float64(k.Direction.Y)))
	root := modelTransform(worldPosition(e.Position, 0), v3(morgraveScale, morgraveScale, morgraveScale), yaw)
	mouth := rl.Vector3Transform(kingRoarMouthModel(s), root)
	f := kingRoarFrame{root: e.Position, mouth: mouth, age: age, fade: swingEase((config.KingStun - age) / 8), height: mouth.Y, seed: float32(k.Contact%127) * .2718}
	if d != nil {
		id := e.RoomID
		if id == "" {
			id = d.FindRoom(e.Position)
		}
		if room := d.Room(id); room != nil {
			f.bounds, f.bounded = room.Bounds, true
		}
	}
	return f, true
}

// Sound pressure propagates around props, matching the actual whole-room
// status, but dies at the chamber walls. Furniture and actors still depth
// test in front of this air geometry. Rays never spill into a corridor.
func (f kingRoarFrame) wallLimit(dir p.Vec2) float32 {
	const far = float32(40)
	if !f.bounded {
		return far
	}
	distance := far
	if dir.X > .00001 {
		distance = min(distance, (f.bounds.Max.X-f.root.X)/dir.X)
	} else if dir.X < -.00001 {
		distance = min(distance, (f.bounds.Min.X-f.root.X)/dir.X)
	}
	if dir.Y > .00001 {
		distance = min(distance, (f.bounds.Max.Y-f.root.Y)/dir.Y)
	} else if dir.Y < -.00001 {
		distance = min(distance, (f.bounds.Min.Y-f.root.Y)/dir.Y)
	}
	return max(0, distance-.075)
}
func (f kingRoarFrame) fromRoot(dir p.Vec2, r, h float32) point3 {
	return worldPosition(f.root.Add(dir.Mul(min(f.wallLimit(dir), max(0, r)))), h)
}
func (f kingRoarFrame) clipPoint(q point3) point3 {
	if f.bounded {
		q.X = max(f.bounds.Min.X+.065, min(f.bounds.Max.X-.065, q.X))
		q.Z = max(f.bounds.Min.Y+.065, min(f.bounds.Max.Y-.065, q.Z))
	}
	q.Y = max(.23, q.Y)
	return q
}

// A torn cylindrical wall of compressed air bends backwards into the
// wake. Only the raised ridge is bright; the tapered top and bottom fade
// to zero alpha. Small independent waves of height and radius give it the
// sensation of an outward-moving, roaring pressure front rather than a
// perfectly drawn range ring. Its first pulse is stronger than the later
// resonance pulses, but the sound continues throughout the hold.
func (b *kingWakeFX) roarPulse(f kingRoarFrame, pulse int, pulseAge float32) {
	if pulseAge < 0 || pulseAge >= roarPulseLife {
		return
	}
	r := .56 + .51*pulseAge
	strength := float32(.56)
	if pulse == 0 {
		strength = .80
	}
	strength *= swingEase((pulseAge+1.4)/2.3) * (1 - swingEase((pulseAge-16)/(roarPulseLife-16))) * f.fade
	phase := f.seed + float32(pulse)*2.12
	var prev [3]wakeVertex
	for i := 0; i <= roarSectors; i++ {
		a := float32(i) * 2 * math.Pi / roarSectors
		dir := p.Vec2{X: kingCos(a), Y: kingSin(a)}
		wave := (.075 + r*.032) * (kingSin(3*a+phase) + .61*kingSin(7*a-phase*.66) + .24*kingSin(13*a+phase*.31))
		rad := r + wave
		crest := max(float32(.73), f.height-.093*pulseAge) + .17*kingSin(5*a+phase) + .12*kingSin(9*a-phase)
		thick := min(float32(.66), .25+.026*pulseAge) * (.78 + .22*kingSin(4*a+phase))
		wall := f.wallLimit(dir)
		// The entire crest disappears as soon as it reaches the actual
		// wall; absence of a front never leaves a stationary wall marker.
		fadeWall := swingEase((wall - rad) / .72)
		// Arc gaps shift between successive pulses. The bright parts are
		// noisy crescent lobes, not a closed soap-bubble perimeter.
		lobes := .49 + .34*kingSin(4*a+phase) + .21*kingSin(9*a-phase*.91)
		gaps := .50 + .50*kingSin(6*a+phase*1.1)
		torn := swingEase((lobes-.17)/.54) * swingEase((gaps-.14)/.55)
		alpha := strength * fadeWall * torn
		// Airborne, bowed cross section: radial curvature exposes its
		// vertical thickness even from the game’s high angled camera.
		bottom := f.fromRoot(dir, rad-.28-.11*kingSin(a*3+phase), max(.31, crest-thick*.76))
		center := f.fromRoot(dir, rad, crest)
		top := f.fromRoot(dir, rad-.40-.16*kingSin(4*a-phase), crest+thick)
		rim := wakeColor(0x66bde7, 0)
		core := wakeColor(0xc9f0ff, alpha)
		if pulse == 0 {
			core = wakeColor(0xe5f8ff, alpha)
		}
		row := [3]wakeVertex{{bottom, rim}, {center, core}, {top, rim}}
		if i > 0 && (row[1].color.A > 0 || prev[1].color.A > 0) {
			b.quad(prev[0], prev[1], row[1], row[0])
			b.quad(prev[1], prev[2], row[2], row[1])
		}
		prev = row
	}
}

// Icy breath keeps erupting while the body holds the scream. A tiny set
// of moving, feathered vapor curls is recomputed by emission time. This
// continues visibly at the centre even as a distant pressure front dies.
func (b *kingWakeFX) roarVapor(f kingRoarFrame, camera rl.Camera3D) {
	eye := rl.Vector3Normalize(rl.Vector3Subtract(camera.Position, worldPosition(f.root, 1.3)))
	right := rl.Vector3Normalize(rl.Vector3CrossProduct(v3(0, 1, 0), eye))
	if rl.Vector3LengthSqr(right) < .1 {
		right = v3(1, 0, 0)
	}
	up := rl.Vector3Normalize(rl.Vector3CrossProduct(eye, right))
	// Nine staggered analytic curls, each born at the screaming torso.
	// Their origins and velocities vary; none are a rotating circle.
	for i := 0; i < 9; i++ {
		shift := float32(i) * 1.8
		phase := f.age - shift*.60
		if phase < 0 {
			continue
		}
		cycle := float32(math.Floor(float64(phase / 18)))
		t := phase - cycle*18
		u := t / 18
		a := float32(i)*2.399963 + cycle*1.29 + f.seed
		dir := p.Vec2{X: kingCos(a), Y: kingSin(a)}
		radius := .27 + 2.55*u
		limit := f.wallLimit(dir)
		if radius > limit-.30 {
			continue
		}
		strength := .50 * swingEase((t+1.2)/3) * (1 - swingEase((t-5)/13)) * f.fade
		center := f.fromRoot(dir, radius, f.height-.23+.24*u+.18*kingSin(a+u*5))
		center.X += (f.mouth.X - f.root.X) * (1 - u)
		center.Z += (f.mouth.Z - f.root.Y) * (1 - u)
		center = f.clipPoint(center)
		core := wakeVertex{center, wakeColor(0xc2ecfa, strength)}
		rim := [6]wakeVertex{}
		for j := range rim {
			theta := float32(j)*math.Pi/3 + u*.36 + float32(i)*.45
			size := .19 + .32*u
			dx := kingCos(theta) * size * (1 + .18*kingSin(float32(i+j)*2.12))
			dy := kingSin(theta) * size * .67
			offset := rl.Vector3Add(rl.Vector3Scale(right, dx), rl.Vector3Scale(up, dy))
			rim[j] = wakeVertex{f.clipPoint(rl.Vector3Add(center, offset)), wakeColor(0x76afd0, 0)}
		}
		for j := range rim {
			b.tri(core, rim[j], rim[(j+1)%6])
		}
	}
}

// Torn streaks of air shoot radially out of the shivering helmet and
// arc upwards through the pressure waves. They are much shorter than
// the radius of the shock front and continuously move, never a set of
// painted spokes. Their cold cores fade toward each end and both sides.
func (b *kingWakeFX) roarStreaks(f kingRoarFrame, camera rl.Camera3D) {
	eye := rl.Vector3Normalize(rl.Vector3Subtract(camera.Position, worldPosition(f.root, 1.3)))
	for i := 0; i < 10; i++ {
		phase := f.age - float32(i)*.83
		if phase < 0 {
			continue
		}
		cycle := float32(math.Floor(float64(phase / 15)))
		t := phase - cycle*15
		u := t / 15
		a := float32(i)*2.399963 + cycle*1.61 + f.seed
		dir := p.Vec2{X: kingCos(a), Y: kingSin(a)}
		radius := .42 + 4.30*u
		wall := f.wallLimit(dir)
		if radius > wall-.20 {
			continue
		}
		strength := .72 * swingEase((t+1.1)/2.4) * (1 - swingEase((t-5)/10)) * swingEase((wall-radius)/.65) * f.fade
		length := .22 + .83*kingSin(math.Pi*u)
		y := f.height - .18 - .27*u + .20*kingSin(a+u*5)
		headDir := p.Vec2{X: kingCos(a + .10*u), Y: kingSin(a + .10*u)}
		tailDir := p.Vec2{X: kingCos(a - .15*u), Y: kingSin(a - .15*u)}
		head := f.fromRoot(headDir, radius+length*.43, y+.045)
		tail := f.fromRoot(tailDir, radius-length*.57, y+.16)
		h, tv := head, tail
		offset := v3((f.mouth.X-f.root.X)*(1-u)*.74, 0, (f.mouth.Z-f.root.Y)*(1-u)*.74)
		h = f.clipPoint(rl.Vector3Add(h, offset))
		tv = f.clipPoint(rl.Vector3Add(tv, offset))
		mid := rl.Vector3Lerp(tv, h, .67)
		side := rl.Vector3Normalize(rl.Vector3CrossProduct(rl.Vector3Subtract(h, tv), eye))
		side = rl.Vector3Scale(side, .05+.08*u)
		core := wakeVertex{mid, wakeColor(0xe4f8ff, strength)}
		rim := wakeColor(0x66b2e3, 0)
		tips := [4]wakeVertex{{h, rim}, {f.clipPoint(rl.Vector3Add(mid, side)), rim}, {tv, rim}, {f.clipPoint(rl.Vector3Subtract(mid, side)), rim}}
		for j := range tips {
			b.tri(core, tips[j], tips[(j+1)%4])
		}
	}
}

func (b *kingWakeFX) animateRoar(f kingRoarFrame, camera rl.Camera3D) {
	b.count = 0
	b.storage()
	if f.age < 0 || f.age >= config.KingStun {
		return
	}
	// No new pulses during the final 8 ticks, so the cry subsides as the
	// real control ends. At most three moving walls and nine puffs fit
	// strictly inside the existing 2046-vertex dynamic wake mesh budget.
	for pulse := 0; pulse*roarPulseGap <= config.KingStun-9; pulse++ {
		age := f.age - float32(pulse*roarPulseGap)
		b.roarPulse(f, pulse, age)
	}
	b.roarVapor(f, camera)
	b.roarStreaks(f, camera)
}
func (b *kingWakeFX) drawRoar(r *Renderer, s p.Snapshot, e p.EnemyState) {
	f, ok := kingRoarEffectFrame(s, e, r.dungeon)
	if !ok {
		return
	}
	b.animateRoar(f, r.camera)
	b.drawMesh()
}
