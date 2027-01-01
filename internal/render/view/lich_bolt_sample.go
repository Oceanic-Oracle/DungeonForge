package view

import (
	"math"

	p "dungeonforge/internal/protocol"
)

// Lich bolts are straight, constant-speed authoritative projectiles. Recover
// the birth tick from the actual traveled distance rather than displaying a
// new projectile throughout the whole packet interval before its cast ends.
// This also handles a dropped recovery packet without inventing motion.
func sampleNewLichBolt(actual p.ProjectileState, latest p.Snapshot, now float64) (p.ProjectileState, bool) {
	speed2 := actual.Velocity.Dot(actual.Velocity)
	born := float64(latest.Tick)
	if speed2 > .001 {
		flight := float64(actual.Position.Sub(actual.SpawnPosition).Dot(actual.Velocity)/speed2) * p.TickRate
		born = max(0, float64(latest.Tick)-math.Round(max(0, flight)))
	}
	// The exact authoritative cast contact wins tiny rounding differences.
	if k := latest.Lich; k != nil && actual.OwnerID == k.ID && k.LastAction == p.LichVolley && k.Contact > 0 && math.Abs(float64(k.Contact)-born) <= 1 {
		born = float64(k.Contact)
	}
	if now < born {
		return actual, false
	}
	span := float64(latest.Tick) - born
	fraction := float32(1)
	if span > 0 {
		fraction = float32(max(0, min(1, (now-born)/span)))
	}
	actual.Position = lerp(actual.SpawnPosition, actual.Position, fraction)
	actual.Life += float32(max(0, float64(latest.Tick)-now)) / p.TickRate
	return actual, true
}
