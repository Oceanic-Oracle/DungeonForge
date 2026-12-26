package render

import (
	p "dungeonforge/internal/protocol"
	"math"
)

// Times in simulation ticks. The two feathers' leading edges and the spear
// reach their targets on the same ticks as cleric46Tick.
const (
	seraphBeat   = 12
	seraphImpact = 3 * seraphBeat
)

func seraphSpearHeight(t float32) float32 {
	const hover = 2.65
	const embedded = -.27
	if t < seraphBeat*2 {
		// Lift a little before release, then hang for a beat.
		return hover - .33*(1-swingEase((t-13)/8))
	}
	fall := min(float32(1), (t-2*seraphBeat)/seraphBeat)
	return hover + (embedded-hover)*fall*fall
}

type seraphWing struct {
	root, elbow, wrist, tip point3
}

func seraphBones(b g46Frame, sign, radius, t float32) seraphWing {
	// Both shoulders unfold together. Each downstroke travels from shoulder
	// to wrist, with the primary feathers lagging slightly at the tips.
	strike := float32(seraphBeat)
	if sign > 0 {
		strike *= 2
	}
	fold := swingEase((t - 32) / 10)
	open := swingEase(t/8) * (1 - fold*.6)
	radius *= .58 + .42*open
	swing := func(lag float32) float32 {
		dt := t - strike - lag
		return swingEase((dt+7)/7) * (1 - swingEase(dt/9))
	}
	root := b.at(sign*.13, 1.84+.37*fold, .02)
	link := func(base point3, span, angle, z float32) point3 {
		return rvAdd(base, worldPosition(b.right.Mul(sign*span*kingCos(angle)).Add(b.forward.Mul(z*span)), span*kingSin(angle)))
	}
	elbow := link(root, radius*.32, 1.02-.52*open-.73*swing(-1.5), -.15)
	wrist := link(elbow, radius*.36, 1.19-.8*open-.74*swing(-.6), -.18)
	tip := link(wrist, radius*.37, 1.15-1.22*open-.25*swing(.5), -.12)
	return seraphWing{root, elbow, wrist, tip}
}

func (w seraphWing) along(k float32) point3 {
	if k < .33 {
		return rvMix(w.root, w.elbow, k/.33)
	}
	if k < .67 {
		return rvMix(w.elbow, w.wrist, (k-.33)/.34)
	}
	return rvMix(w.wrist, w.tip, (k-.67)/.33)
}

// Fold the two vanes around a raised rachis. The upper, shorter feathers
// overlap the bases of the flight feathers, including during the downstroke.
func seraphFeather(base, tip, across point3, alpha float32, layer int) {
	stem := rvMix(base, tip, .45)
	ridge := rvAdd(stem, v3(0, .098, 0))
	front, back := rvAdd(stem, across), rvAdd(stem, rvScale(across, -1))
	mid := rvMix(ridge, tip, .51)
	mid.Y += .047
	f := rvAdd(mid, rvScale(across, .68))
	g := rvAdd(mid, rvScale(across, -.68))
	light, shade := uint32(0xffedc8), uint32(0xbd8858)
	if layer > 0 {
		light, shade = 0xfff9de, 0xe1b26d
	}
	for j, side := range []point3{front, back} {
		edge, col := f, light
		if j == 1 {
			edge, col = g, shade
		}
		c := rvPaint(col, alpha)
		c46Tri(base, ridge, side, c)
		g46Quad(ridge, side, edge, mid, c)
		c46Tri(mid, edge, tip, c)
	}
}

func drawSeraphWing(fx *skillLightBatch, b g46Frame, radius, sign, t, fade float32) {
	alpha := fade * swingEase(t/5) * (1 - swingEase((t-33)/10))
	if alpha < .01 {
		return
	}
	w := seraphBones(b, sign, radius, t)
	lag := seraphBones(b, sign, radius, max(float32(0), t-1.35))
	for layer := range 2 {
		for i := range 15 {
			k := float32(i) / 14
			root := w.along(.035 + .635*k)
			tip := lag.along(.10 + .9*k)
			// Inner feathers hang vertically. Primaries trail the outer wing.
			span := kingSin(k * math.Pi)
			tip.Y -= .86*(1-k) + span*.94
			tip = rvAdd(tip, worldPosition(b.forward.Mul(.26*(1-k)+.36*span), 0))
			tip.Y = max(.14, tip.Y)
			if layer == 1 {
				tip = rvMix(root, tip, .55)
				root.Y += .07
				tip.Y += .08
			}
			across := worldPosition(b.right.Mul(sign*(.16-.07*k)).Add(b.forward.Mul(-.075*k)), .054+.17*k)
			seraphFeather(root, tip, across, alpha, layer)
			if layer == 0 {
				fx.strip(lightRay, rvMix(root, tip, .62), tip, .05, .024, 0xffac41, .66*alpha)
				if i%3 == 0 {
					fx.glow(tip, .32, 0xffaf3f, .6*alpha)
				}
			}
		}
	}
	seg := [...]point3{w.root, w.elbow, w.wrist}
	for j := range 2 {
		c46Rod(seg[j], seg[j+1], .083-.018*float32(j), .071-.025*float32(j), rvPaint(0xde9b36, alpha))
		fx.strip(lightRay, seg[j], seg[j+1], .17, .102, 0xffbc47, .81*alpha)
	}
	fx.star(w.wrist, .48, 0xffce65, alpha*.8)
}

func drawSeraphLance(fx *skillLightBatch, b g46Frame, t, fade float32) {
	alpha := swingEase((t-4)/8) * fade
	if alpha < .01 {
		return
	}
	height := seraphSpearHeight(t)
	// The shaft flexes after impact while the embedded point stays fixed.
	dt := max(float32(0), t-seraphImpact)
	flex := .043 * kingSin(dt*1.65) * float32(math.Exp(-float64(dt)*.39))
	q := func(x, y, z float32) point3 { return b.at(x+y*flex, height+y, z) }
	shaft := func(lo, hi, r1, r2 float32, col uint32) {
		c46Rod(q(0, lo, 0), q(0, hi, 0), r1, r2, rvPaint(col, alpha))
	}
	shaft(.95, 2.52, .083, .05, 0x623625)
	shaft(1.07, 1.3, .118, .074, 0xd78b25)
	for j := range 5 {
		h := 1.52 + .16*float32(j)
		shaft(h, h+.044, .078, .073, 0xffd671)
	}
	shaft(2.42, 2.53, .125, .119, 0xd9a343)
	shaft(2.53, 2.85, .119, .003, 0xffe6aa)
	for j := range 4 {
		u := float32(j) * math.Pi / 2
		offset := func(a float32) point3 { return q(.24*kingCos(a), .8, .24*kingSin(a)) }
		L, R := offset(u), offset(u+math.Pi/2)
		col := []uint32{0x9e7b5d, 0xffe9aa, 0xbc9449, 0xfffce4}[j]
		c46Tri(q(0, 0, 0), L, R, rvPaint(col, alpha))
		c46Tri(L, q(0, 1.16, 0), R, rvPaint(0xffcb5e, alpha))
		fx.strip(lightRay, L, q(0, .01, 0), .064, .02, 0xffefb8, alpha)
	}
	for _, sign := range []float32{-1, 1} {
		root := q(0, 1.13, 0)
		point := q(sign*.56, 1.54, 0)
		c46Tri(root, point, q(sign*.42, 1.08, -.06), rvPaint(0xd89635, alpha))
		c46Tri(root, point, q(sign*.42, 1.08, .06), rvPaint(0xffdc89, alpha))
		fx.beam(root, point, .072, 0xffc15b, alpha)
	}
	fx.star(q(0, 1.12, 0), .51, 0xffaf25, alpha)
	if t > 2*seraphBeat && t < seraphImpact {
		speed := (t - 2*seraphBeat) / seraphBeat
		for i := -2; i <= 2; i++ {
			d := float32(i) * .138
			fx.strip(lightSpark, q(d, .38, 0), q(d, 1.7+speed*2.35, 0), .105, .025, 0xffcc66, alpha*speed)
		}
	}
}

func drawSeraph46(fx *skillLightBatch, a p.Area, dir p.Vec2, age, fade float32) {
	b := g46Basis(a.Center, dir)
	t := age * p.TickRate
	fx.floor(lightSeal, a.Center, 2.1, -age*.38, 0xffb944, .58*fade)
	for i, sign := range []float32{-1, 1} {
		drawSeraphWing(fx, b, a.Radius, sign, t, fade)
		hit := t - float32((i+1)*seraphBeat)
		if hit >= 0 && hit < 10 {
			for j := range 9 {
				k := float32(j+1) / 9
				start := b.at(sign*a.Radius*k, .38+.16*rvSin(float32(j)), -1.7*k)
				end := rvMix(start, b.at(0, .13, 0), swingEase(hit/10))
				fx.strip(lightSpark, start, end, .16, .02, 0xffc459, 1-hit/10)
			}
		}
	}
	drawSeraphLance(fx, b, t, fade)
	if t < seraphImpact {
		return
	}
	elapsed := (t - seraphImpact) / p.TickRate
	power := 1 - swingEase(elapsed/.59)
	fx.floor(lightRipple, a.Center, 2.48*(1-(1-min(elapsed/.38, 1))*(1-min(elapsed/.38, 1))), elapsed, 0xffdc7c, power)
	fx.burst(b.at(0, .24, 0), elapsed, 2.4, 0xffc044, 24)
	fx.floor(lightBloom, a.Center, 2.1, 0, 0xffbb39, power)
	if !motion.reduced && elapsed < .58 {
		for i := range 14 {
			u := float32(i) * 2.39996
			speed := 2.8 + 1.25*kingSin(u*3.1)
			y := elapsed * (speed - 9.81*elapsed)
			if y <= 0 {
				continue
			}
			dist := .29 + speed*elapsed
			x, z := kingCos(u)*dist, kingSin(u)*dist
			// Impact kicks stone chips outwards on independent ballistic paths.
			k := .08 + .041*kingCos(u*2.3)
			tilt := k * kingSin(16*elapsed+u)
			L, R := b.at(x-k, y+tilt, z), b.at(x+k, y-tilt, z)
			c46Tri(L, R, b.at(x, y+.13, z+k), rgb(0xdca46c))
			c46Tri(L, R, b.at(x, y-.07, z-k), rgb(0x44333b))
		}
	}
	for _, q := range a.Path {
		fx.star(worldPosition(q, .9), .77, 0xffbf3d, fade)
	}
}
