package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

type gargoyleFight struct {
	gargoyleSleeping                                    bool
	gargoyleGrace, gargoyleAloneSince, gargoyleNextLeap uint64
	gargoyleFrom                                        p.Vec2
}

// Keep the disguise visually credible, but do not cover the door or portal even
// when a future composition requests a bad perch. Other enemy kinds are untouched.
func (w *World) gargoyleSite(r *d.Room, at p.Vec2, radius float32) bool {
	if !r.Bounds.Contains(at) || !w.Dungeon.CanOccupy(at, radius) || !w.clearOfDoors(at, r) {
		return false
	}
	return r.Portal == 0 || w.Dungeon.PortalPosition(r).Distance(at) > 2+radius
}
func (w *World) initGargoyle(e *Enemy, r *d.Room) {
	base := e.Position
	if !w.gargoyleSite(r, base, e.Radius) {
	search:
		for ring := 1; ring <= 32; ring++ {
			for dx := -ring; dx <= ring; dx++ {
				for dy := -ring; dy <= ring; dy++ {
					if dx != -ring && dx != ring && dy != -ring && dy != ring {
						continue
					}
					at := base.Add(p.Vec2{X: float32(dx) * .5, Y: float32(dy) * .5})
					if w.gargoyleSite(r, at, e.Radius) {
						e.Position = at
						break search
					}
				}
			}
		}
	}
	e.gargoyleSleeping = true
	e.State = p.GargoyleStone
	e.PhaseTick = w.Tick
	e.Aim = e.Position.Add(p.Vec2{Y: 1})
}

func (w *World) wakeGargoyle(e *Enemy, at p.Vec2, byHit bool) {
	if !e.gargoyleSleeping {
		return
	}
	e.gargoyleSleeping = false
	w.beginDarkCast(e, p.GargoyleWake, at, config.GargoyleWakeTicks)
	if byHit {
		e.ImpactTick += config.GargoyleFirstHitTicks
	}
	e.gargoyleGrace = e.ImpactTick
	// First opening is never an immediate jump, even if a player backs away.
	e.gargoyleNextLeap = e.ImpactTick + 2*p.TickRate
}

func (w *World) stirGargoyle(e *Enemy) {
	if !e.gargoyleSleeping {
		return
	}
	e.State = p.GargoyleStone
	e.Velocity = p.Vec2{}
	var nearest, visible *Player
	nearestDistance, visibleDistance := float32(1e9), float32(1e9)
	for _, h := range w.Players {
		if h.RoomID != e.RoomID || h.Dead || h.Owner != 0 || h.Decoy {
			continue
		}
		gap := h.Position.Distance(e.Position)
		if gap < nearestDistance || gap == nearestDistance && (nearest == nil || h.ID < nearest.ID) {
			nearest, nearestDistance = h, gap
		}
		if gap <= config.GargoyleWakeRadius && (gap < visibleDistance || gap == visibleDistance && (visible == nil || h.ID < visible.ID)) && w.Dungeon.LineClear(e.Position, h.Position) {
			visible, visibleDistance = h, gap
		}
	}
	if nearest == nil {
		e.gargoyleAloneSince = 0
		return
	}
	if visible != nil {
		w.wakeGargoyle(e, visible.Position, false)
		return
	}
	// A final group of sleepers cannot hold a survivor hostage behind a door.
	// Only start the contiguous countdown when real living participants are in the room.
	for _, other := range w.Enemies {
		if other != e && !other.Dead && other.RoomID == e.RoomID && !other.gargoyleSleeping {
			e.gargoyleAloneSince = 0
			return
		}
	}
	if e.gargoyleAloneSince == 0 {
		e.gargoyleAloneSince = w.Tick
	}
	if w.Tick >= e.gargoyleAloneSince+config.GargoyleLastWait {
		w.wakeGargoyle(e, nearest.Position, false)
	}
}
func (w *World) updateGargoyle(e *Enemy, h *Player, dt float32) {
	if w.Tick < e.gargoyleGrace || w.Tick < e.SwarmReadyTick {
		return
	}
	delta := h.Position.Sub(e.Position)
	d := delta.Length()
	e.Aim = h.Position
	canSee := w.Dungeon.LineClear(e.Position, h.Position)
	if d <= config.GargoyleWingReach && canSee && e.AttackCooldown <= 0 {
		e.StrikeDirection = delta.Normalize()
		w.beginDarkCast(e, p.GargoyleWing, h.Position, config.GargoyleWingTicks)
		return
	}
	if d >= 3.3 && d <= 7.25 && canSee && w.Tick >= e.gargoyleNextLeap && e.RootUntil <= w.Time {
		// Lock the endpoint in advance. A hero can escape; neither changing target
		// nor crowd separation can steer a charged jump through a pillar/threshold.
		at := e.Position
		for i := 1; i <= 16; i++ {
			point := e.Position.Add(delta.Mul(float32(i) / 16))
			if !w.gargoyleSite(w.Dungeon.Room(e.RoomID), point, e.Radius) {
				break
			}
			at = point
		}
		if at.Distance(e.Position) >= 2.8 {
			w.beginDarkCast(e, p.GargoyleLeap, at, config.GargoyleLeapTicks)
			e.gargoyleFrom = e.Position
			e.StrikeDirection = at.Sub(e.Position).Normalize()
			e.gargoyleNextLeap = w.Tick + 8*p.TickRate
			return
		}
	}
	e.State = p.GargoyleProwl
	if d < 1.6 {
		e.Velocity = p.Vec2{}
		return
	}
	speed := config.Monsters[e.Kind].Speed
	if e.SlowUntil > w.Time {
		speed *= .5
	}
	w.advanceMelee(e, delta.Normalize(), speed, dt)
}

func (w *World) resolveGargoyle(e *Enemy) {
	if e.State == p.GargoyleLeap && w.Tick > e.ImpactTick-config.GargoyleFlightTicks {
		f := min(float32(1), float32(w.Tick-(e.ImpactTick-config.GargoyleFlightTicks))/config.GargoyleFlightTicks)
		goal := e.gargoyleFrom.Add(e.SwarmPoint.Sub(e.gargoyleFrom).Mul(f))
		if e.RootUntil > w.Time || !w.gargoyleSite(w.Dungeon.Room(e.RoomID), goal, e.Radius) {
			e.SwarmPoint = e.Position
			e.gargoyleFrom = e.Position
		} else {
			e.Position = w.moveEnemy(e, goal.Sub(e.Position))
		}
	}
	if e.State == p.GargoyleLeap {
		e.Aim = e.Position.Add(e.StrikeDirection)
	}
	if w.Tick < e.ImpactTick {
		return
	}
	state := e.State
	if state == p.GargoyleWing || state == p.GargoyleLeap {
		for _, h := range w.targets() {
			if h.Dead || h.RoomID != e.RoomID || !w.Dungeon.LineClear(e.Position, h.Position) {
				continue
			}
			delta := h.Position.Sub(e.Position)
			n := delta.Length()
			amount := e.Damage
			if state == p.GargoyleWing {
				if n > config.GargoyleWingReach || n > .05 && delta.Normalize().Dot(e.StrikeDirection) < .20 {
					continue
				}
			} else {
				if n > config.GargoyleImpactRadius {
					continue
				}
				amount *= 1.24
			}
			w.enemyHitAlong(e.ID, h, amount, delta.Normalize())
		}
	}
	if state == p.GargoyleLeap {
		w.beginDarkCast(e, p.GargoyleLand, e.Aim, config.GargoyleLandTicks)
		return
	}
	e.State = p.GargoyleProwl
	e.ImpactTick = 0
	e.PhaseTick = w.Tick
	e.AttackCooldown = .86
	e.SwarmReadyTick = w.Tick + 5
}
