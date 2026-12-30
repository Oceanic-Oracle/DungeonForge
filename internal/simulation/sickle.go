package simulation

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// The blade has a fixed outward trajectory. Only the return follows the
// caster. A wall turns the blade around, or catches it on the way back.
type sickleFlight struct {
	reach     float32
	returning bool
	hits      map[*Player]bool
}

func (w *World) sickleStep(q *Projectile, dt float32, before map[*Player]p.Vec2) bool {
	caster, flight := w.Enemies[q.OwnerID], q.sickle
	if flight == nil || caster == nil || caster.Dead {
		return true
	}
	start := q.Position
	remaining := flight.reach - start.Distance(q.SpawnPosition)
	if flight.returning {
		remaining = start.Distance(caster.Position)
		q.Velocity = caster.Position.Sub(start).Normalize().Mul(config.SickleSpeed)
	}
	maxStep := float32(config.SickleSpeed) * dt
	if maxStep <= 0 {
		return false
	}
	end := start.Add(q.Velocity.Normalize().Mul(max(0, min(maxStep, remaining))))
	blocked := !w.Dungeon.LineClear(start, end)
	if blocked {
		end = w.clipSegment(start, end)
	}
	reach := q.Radius + config.PlayerRadius
	for _, h := range w.targets() {
		if h.Dead || h.RoomID != caster.RoomID || flight.hits[h] {
			continue
		}
		from, ok := before[h]
		if !ok {
			from = h.Position
		}
		_, shot, at, hit := movingProjectileEntry(start, end, from, h.Position, min(1, start.Distance(end)/maxStep), 1, reach)
		if hit && w.Dungeon.LineClear(shot, at) {
			flight.hits[h] = true
			w.enemyHitAlong(caster.ID, h, q.Damage*(1-h.bonus(p.Cloak)), q.Velocity)
		}
	}
	q.Position = end
	if !blocked && remaining > maxStep {
		return false
	}
	if flight.returning {
		return true
	}
	flight.returning = true
	// A hero pinned against the turning point takes a single hit.
	for h := range flight.hits {
		if end.Distance(h.Position) > reach {
			delete(flight.hits, h)
		}
	}
	return false
}
