package render

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// The bash is a physical strike with the free gauntlet, not the sword or
// a magical area skill. Its compact, sub-tick wake is only emitted during
// the final snap and very short follow-through; a missed blow still moves
// air but never shows a contact flash on the floor or the hero.
const kingBashWakeLife float32 = .060
const kingBashFlashLife float32 = .18

type bashWakePoint struct {
	at  point3
	age float32
}
type bashWake struct {
	points [9]bashWakePoint
	count  int
}

func kingBashWake(s p.Snapshot, e p.EnemyState) (wake bashWake) {
	if s.King == nil || e.Dead || e.ID != s.King.ID {
		return
	}
	s = morgraveClock(s)
	k := s.King
	var strike = p.KingState(*k)
	var contact uint64
	switch k.Action {
	case p.KingBash:
		contact = k.End
	case p.Recover:
		if k.LastAction != p.KingBash || k.Contact == 0 {
			return
		}
		contact = k.Contact
		strike.Action = p.KingBash
		strike.Start = contact - min(contact, uint64(config.KingBashTicks))
		strike.End = contact
	default:
		return
	}
	if strike.End <= strike.Start {
		return
	}
	begin := float64(strike.Start) + float64(strike.End-strike.Start)*kingBashLoad
	now := float64(s.Tick) + float64(s.FrameOffset)*p.TickRate
	first, last := max(begin, now-float64(kingBashWakeLife)*p.TickRate), min(float64(contact+kingBashFollowTicks), now)
	if first >= last {
		return
	}
	yaw := float32(math.Atan2(float64(k.Direction.X), float64(k.Direction.Y)))
	transform := modelTransform(worldPosition(e.Position, 0), v3(morgraveScale, morgraveScale, morgraveScale), yaw)
	for i := range wake.points {
		at := first + (last-first)*float64(i)/float64(len(wake.points)-1)
		whole, frac := math.Modf(at)
		sample := s
		sample.Tick = uint64(whole)
		sample.FrameOffset = float32(frac) / p.TickRate
		sample.King = &strike
		follow := strike
		if at >= float64(contact) {
			follow.Action = p.Recover
			follow.LastAction = p.KingBash
			follow.Start, follow.End, follow.Contact = contact, contact+config.KingBashRecovery, contact
			sample.King = &follow
		}
		wake.points[i] = bashWakePoint{rl.Vector3Transform(kingBashHand(sample), transform), float32(now-at) / p.TickRate}
	}
	wake.count = len(wake.points)
	return
}

// Three fine cold wind-strokes follow the knuckle, never the reach of the
// attack. Their soft edges and tapered alpha use the shared wake mesh,
// but their width is that of an armored fist, not a swinging blade.
func (b *kingWakeFX) bashStroke(w bashWake, camera rl.Camera3D) {
	if w.count < 2 {
		return
	}
	points := w.points[:w.count]
	for _, offset := range [...]float32{-.052, .017, .066} {
		var prev [3]wakeVertex
		for i, sample := range points {
			tangent := rl.Vector3Normalize(rl.Vector3Subtract(points[min(i+1, w.count-1)].at, points[max(0, i-1)].at))
			eye := rl.Vector3Normalize(rl.Vector3Subtract(camera.Position, sample.at))
			side := rl.Vector3Normalize(rl.Vector3CrossProduct(tangent, eye))
			if rl.Vector3LengthSqr(side) < .1 {
				side = v3(0, 1, 0)
			}
			weight := swingEase(1 - sample.age/kingBashWakeLife)
			point := rl.Vector3Add(sample.at, rl.Vector3Scale(side, offset))
			span := .018 + .032*weight
			edge := wakeColor(0x71b5e3, 0)
			center := wakeColor(0xd0f2ff, .45*weight)
			row := [3]wakeVertex{{rl.Vector3Subtract(point, rl.Vector3Scale(side, span)), edge}, {point, center}, {rl.Vector3Add(point, rl.Vector3Scale(side, span)), edge}}
			if i > 0 && rl.Vector3DistanceSqr(sample.at, points[i-1].at) > .000001 {
				b.quad(prev[0], prev[1], row[1], row[0])
				b.quad(prev[1], prev[2], row[2], row[1])
			}
			prev = row
		}
	}
}
func kingBashHitAge(s p.Snapshot, h p.HitEffect) (float32, bool) {
	if !h.Boss || h.BossAction != p.KingBash {
		return 0, false
	}
	age := combatHitAge(s, h)
	return age, age >= 0 && age < kingBashFlashLife
}

// Use the struck side of the hero at the contact tick, before the server
// displaces them with the shove. Derive the height from the same model
// socket as the forward thrust, including any later pose corrections.
func kingBashHitOrigin(h p.HitEffect) point3 {
	const hit = uint64(config.KingBashTicks)
	k := p.KingState{Action: p.KingBash, Phase: 1, End: hit, Direction: h.Incoming}
	height := kingBashHand(p.Snapshot{King: &k, Tick: hit}).Y * morgraveScale
	return worldPosition(h.Position.Sub(h.Incoming.Normalize().Mul(.31)), height)
}
func (b *kingWakeFX) bashContact(s p.Snapshot, h p.HitEffect, camera rl.Camera3D) {
	age, ok := kingBashHitAge(s, h)
	if !ok {
		return
	}
	origin := kingBashHitOrigin(h)
	dir := h.Incoming.Normalize()
	if dir.Dot(dir) < .95 {
		dir = p.Vec2{Y: 1}
	}
	eye := rl.Vector3Normalize(rl.Vector3Subtract(camera.Position, origin))
	right := rl.Vector3Normalize(rl.Vector3CrossProduct(v3(0, 1, 0), eye))
	if rl.Vector3LengthSqr(right) < .1 {
		right = v3(1, 0, 0)
	}
	up := rl.Vector3Normalize(rl.Vector3CrossProduct(eye, right))
	if age < .10 {
		// Small irregular contact star, visible only on a real hit and
		// only for the first 100ms. No full-size screen flare or ring.
		alpha := .86 * (1 - swingEase(age/.10))
		scale := .115 + .07*swingEase(age/.065)
		center := wakeVertex{origin, wakeColor(0xf4fcff, alpha)}
		rim := [8]wakeVertex{}
		for i := range rim {
			theta := float32(i)*math.Pi/4 + float32(h.ID%17)*.09
			size := scale
			if i%2 != 0 {
				size *= .35
			}
			v := rl.Vector3Add(rl.Vector3Scale(right, kingCos(theta)*size), rl.Vector3Scale(up, kingSin(theta)*size))
			rim[i] = wakeVertex{rl.Vector3Add(origin, v), wakeColor(0x86d5fa, 0)}
		}
		for i := range rim {
			b.tri(center, rim[i], rim[(i+1)%len(rim)])
		}
	}
	// Tiny flecks of cold metal leave the impact in the same direction as
	// the push, fan out irregularly and fall. Evaluate from authoritative
	// hit time: no replay queue, physics emitter or frame-rate dependence.
	u := age / kingBashFlashLife
	fade := 1 - swingEase(u)
	seed := faultSeed(uint32(h.ID) ^ 0xa53a723b)
	for i := 0; i < 7; i++ {
		side := (seed.next() - .5) * 3.1
		speed := .85 + 1.6*seed.next()
		rise := .75 + 1.25*seed.next()
		velocity := worldPosition(dir.Mul(speed).Add(dir.Perp().Mul(side)), rise)
		t := age + .014
		pt := rl.Vector3Add(origin, rl.Vector3Scale(velocity, t))
		pt.Y -= 6 * t * t
		head := rl.Vector3Add(pt, rl.Vector3Scale(velocity, .037*fade))
		tail := rl.Vector3Subtract(pt, rl.Vector3Scale(velocity, .035))
		normal := rl.Vector3Normalize(rl.Vector3CrossProduct(velocity, eye))
		normal = rl.Vector3Scale(normal, .021*fade)
		core := wakeVertex{pt, wakeColor(0xc9f0ff, (.62+.23*seed.next())*fade)}
		edge := wakeColor(0x72aee4, 0)
		rim := [4]wakeVertex{{head, edge}, {rl.Vector3Add(pt, normal), edge}, {tail, edge}, {rl.Vector3Subtract(pt, normal), edge}}
		for q := range rim {
			b.tri(core, rim[q], rim[(q+1)%4])
		}
	}
}

func (b *kingWakeFX) drawBash(r *Renderer, s p.Snapshot, e p.EnemyState) {
	w := kingBashWake(s, e)
	active := w.count > 1
	if !active {
		for _, h := range s.Hits {
			if _, ok := kingBashHitAge(s, h); ok {
				active = true
				break
			}
		}
	}
	if !active {
		return
	}
	b.count = 0
	b.storage()
	b.bashStroke(w, r.camera)
	for _, h := range s.Hits {
		b.bashContact(s, h, r.camera)
	}
	b.drawMesh()
}
