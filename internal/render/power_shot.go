package render

import (
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
)

const (
	powerJade = 0x20ef9a
	powerMint = 0xbaffdc
	powerGold = 0xffcb61
)

// The server tracks the tip. Keep the broadhead and fletching on the
// same axis as the trail, including when aiming at a low enemy.
func (r *Renderer) drawPowerArrow(shot p.ProjectileState) {
	dir := shot.Velocity.Normalize()
	if dir == (p.Vec2{}) {
		return
	}
	height := shot.Height
	if height <= 0 {
		height = .65
	}
	tip := worldPosition(shot.Position, height)
	back, side := worldPosition(dir.Mul(-1), 0), worldPosition(dir.Perp(), 0)
	at := func(d float32) point3 { return rvAdd(tip, rvScale(back, d)) }
	shape := view.AppearanceForProjectile(p.PowerArrow)
	neck, tail := at(shape.HeadLength), at(2*shape.HalfLength)
	rvRod(tail, neck, shape.ShaftRadius*.4, shape.ShaftRadius*.65, rgb(0x11684f))
	rvRod(at(shape.HeadLength+.12), neck, .084, .1, rgb(powerGold))
	rvRod(neck, tip, shape.ShaftRadius, 0, rgb(powerMint))
	for _, sign := range []float32{-1, 1} {
		barb := rvAdd(at(shape.HeadLength*1.36), rvScale(side, sign*shape.HeadRadius))
		rvLeaf(tip, barb, rvScale(side, .11), rgb(powerMint), rgb(0x27be89))
		rvRod(barb, tip, .018, .008, rgb(powerGold))
		fin := rvAdd(tail, rvScale(side, sign*.16))
		rvLeaf(fin, at(.92), v3(0, .068, 0), rgb(powerGold), rgb(0xff913d))
	}
	travel := max(0, shot.Position.Sub(shot.SpawnPosition).Dot(dir))
	r.skillLight.powerTrail(tip, back, side, travel)
}

func (b *skillLightBatch) powerTrail(tip, back, side point3, travel float32) {
	b.glow(tip, .66, powerJade, .78)
	length := min(travel, 3.8)
	tail := rvAdd(tip, rvScale(back, length))
	if !motion.reduced && travel < 2.4 {
		b.star(tail, .86, powerGold, 1-travel/2.4)
	}
	if length <= .01 {
		return
	}
	b.strip(lightRay, tail, tip, .01, .46, powerJade, .66)
	b.strip(lightRay, tail, tip, .01, .12, powerMint, .94)
	if motion.reduced {
		return
	}
	// Wind two fine streamers around the shaft. Phase follows distance,
	// so different projectile speeds and frame rates share the same path.
	for _, sign := range []float32{-1, 1} {
		prev := tip
		for i := 1; i <= 10; i++ {
			u := float32(i) / 10
			d := length * u
			phase := .86*travel - 1.65*d
			radius := sign * .32 * swingEase(d/.75) * (1 - .66*u)
			q := rvAdd(tip, rvScale(back, d))
			q = rvAdd(q, rvScale(side, radius*rvCos(phase)))
			q.Y += radius * rvSin(phase)
			b.strip(lightRay, prev, q, .07, .07, powerJade, 1-u*.86)
			if i == 3 || i == 7 {
				b.strip(lightFeather, prev, q, .068, .04, powerGold, 1-u*.68)
			}
			prev = q
		}
	}
}

func (b *skillLightBatch) powerImpact(a p.Area, now float32) {
	if now >= a.Until {
		return
	}
	t := max(0, 1-(a.Until-now)/.35)
	fade := 1 - t*t
	center := worldPosition(a.Center, .92)
	if a.Radius > 0 {
		// The outer crest of the ripple mask is at 88% of its half-width.
		radius := a.Radius / .88
		b.floor(lightRipple, a.Center, radius, 0, powerGold, .94*fade)
		if !motion.reduced {
			b.floor(lightRipple, a.Center, radius*(1-(1-t)*(1-t)), 0, powerJade, fade)
		}
	}
	b.glow(center, 1.16, powerJade, .8*fade)
	if motion.reduced {
		return
	}
	b.star(center, 1.45, powerMint, 1-1.8*t)
	if t == 0 {
		return
	}
	dir := worldPosition(a.Direction, 0)
	side := worldPosition(a.Direction.Perp(), 0)
	// A fan of gold and green splinters follows the knockback.
	for i := range 12 {
		angle := float32(i) * 2.39996
		velocity := rvScale(dir, .65+.54*rvCos(3*angle))
		velocity = rvAdd(velocity, rvScale(side, 1.16*rvSin(angle)))
		velocity.Y = .42 + rvCos(angle)
		pos := func(u float32) point3 {
			q := rvAdd(center, rvScale(velocity, u*(2-u)))
			q.Y = max(.08, q.Y-.85*u*u)
			return q
		}
		tint := uint32(powerJade)
		if i%3 == 0 {
			tint = powerGold
		}
		b.strip(lightSpark, pos(max(0, t-.17)), pos(t), .042, .12, tint, fade)
	}
}
