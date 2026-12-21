package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"sort"
)

func (w *World) traitActive(e *Enemy) bool {
	if w.Defeat || w.Victory || e.Dead {
		return false
	}
	room := w.Dungeon.Room(e.RoomID)
	return room != nil && room.State == dungeon.RoomActive
}

func (w *World) commander(e *Enemy) protocol.EntityID {
	switch e.Kind {
	case protocol.SkeletonArcher, protocol.SkeletonWarrior, protocol.SkeletonCleric:
	default:
		return 0
	}
	for _, c := range w.Enemies {
		if c != e && c.trait == protocol.Commander && c.RoomID == e.RoomID && w.traitActive(c) &&
			c.Position.Distance(e.Position) <= config.CommandRadius && w.Dungeon.LineClear(c.Position, e.Position) {
			return c.ID
		}
	}
	return 0
}

func (w *World) attackDamage(e *Enemy) float32 {
	if w.commander(e) != 0 {
		return e.Damage * 1.2
	}
	return e.Damage
}

// Count actual AI movement, excluding pushes and collision separation.
func (e *Enemy) leaveTrail(from protocol.Vec2, tick uint64) {
	delta := e.Position.Sub(from)
	length := delta.Length()
	if length == 0 {
		return
	}
	// Keep an exact moving endpoint between fixed samples. A new run
	// starts at the first step, with no wind-up or distance threshold.
	appendPoint := func(q protocol.Vec2) {
		if len(e.areas) == 6 {
			e.areas = e.areas[1:]
		}
		e.areas = append(e.areas, protocol.TraitArea{Source: e.ID, Kind: e.trait, Position: q, Start: tick, Active: true, Until: tick + config.FireTicks})
	}
	if len(e.areas) == 0 || e.areas[len(e.areas)-1].Until <= tick || e.areas[len(e.areas)-1].Position.Distance(from) > .25 {
		e.trailDistance = 0
		appendPoint(from)
	} else if len(e.areas) == 1 {
		e.trailDistance = 0
	} else if e.trailDistance > 0 {
		e.areas = e.areas[:len(e.areas)-1]
	}
	for dist := float32(config.TrailSpacing) - e.trailDistance; dist <= length; dist += config.TrailSpacing {
		appendPoint(from.Add(delta.Mul(dist / length)))
		e.trailDistance -= config.TrailSpacing
	}
	e.trailDistance = max(0, e.trailDistance+length)
	if e.trailDistance > 0 {
		appendPoint(e.Position)
	}
}

func (w *World) resolveTraits() {
	// Assign cast IDs and resolve simultaneous impacts in source order.
	var sources []*Enemy
	for _, e := range w.Enemies {
		if e.trait == protocol.ThunderMark || e.trait == protocol.BurningTrail {
			sources = append(sources, e)
		}
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].ID < sources[j].ID })
	for _, e := range sources {
		if !w.traitActive(e) {
			if e.trait == protocol.ThunderMark {
				e.areas = nil
				e.markHit = nil
				e.markTarget = nil
			}
			continue
		}
		switch e.trait {
		case protocol.BurningTrail:
			w.resolveFire(e)
		case protocol.ThunderMark:
			w.resolveThunder(e)
		}
	}
}

func (w *World) resolveFire(e *Enemy) {
	keep := e.areas[:0]
	for _, a := range e.areas {
		if w.Tick < a.Until {
			keep = append(keep, a)
		}
	}
	e.areas = keep
	if len(keep) == 0 {
		return
	}
	for _, p := range w.targets() {
		if p.Dead || p.fireReady > w.Tick || p.InvulnerableUntil > w.Time {
			continue
		}
		for i, a := range keep {
			nearest := a.Position
			if i > 0 {
				from := keep[i-1].Position
				v := a.Position.Sub(from)
				if v.Length() <= config.TrailSpacing+.05 && w.Dungeon.LineClear(from, a.Position) {
					nearest = from.Add(v.Mul(min(1, max(0, p.Position.Sub(from).Dot(v)/max(.000001, v.Dot(v))))))
				}
			}
			if p.Position.Distance(nearest) <= config.FireRadius && w.Dungeon.LineClear(nearest, p.Position) {
				w.damagePlayer(p, config.TrailDamagePerTick)
				p.fireReady = w.Tick + protocol.TickRate
				break
			}
		}
	}
}

func (w *World) tickIgnition(p *Player) {
	if p.nextIgnition == 0 {
		return
	}
	if !p.Dead && w.Tick >= p.nextIgnition && p.nextIgnition <= p.ignitedUntil {
		p.nextIgnition += protocol.TickRate
		w.damagePlayer(p, config.TrailDamagePerTick)
	}
	if p.Dead || w.Tick >= p.ignitedUntil {
		p.ignitedUntil, p.nextIgnition = 0, 0
	}
}
