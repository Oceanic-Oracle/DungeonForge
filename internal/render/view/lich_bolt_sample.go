package view

import (
	"math"

	p "dungeonforge/internal/protocol"
)

// Lich bolts are straight, constant-speed authoritative projectiles. Recover
// the birth tick from the actual traveled distance rather than displaying a
// new projectile throughout the whole packet interval before its cast ends.
// This also handles a dropped recovery packet without inventing motion.
func sampleLichBolts(before, latest p.Snapshot, out *p.Snapshot) {
	if len(out.Projectiles) == 0 {
		return
	}
	w := 0
	for i, q := range out.Projectiles {
		if q.Kind != p.LichBolt {
			out.Projectiles[w] = q
			w++
			continue
		}
		old := false
		for _, x := range before.Projectiles {
			if x.ID == q.ID {
				old = true
				break
			}
		}
		if old {
			out.Projectiles[w] = q
			w++
			continue
		}
		// interpolateProjectiles returns a clone in latest packet order.
		actual := latest.Projectiles[i]
		var born float64
		speed2 := actual.Velocity.Dot(actual.Velocity)
		born = float64(latest.Tick)
		if speed2 > .001 {
			flight := float64(actual.Position.Sub(actual.SpawnPosition).Dot(actual.Velocity)/speed2) * p.TickRate
			born = max(0, float64(latest.Tick)-math.Round(max(0, flight)))
		}
		// When present, the exact authoritative cast contact wins tiny
		// rounding differences in position at the spawn seam.
		if k := latest.Lich; k != nil && actual.OwnerID == k.ID && k.LastAction == p.LichVolley && k.Contact > 0 && math.Abs(float64(k.Contact)-born) <= 1 {
			born = float64(k.Contact)
		}
		if out.SwarmTick < born {
			continue
		}
		span := float64(latest.Tick) - born
		fraction := float32(1)
		if span > 0 {
			fraction = float32(max(0, min(1, (out.SwarmTick-born)/span)))
		}
		q.Position = lerp(actual.SpawnPosition, actual.Position, fraction)
		q.Velocity = actual.Velocity
		q.Height = actual.Height
		q.Life = actual.Life + float32(max(0, float64(latest.Tick)-out.SwarmTick))/p.TickRate
		out.Projectiles[w] = q
		w++
	}
	out.Projectiles = out.Projectiles[:w]
}
