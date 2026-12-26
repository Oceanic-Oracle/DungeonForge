package simulation

import (
	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"math"
)

func (e *Enemy) fusing() bool {
	return e.Kind == protocol.ExplodingSkull && e.ImpactTick != 0 && !e.Dead
}

// A committed flight may stop at an obstruction but never slide around it.
func (w *World) flightEnd(e *Enemy, delta protocol.Vec2) protocol.Vec2 {
	n := max(1, int(math.Ceil(float64(delta.Length()/.08))))
	last := e.Position
	for i := 1; i <= n; i++ {
		next := e.Position.Add(delta.Mul(float32(i) / float32(n)))
		if !w.Dungeon.CanOccupy(next, e.Radius) {
			break
		}
		last = next
	}
	return last
}

func (w *World) aimSwarm(e *Enemy, p *Player) {
	left := float32(e.ImpactTick-w.Tick) * config.FixedDelta
	velocity := p.Velocity
	short := shortSpring(e)
	if short && velocity.Length() > config.PlayerSpeed {
		velocity = velocity.Normalize().Mul(config.PlayerSpeed)
	}
	delta := p.Position.Add(velocity.Mul(left)).Sub(e.Position)
	dir := delta.Normalize()
	if dir == (protocol.Vec2{}) {
		dir = e.Aim.Sub(e.Position).Normalize()
	}
	if dir == (protocol.Vec2{}) {
		dir.Y = 1
	}
	e.StrikeDirection = dir
	e.Aim = e.Position.Add(dir)
	distance := float32(config.RatFlightDistance)
	if e.Kind == protocol.ExplodingSkull {
		distance = min(config.SkullFlightDistance, max(0, delta.Length()-.15))
	} else if short {
		// Stop at body contact. Never extend the announced segment after commitment.
		distance = min(config.RatFlightDistance*config.RatShortFlightTicks/config.RatFlightTicks,
			max(0, delta.Length()-config.PlayerRadius-e.Radius+.001))
	}
	e.SwarmPoint = w.flightEnd(e, dir.Mul(distance))
}

func shortSpring(e *Enemy) bool {
	return e.Kind == protocol.BoneRat && e.ImpactTick == e.PhaseTick+config.RatWindupTicks+config.RatShortFlightTicks
}

func (w *World) updateSwarm(e *Enemy, p *Player, dt float32) {
	if e.State == "recover" && w.Tick < e.PhaseTick+5 {
		return
	}
	delta := p.Position.Sub(e.Position)
	skull := e.Kind == protocol.ExplodingSkull
	d := delta.Length()
	reach, ticks, state := float32(config.RatReach), uint64(config.RatBiteTicks), "bite"
	if !skull {
		if e.retreatTarget != p.ID || e.retreatTick+1 != w.Tick {
			e.retreatTicks = 0
		}
		e.retreatTarget, e.retreatTick = p.ID, w.Tick
		if p.Velocity.Dot(delta.Normalize()) > 2.6 {
			e.retreatTicks++
		} else {
			e.retreatTicks = 0
		}
		if e.retreatTicks > 0 && d < 1.6 && d >= config.PlayerRadius+e.Radius-.001 {
			// Keep pursuing for two samples instead of committing to a stationary bite.
			reach = 0
			if e.retreatTicks >= 3 {
				reach, ticks, state = 1.6, config.RatWindupTicks+config.RatShortFlightTicks, "spring"
			}
		} else if e.retreatTicks >= 3 && d >= 1.6 && d <= config.RatPounceReach {
			predicted := delta.Add(p.Velocity.Mul((config.RatWindupTicks + config.RatFlightTicks) * config.FixedDelta))
			path := min(config.RatFlightDistance, predicted.Length()-config.PlayerRadius-e.Radius)
			if w.flightEnd(e, predicted.Normalize().Mul(path)).Distance(e.Position) >= 1 {
				reach, ticks, state = config.RatPounceReach, config.RatWindupTicks+config.RatFlightTicks, "spring"
			}
		}
	}
	if skull {
		reach, ticks, state = config.SkullTrigger, config.SkullWindupTicks, "track"
	}
	ready := w.Tick >= e.SwarmReadyTick
	if skull {
		for _, a := range w.Enemies {
			if a != e && a.RoomID == e.RoomID && a.fusing() && w.Tick < a.PhaseTick+9 {
				ready = false
			}
		}
		// Do not just trail behind the rats: stalk the runner's next lane,
		// but commit and stop tracking on the original fuse schedule.
		if d > reach && d < 8 && p.Velocity.Length() > 1 {
			lead := p.Velocity.Normalize().Mul(min(2.4, p.Velocity.Length()*.50))
			goal := w.Dungeon.Move(p.Position, lead, e.Radius)
			if w.Dungeon.LineClear(e.Position, goal) {
				delta = goal.Sub(e.Position)
			}
		}
	} else if d < 9 {
		if !ready && w.Tick+6 < e.SwarmReadyTick {
			delta = delta.Normalize().Mul(d - 1.38)
		}
		rank, count := 0, 0
		for _, a := range w.Enemies {
			if a.Dead || a.Kind != e.Kind || a.RoomID != e.RoomID || a.TargetID != p.ID {
				continue
			}
			count++
			if a.ID < e.ID {
				rank++
			}
			if a != e && a.ImpactTick != 0 && w.Tick < a.PhaseTick+3 {
				ready = false
			}
		}
		if count > 1 && (!ready || d > reach) {
			angle := 2 * math.Pi * float64(rank) / float64(count)
			offset := protocol.Vec2{X: float32(math.Cos(angle)), Y: float32(math.Sin(angle))}.Mul(.94)
			if d > 3.2 {
				// Use opposite wings of the approach, not the same point
				// behind a runner. Close to prey, reform the old bite ring.
				heading := p.Velocity.Normalize()
				if p.Velocity.Length() < 1 {
					heading = delta.Normalize()
				}
				wing := float32(0)
				if rank%3 == 0 {
					wing = -1
				} else if rank%3 == 1 {
					wing = 1
				}
				spread := min(2.7, (d-2)*.62)
				offset = heading.Perp().Mul(wing * spread).Add(heading.Mul(min(1.7, p.Velocity.Length()*.32)))
			}
			goal := w.Dungeon.Move(p.Position, offset, e.Radius)
			if w.Dungeon.LineClear(e.Position, goal) {
				delta = goal.Sub(e.Position)
				// Walk around the target instead of cutting through the occupied centre.
				out := e.Position.Sub(p.Position).Normalize()
				if e.Position.Distance(p.Position) < 1.18 && delta.Dot(out) < -.18 {
					side := out.Perp()
					if side.Dot(delta) < 0 {
						side = side.Mul(-1)
					}
					delta = side
				}
			}
		}
	}
	speed := config.Monsters[e.Kind].Speed
	if skull {
		speed = min(speed, e.Velocity.Length()+18*dt)
	}
	e.State = "move"
	e.Velocity = protocol.Vec2{}
	if e.Position.Distance(p.Position) <= reach && w.Dungeon.LineClear(e.Position, p.Position) {
		if ready {
			e.State = state
			e.PhaseTick = w.Tick
			e.ImpactTick = w.Tick + ticks
			w.aimSwarm(e, p)
			if state == "bite" {
				e.SwarmPoint = e.Position.Add(e.StrikeDirection.Mul(config.RatReach))
			}
			return
		}
		if skull {
			return
		}
	}
	if e.SlowUntil > w.Time {
		speed = min(speed, config.Monsters[e.Kind].Speed*.5)
	}
	if !skull && d < 1.8 && delta.Dot(p.Position.Sub(e.Position)) > 0 {
		speed = min(speed, max(1.5, (d-.83)*9+max(0, p.Velocity.Dot(delta.Normalize()))))
	}
	if delta.Length() < .08 {
		return
	}
	old := e.Position
	w.advanceMelee(e, delta.Normalize(), min(speed, delta.Length()/dt), dt)
	if dt > 0 {
		e.Velocity = e.Position.Sub(old).Mul(1 / dt)
	}
	e.Aim = p.Position
}

func (w *World) recoverRat(e *Enemy) {
	e.ImpactTick = 0
	e.State = "recover"
	e.PhaseTick = w.Tick
	e.Velocity = protocol.Vec2{}
	e.SwarmReadyTick = w.Tick + config.SwarmRecoveryTicks
}

func (w *World) resolveSwarmAttacks() {
	for _, e := range w.Enemies {
		if e.Dead || e.ImpactTick == 0 || (e.Kind != protocol.BoneRat && e.Kind != protocol.ExplodingSkull) {
			continue
		}
		p := w.Players[e.TargetID]
		if p == nil {
			p = w.Ghosts[e.TargetID]
		}
		left := e.ImpactTick - w.Tick
		rat := e.Kind == protocol.BoneRat
		if rat && (p == nil || p.Dead) {
			w.recoverRat(e)
			continue
		}
		if rat && e.State == "bite" {
			if left == 0 {
				d := p.Position.Sub(e.Position)
				if d.Length() <= config.RatReach && d.Dot(e.StrikeDirection) >= 0 && w.Dungeon.LineClear(e.Position, p.Position) {
					w.enemyHit(e.ID, p, e.Damage)
				}
				w.recoverRat(e)
			}
			continue
		}
		if !rat && e.State == "track" {
			if p != nil && !p.Dead && w.Tick > e.PhaseTick {
				old := e.Position
				offset := p.Position.Sub(old)
				if e.RootUntil <= w.Time {
					step := min(max(0, offset.Length()-.65), 3*config.FixedDelta)
					if e.SlowUntil > w.Time {
						step *= .5
					}
					e.Position = w.flightEnd(e, offset.Normalize().Mul(step))
				}
				e.Velocity = e.Position.Sub(old).Mul(protocol.TickRate)
				w.aimSwarm(e, p)
			}
			if left <= config.SkullWindupTicks-config.SkullTrackTicks {
				e.State = "fuse"
				e.Velocity = protocol.Vec2{}
			}
		}
		flight := uint64(config.SkullFlightTicks)
		if rat {
			flight = config.RatFlightTicks
			if shortSpring(e) {
				flight = config.RatShortFlightTicks
			}
		}
		// A root or slow may shorten the announced segment. Recalculate
		// before takeoff too, so the floor marker never promises an unreachable hit.
		distance := e.Position.Distance(e.SwarmPoint)
		limit := float32(config.RatFlightDistance) / config.RatFlightTicks
		if !rat {
			limit = config.SkullFlightDistance / config.SkullFlightTicks
		}
		capacity := func(at float32) float32 {
			if at < e.RootUntil {
				return 0
			}
			if at < e.SlowUntil {
				return limit * .5
			}
			return limit
		}
		if e.RootUntil > w.Time || e.SlowUntil > w.Time {
			budget := float32(0)
			for n := uint64(0); n < min(left+1, flight); n++ {
				budget += capacity(float32(e.ImpactTick-n) * config.FixedDelta)
			}
			if budget < distance {
				distance = budget
				e.SwarmPoint = e.Position.Add(e.StrikeDirection.Mul(distance))
			}
		}
		if rat && left == flight && !shortSpring(e) {
			// Keep the committed heading. Spread the predicted remaining approach over the arc.
			along := p.Position.Sub(e.Position).Dot(e.StrikeDirection)
			if along >= 0 && p.Position.Distance(e.Position) < config.PlayerRadius+e.Radius+1 {
				if p.Position.Distance(e.Position) <= config.RatReach && w.Dungeon.LineClear(e.Position, p.Position) {
					w.enemyHit(e.ID, p, e.Damage)
				}
				w.recoverRat(e)
				continue
			}
			travel := along + max(0, p.Velocity.Dot(e.StrikeDirection))*float32(flight)*config.FixedDelta - config.PlayerRadius - e.Radius
			if travel >= 1 && travel < distance {
				e.SwarmPoint = e.Position.Add(e.StrikeDirection.Mul(travel))
			}
		}
		if left >= flight {
			continue
		}
		old := e.Position
		step := min(capacity(w.Time), distance/float32(left+1))
		if rat {
			e.State = "pounce"
		} else {
			e.State = "dive"
		}
		// Clip the segment at first body contact, including allies of the target.
		if rat {
			for _, hero := range w.targets() {
				if hero.Dead {
					continue
				}
				d := hero.Position.Sub(old)
				along := d.Dot(e.StrikeDirection)
				radius := config.PlayerRadius + e.Radius
				disc := radius*radius - d.Dot(d) + along*along
				if along >= 0 && disc >= 0 {
					step = min(step, max(0, along-float32(math.Sqrt(float64(disc)))))
				}
			}
		}
		e.Position = w.flightEnd(e, e.StrikeDirection.Mul(step))
		if old.Distance(e.Position)+.001 < step {
			e.SwarmPoint = e.Position
		}
		e.Velocity = e.Position.Sub(old).Mul(protocol.TickRate)
		e.Aim = e.Position.Add(e.StrikeDirection)
		if rat {
			hit := combat.SegmentCircle(old, e.Position, p.Position, config.PlayerRadius+e.Radius+.00001) && w.Dungeon.LineClear(e.Position, p.Position)
			if hit {
				w.enemyHit(e.ID, p, e.Damage)
			}
			if hit || step == 0 || left == 0 || e.Position.Distance(e.SwarmPoint) < .001 {
				w.recoverRat(e)
			}
			continue
		}
		if left != 0 {
			continue
		}
		e.Dead = true
		e.State = "exploded"
		e.HP = 0
		e.Velocity = protocol.Vec2{}
		for _, target := range w.targets() {
			if !target.Dead && e.Position.Distance(target.Position) <= config.BlastRadius && w.Dungeon.LineClear(e.Position, target.Position) {
				d := e.Position.Distance(target.Position)
				falloff := max(0, (d-config.BlastCore)/(config.BlastRadius-config.BlastCore))
				w.enemyHit(e.ID, target, e.Damage*(1-.5*falloff))
			}
		}
	}
}
