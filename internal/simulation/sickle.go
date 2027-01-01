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

// Both interception and damage must use the same clipped segment. Previewing
// a returning sickle must not change its velocity before the actual step.
func (w *World) sickleSegment(q *Projectile, caster *Enemy, maxStep float32) (end, velocity p.Vec2, finished bool) {
	flight := q.sickle
	start := q.Position
	velocity = q.Velocity
	remaining := flight.reach - start.Distance(q.SpawnPosition)
	if flight.returning {
		remaining = start.Distance(caster.Position)
		velocity = caster.Position.Sub(start).Normalize().Mul(config.SickleSpeed)
	}
	end = start.Add(velocity.Normalize().Mul(max(0, min(maxStep, remaining))))
	if !w.Dungeon.LineClear(start, end) {
		return w.clipSegment(start, end), velocity, true
	}
	return end, velocity, remaining <= maxStep
}

func (w *World) sickleStep(q *Projectile, dt float32, before map[*Player]p.Vec2) bool {
	caster, flight := w.Enemies[q.OwnerID], q.sickle
	if flight == nil || caster == nil || caster.Dead {
		return true
	}
	start := q.Position
	maxStep := float32(config.SickleSpeed) * dt
	if maxStep <= 0 {
		return false
	}
	end, velocity, finished := w.sickleSegment(q, caster, maxStep)
	q.Velocity = velocity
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
	if !finished {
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
