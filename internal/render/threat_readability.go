package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Cosmetic wakes belong to a live, sampled projectile, point backwards and
// never extend beyond observed flight. Truncate against solid columns and
// closed walls: depth testing alone is insufficient when a return turns at
// a column or foreground architecture is being faded by the camera.
func threatWakeLength(d *dungeon.Dungeon, q p.ProjectileState, limit, traveled float32) float32 {
	dir := q.Velocity.Normalize()
	reach := min(limit, max(0, traveled))
	if dir == (p.Vec2{}) || reach <= .025 {
		return 0
	}
	if d == nil {
		return reach
	}
	if !d.Lit(q.Position) {
		return 0
	}
	clear := func(n float32) bool {
		at := q.Position.Sub(dir.Mul(n))
		return d.Lit(at) && d.LineClear(q.Position, at)
	}
	if clear(reach) {
		return reach
	}
	lo := float32(0)
	for range 6 {
		mid := (lo + reach) * .5
		if clear(mid) {
			lo = mid
		} else {
			reach = mid
		}
	}
	return max(0, lo-.08)
}

// The wire carries the current tangent, origin and remaining lifetime, not a
// separate returning flag. Compare the tangent to the origin and use elapsed
// flight as a secondary cue when a moving caster crosses the original lane.
// A shortened last outward step is at most one simulation step.
func sickleReturning(q p.ProjectileState) bool {
	radial := q.Position.Sub(q.SpawnPosition)
	if radial.Dot(q.Velocity.Normalize()) < -.05 {
		return true
	}
	if q.Life <= 0 || q.Life > config.SickleLife {
		return false
	}
	elapsed := (config.SickleLife - q.Life) * config.SickleSpeed
	return elapsed > radial.Length()+float32(config.SickleSpeed)/p.TickRate+.02
}

func sickleWakeTravel(q p.ProjectileState, returning bool) float32 {
	if !returning {
		return q.Position.Sub(q.SpawnPosition).Dot(q.Velocity.Normalize())
	}
	if q.Life <= 0 || q.Life > config.SickleLife {
		return 0
	}
	// A lower bound on distance along the return, with one clipped outward
	// step removed. Never draw the old straight trail through a turnaround.
	elapsed := (config.SickleLife - q.Life) * config.SickleSpeed
	return max(0, (elapsed-q.Position.Distance(q.SpawnPosition)-float32(config.SickleSpeed)/p.TickRate)*.5)
}

// The blast charges the actual dead minion, not a generic point on the
// ground. No confirmed corpse means no warning light or invented bones.
func corpseBlastTarget(s p.Snapshot, caster p.EnemyState, now float64) (p.EnemyState, bool) {
	if caster.Dead || caster.Kind != p.Necromancer || caster.State != p.CorpseBlast ||
		caster.HealTargetID == 0 || caster.ImpactTick <= caster.PhaseTick ||
		now < float64(caster.PhaseTick) || now >= float64(caster.ImpactTick) {
		return p.EnemyState{}, false
	}
	for _, c := range s.Enemies {
		if c.ID == caster.HealTargetID && c.Dead && c.RoomID == caster.RoomID && c.Position.Distance(caster.SwarmPoint) <= .25 {
			return c, true
		}
	}
	return p.EnemyState{}, false
}
