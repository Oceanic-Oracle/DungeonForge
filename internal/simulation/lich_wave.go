package simulation

import (
	"math"
	"sort"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Find exact same-time contact intervals of a moving hero centre and an
// expanding annulus. Its two boundaries solve |a+t*(b-a)|=r0+t*(r1-r0)±width.
// Unlike checking a union of positions against a union of radii, this never
// hits a hero who has already crossed or stayed wholly behind the front.
// Visit boundary roots + the enclosed intervals in increasing time, allowing
// the caller to reject rays blocked by the same solid geometry as the VFX.
func reapSweep(a, b p.Vec2, r0, r1, width float32, clear func(float32) bool) (float32, bool) {
	d := b.Sub(a)
	// Fast conservative rejects for the usual distant targets.
	if min(a.Length(), b.Length())-d.Length() > r1+width || max(a.Length(), b.Length()) < r0-width {
		return 0, false
	}
	// The gap is continuous; equality roots of both boundaries partition
	// the whole interval, even for an unusually fast tangential crossing.
	roots := make([]float64, 0, 6)
	roots = append(roots, 0, 1)
	dr := float64(r1 - r0)
	add := func(t float64) {
		if t > 0 && t < 1 {
			roots = append(roots, t)
		}
	}
	for _, sign := range []float64{-1, 1} {
		r := float64(r0) + sign*float64(width)
		aa := float64(d.Dot(d)) - dr*dr
		bb := 2 * (float64(a.Dot(d)) - r*dr)
		cc := float64(a.Dot(a)) - r*r
		if math.Abs(aa) < 1e-10 {
			if math.Abs(bb) > 1e-10 {
				add(-cc / bb)
			}
			continue
		}
		disc := bb*bb - 4*aa*cc
		if disc >= 0 {
			x := math.Sqrt(disc)
			add((-bb - x) / (2 * aa))
			add((-bb + x) / (2 * aa))
		}
	}
	sort.Float64s(roots)
	contact := func(t float64) bool {
		pos := a.Add(d.Mul(float32(t)))
		return math.Abs(float64(pos.Length())-(float64(r0)+dr*t)) <= float64(width)+.0001 && clear(float32(t))
	}
	for i, t := range roots {
		if contact(t) {
			return float32(t), true
		}
		if i+1 == len(roots) {
			break
		}
		// The shell may be occluded at its first geometric boundary. Only
		// accept a point after it moves into a visibly clear ray. Normal
		// 30Hz player motion is <.2m, so subdividing into quarters here
		// also handles a barely exposed corner without through-wall hits.
		for k := 1; k < 4; k++ {
			s := t + (roots[i+1]-t)*float64(k)/4
			if contact(s) {
				return float32(s), true
			}
		}
	}
	return 0, false
}

func (w *World) lichRayClear(origin, point p.Vec2) bool {
	delta := point.Sub(origin)
	distance := delta.Length()
	return distance < .001 || w.Dungeon.GroundReach(w.lich.boss.RoomID, origin, delta, distance)+.0001 >= distance
}

// Record a timed boss hit at the physical contact, while keeping the
// player's authoritative movement uninterrupted. The shared buffered boss
// clock aligns damage feedback to the rendered blade front or projectile.
func (w *World) lichTimedHit(h *Player, damage float32, point, incoming p.Vec2, lead float32) bool {
	if !w.lichTargetAlive(h) || h.InvulnerableUntil > w.Time {
		return false
	}
	first := len(w.HitEffects)
	w.enemyHitAlong(w.lich.ID, h, damage, incoming)
	for i := first; i < len(w.HitEffects); i++ {
		hit := &w.HitEffects[i]
		if hit.TargetID == h.ID {
			hit.Boss, hit.BossLead, hit.Position = true, max(0, min(1, lead)), point
		}
	}
	return true
}

func (w *World) lichReapStep(z *lichZone, before map[*Player]p.Vec2) {
	if w.Tick < z.Impact || w.Tick > z.Impact+config.LichReapWaveTicks {
		return
	}
	if z.waveHit == nil {
		z.waveHit = map[*Player]bool{}
	}
	elapsed := float64(w.Tick - z.Impact)
	r0, r1 := config.LichReapFront(elapsed-1), config.LichReapFront(elapsed)
	for _, h := range w.targets() {
		if z.waveHit[h] || !w.lichTargetAlive(h) {
			continue
		}
		start := h.Position
		if a, ok := before[h]; ok && elapsed > 0 {
			start = a
		}
		delta := h.Position.Sub(start)
		pointAt := func(t float32) p.Vec2 { return start.Add(delta.Mul(t)) }
		t, contact := reapSweep(start.Sub(z.Position), h.Position.Sub(z.Position), r0, r1, config.LichReapWaveHalfWidth+config.PlayerRadius, func(t float32) bool {
			return w.lichRayClear(z.Position, pointAt(t))
		})
		if !contact {
			continue
		}
		// A dash consumes this wave's crossing even if invulnerable at
		// contact. It cannot retroactively hurt when the dash grace ends.
		z.waveHit[h] = true
		point := pointAt(t)
		lead := 1 - t
		if elapsed == 0 {
			lead = 0
		}
		if w.lichTimedHit(h, config.LichReapDamage, point, point.Sub(z.Position), lead) {
			w.lichHeal(config.LichReapHeal)
		}
	}
}

// Lich-specific hostile bolts use the same-time sweep against ordinary
// movement and the precise unobstructed ray. All unrelated projectile
// collision and movement behavior remains unchanged.
func (w *World) lichBoltStep(b *Projectile, dt float32, before map[*Player]p.Vec2) bool {
	if w.lich == nil || w.lich.boss.Dead {
		return true
	}
	start := b.Position
	delta := b.Velocity.Mul(dt)
	whole := delta.Length()
	if whole <= .0001 {
		return true
	}
	reach := w.Dungeon.GroundReach(w.lich.boss.RoomID, start, delta, whole)
	if reach <= .0001 {
		return true
	}
	end := start.Add(delta.Mul(reach / whole))
	var victim *Player
	var point p.Vec2
	best := float32(2)
	for _, h := range w.targets() {
		if !w.lichTargetAlive(h) {
			continue
		}
		a, ok := before[h]
		if !ok {
			a = h.Position
		}
		t, shot, at, hit := movingProjectileEntry(start, end, a, h.Position, reach/whole, 1, b.Radius+config.PlayerRadius)
		if hit && (t < best || t == best && victim != nil && h.ID < victim.ID) && w.lichRayClear(shot, at) {
			best, victim, point = t, h, at
		}
	}
	if victim != nil {
		seen := w.lich.volleys[b.lichVolley]
		if seen == nil {
			seen = map[*Player]bool{}
			w.lich.volleys[b.lichVolley] = seen
		}
		if !seen[victim] {
			seen[victim] = true
			w.lichTimedHit(victim, b.Damage*(1-victim.bonus(p.Cloak)), point, b.Velocity, 1-best)
		}
		return true
	}
	b.Position = end
	return reach+.0001 < whole
}
