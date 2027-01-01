package view

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// New arrows are stepped on their firing tick; a necromancer's sickle is born
// AFTER the projectile pass. Their authoritative remaining lifetime exposes the
// release tick without another protocol field. For a sickle whose return path
// is already underway when a packet arrives, do not invent a straight flight
// from the origin. Known projectiles keep their normal interpolation.
func newHostileBirth(q p.ProjectileState, latest p.Snapshot) (born float64, straight, known bool) {
	if !q.Hostile || q.Life <= 0 {
		return
	}
	life := float32(config.SickleLife)
	if q.Kind == p.Arrow {
		life = 3
	} else if q.Kind != p.SoulSickle {
		return
	}
	if q.Life > life+.001 || q.Velocity.Length() < .001 {
		return
	}
	age := max(0, float64(life-q.Life)*p.TickRate)
	if math.Abs(age-math.Round(age)) > .10 {
		return
	}
	born = float64(latest.Tick) - math.Round(age)
	travel := q.Velocity.Length() * float32(age/p.TickRate)
	delta := q.Position.Sub(q.SpawnPosition)
	straight = delta.Sub(q.Velocity.Normalize().Mul(travel)).Length() < .08
	if q.Kind == p.Arrow {
		// Limit the correction to the actual normal/fan archer arrow, not
		// an unrelated custom projectile that happens to be hostile.
		if math.Abs(float64(q.Velocity.Length()-config.ArcherArrowSpeed)) > .04 || !straight || age < .9 {
			return 0, false, false
		}
		found := false
		for _, e := range latest.Enemies {
			found = found || e.ID == q.OwnerID && e.Kind == p.SkeletonArcher
		}
		if !found {
			return 0, false, false
		}
		born++
	} else {
		// When present, match the real release stamp rather than an
		// unrelated later cast by the same caster.
		for _, e := range latest.Enemies {
			if e.ID == q.OwnerID && e.Kind == p.Necromancer && e.State == p.SickleCast+"_end" && math.Abs(float64(e.PhaseTick)-born) <= 1 {
				born = float64(e.PhaseTick)
				break
			}
		}

	}
	return born, straight, born >= 0 && born <= float64(latest.Tick)
}

func sampleNewThreat(actual p.ProjectileState, latest p.Snapshot, now float64) (q p.ProjectileState, visible, handled bool) {
	if actual.Kind == p.LichBolt {
		q, visible = sampleNewLichBolt(actual, latest, now)
		return q, visible, true
	}
	born, straight, known := newHostileBirth(actual, latest)
	if !known {
		return actual, true, false
	}
	if now < born {
		return actual, false, true
	}
	q = actual
	span := float64(latest.Tick) - born
	if straight && span > 0 {
		f := float32(max(0, min(1, (now-born)/span)))
		origin := actual.SpawnPosition
		if q.Kind == p.Arrow {
			// Fire tick includes the initial step, unlike the new sickle.
			origin = origin.Add(actual.Velocity.Mul(float32(1) / p.TickRate))
		}
		q.Position = lerp(origin, actual.Position, f)
		q.Life += float32(max(0, float64(latest.Tick)-now)) / p.TickRate
	}
	return q, true, true
}
