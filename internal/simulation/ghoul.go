package simulation

import (
	"sort"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func (w *World) updateUndead(e *Enemy, h *Player, dt float32) {
	e.Velocity = p.Vec2{}
	if w.Tick < e.SwarmReadyTick {
		return
	}
	goal := h.Position
	var food *Enemy
	if e.Kind == p.Ghoul && e.HP <= e.MaxHP*.65 && e.HealCooldown <= 0 && e.TauntUntil <= w.Time {
		food = w.ghoulFood(e)
		if food != nil {
			goal = food.Position
		}
	}
	e.Aim = goal
	distance := goal.Distance(e.Position)
	dir := goal.Sub(e.Position).Normalize()
	if dir == (p.Vec2{}) {
		dir = p.Vec2{Y: 1}
	}
	begin := func(state string, ticks uint64) {
		e.State, e.PhaseTick, e.ImpactTick = state, w.Tick, w.Tick+ticks
		e.StrikeDirection = dir
	}
	if food != nil && distance <= 1.35 {
		e.HealTargetID = food.ID
		e.HealCooldown = 5
		begin("devour", config.GhoulDevourTicks)
		return
	}
	if food == nil && w.Dungeon.LineClear(e.Position, goal) {
		if e.Kind == p.Ghoul && w.Time >= e.LungeReadyAt && distance <= 6 && e.RootUntil <= w.Time && !w.meleeLaneBusy(e, h) {
			e.SwarmPoint = goal
			e.LungeReadyAt = w.Time + 8
			begin("bite_ready", config.GhoulWindup+config.GhoulFlight)
			return
		}
		if distance < 1.6 {
			if e.AttackCooldown <= 0 {
				if e.Kind == p.Ghoul {
					begin("claw", config.GhoulClawTicks)
				} else {
					begin("maul", 16)
				}
			} else {
				e.State = "recover"
			}
			return
		}
	}
	// A hunter cuts across a stride before entering bite range. It
	// cannot steer its old, timed bite after the telegraph locks.
	if e.Kind == p.Ghoul && food == nil && h.Velocity.Length() > 1 && distance > 3.1 {
		lead := h.Velocity.Normalize().Mul(min(2.5, h.Velocity.Length()*.55))
		cross := w.Dungeon.Move(h.Position, lead, e.Radius)
		if w.Dungeon.LineClear(e.Position, cross) {
			dir = cross.Sub(e.Position).Normalize()
			e.Aim = cross
		}
	}
	e.State = "move"
	speed := config.Monsters[e.Kind].Speed
	if e.SlowUntil > w.Time {
		speed *= .5
	}
	w.advanceMelee(e, dir, speed, dt)
}

// Only visible enemy remains can be eaten. A dead zombie leaves the
// player's revivable body, and spirits and explosive skulls disperse.
func (c *Enemy) edibleBy(e *Enemy) bool {
	if c == nil || !c.Dead || c.consumed || c.RoomID != e.RoomID {
		return false
	}
	switch c.Kind {
	case p.BoneRat, p.Ghoul, p.Spearman, p.Shieldbearer, p.SkeletonWarrior, p.SkeletonArcher, p.SkeletonCleric:
		return true
	}
	return false
}

func (w *World) ghoulFood(e *Enemy) *Enemy {
	var food *Enemy
	best := float32(5)
	for _, c := range w.Enemies {
		if !c.edibleBy(e) {
			continue
		}
		d := c.Position.Distance(e.Position)
		if d > best || d == best && food != nil && c.ID > food.ID || !w.Dungeon.LineClear(e.Position, c.Position) {
			continue
		}
		food, best = c, d
	}
	return food
}

func (w *World) undeadTarget(id p.EntityID) *Player {
	if h := w.Players[id]; h != nil {
		return h
	}
	return w.Ghosts[id]
}

// Follow a continuous stride during the crouch. A dash breaks tracking.
// Aim remembers the last observed position, SwarmPoint is the visible landing mark.
func (w *World) trackBite(e *Enemy) {
	h := w.undeadTarget(e.TargetID)
	if h == nil || h.Dead || h.Position.Distance(e.Aim) > .8 || !w.Dungeon.LineClear(e.Position, h.Position) {
		return
	}
	e.Aim = h.Position
	// Ramp up to 0.30 s of lead, then leave 13 ticks for a change of direction.
	lead := h.Velocity.Mul(.30 * float32(w.Tick-e.PhaseTick) / config.GhoulTrackTicks)
	if lead.Length() > 1.56 {
		lead = lead.Normalize().Mul(1.56)
	}
	point := w.Dungeon.Move(h.Position, lead, config.PlayerRadius)
	delta := point.Sub(e.Position)
	if delta.Length() > 7 {
		point = e.Position.Add(delta.Normalize().Mul(7))
	}
	if !w.Dungeon.LineClear(e.Position, point) {
		return
	}
	e.SwarmPoint = point
	if delta.Length() > .001 {
		e.StrikeDirection = delta.Normalize()
	}
}

// Resolve after projectiles. Damage on the final tick can interrupt a meal.
// Two ghouls reaching one corpse simultaneously cannot both eat it.
func (w *World) resolveUndead() {
	var active []*Enemy
	for _, e := range w.Enemies {
		if !e.Dead && e.ImpactTick != 0 && (e.Kind == p.Ghoul || e.Kind == p.Zombie) {
			active = append(active, e)
		}
	}
	if len(active) == 0 {
		return
	}
	sort.Slice(active, func(i, j int) bool { return active[i].ID < active[j].ID })
	for _, e := range active {
		switch e.State {
		case "devour":
			c := w.Enemies[e.HealTargetID]
			if !c.edibleBy(e) || c.Position.Distance(e.Position) > 1.5 || !w.Dungeon.LineClear(e.Position, c.Position) {
				e.interrupt(w.Tick)
				continue
			}
			if w.Tick < e.ImpactTick {
				continue
			}
			c.consumed = true
			e.HP = min(e.MaxHP, e.HP+24)
			e.HealTargetID = 0
		case "bite_ready", "leap":
			if w.Tick <= e.PhaseTick+config.GhoulTrackTicks {
				w.trackBite(e)
			}
			if w.Tick <= e.PhaseTick+config.GhoulWindup {
				continue
			}
			e.State = "leap"
			old := e.Position
			if e.RootUntil <= w.Time {
				step := max(0, e.SwarmPoint.Sub(old).Dot(e.StrikeDirection)-e.Radius-config.PlayerRadius)
				remaining := float32(max(e.ImpactTick, w.Tick) - w.Tick + 1)
				e.Position = w.flightEnd(e, e.StrikeDirection.Mul(min(step/remaining, 6.0/config.GhoulFlight)))
			}
			e.Velocity = e.Position.Sub(old).Mul(p.TickRate)
			e.Aim = e.Position.Add(e.StrikeDirection)
			if w.Tick < e.ImpactTick {
				continue
			}
			w.undeadHit(e, true)
		case "claw", "claw_return", "maul":
			if w.Tick < e.ImpactTick {
				continue
			}
			w.undeadHit(e, false)
			if e.State == "claw" {
				e.State, e.PhaseTick, e.ImpactTick = "claw_return", w.Tick, w.Tick+config.GhoulReturnTicks
				continue
			}
		}
		recovery := "recover"
		switch e.State {
		case "leap":
			recovery = "land"
		case "claw_return":
			recovery = "rake_end"
		}
		e.State, e.PhaseTick, e.ImpactTick = recovery, w.Tick, 0
		e.SwarmReadyTick = w.Tick + 13
		e.AttackCooldown = 1.1
		e.Velocity = p.Vec2{}
	}
}

func (w *World) undeadHit(e *Enemy, bite bool) {
	h := w.undeadTarget(e.TargetID)
	if h == nil || h.Dead || h.InvulnerableUntil > w.Time {
		return
	}
	delta := h.Position.Sub(e.Position)
	// Both claws sweep the telegraphed front arc. A sidestep past the
	// shoulder clears the strike, even if the hero is still in melee range.
	reach, minDot := float32(1.85), float32(0)
	if !bite && e.Kind == p.Ghoul {
		reach, minDot = 1.65, .57
	}
	distance := delta.Length()
	if distance > reach || delta.Dot(e.StrikeDirection) < minDot*distance || !w.Dungeon.LineClear(e.Position, h.Position) {
		return
	}
	if bite && h.Position.Distance(e.SwarmPoint) > config.GhoulBiteRadius {
		return
	}
	w.enemyHit(e.ID, h, e.Damage)
	if bite && h.Owner == 0 {
		w.applyCondition(h, p.Infection, e.ID, 45*p.TickRate)
	}
}
