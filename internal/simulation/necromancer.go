package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"sort"
)

func skeleton(k p.EnemyKind) bool {
	switch k {
	case p.SkeletonWarrior, p.SkeletonCleric, p.SkeletonArcher, p.Spearman, p.Shieldbearer:
		return true
	}
	return false
}

func (w *World) validRemains(e, c *Enemy) bool {
	return c.edibleBy(e) && e.Position.Distance(c.Position) <= 12 && w.Dungeon.LineClear(e.Position, c.Position)
}

// A dead minion may fuel a blast, never a second resurrection.
func (w *World) graveTarget(e *Enemy, h *Player) (*Enemy, string) {
	var corpse *Enemy
	best := float32(1e6)
	kind := ""
	for _, c := range w.Enemies {
		if !w.validRemains(e, c) {
			continue
		}
		score := c.Position.Distance(h.Position)
		action := p.RaiseDead
		if score <= config.CorpseBlastRadius && w.Dungeon.LineClear(c.Position, h.Position) {
			action = p.CorpseBlast
		} else if c.raisedBy != 0 || c.golemShard || !skeleton(c.Kind) {
			continue
		}
		if score < best || score == best && (corpse == nil || c.ID < corpse.ID) {
			corpse, best, kind = c, score, action
		}
	}
	return corpse, kind
}

func (w *World) beginDarkCast(e *Enemy, state string, at p.Vec2, ticks uint64) {
	e.State, e.PhaseTick, e.ImpactTick = state, w.Tick, w.Tick+ticks
	e.Velocity = p.Vec2{}
	e.Aim, e.SwarmPoint = at, at
	if e.Kind == p.Necromancer {
		e.healStartHP = e.HP + e.boneShield
	}
}

func (w *World) updateNecromancer(e *Enemy, h *Player, dt float32) {
	e.Velocity = p.Vec2{}
	if w.Tick < e.SwarmReadyTick {
		return
	}
	e.Aim = h.Position
	if e.HealCooldown <= 0 {
		if c, state := w.graveTarget(e, h); c != nil {
			duration := uint64(config.RaiseTicks)
			if state == p.CorpseBlast {
				duration = config.BlastTicks
			}
			e.HealTargetID = c.ID
			e.HealCooldown = 2.25
			w.beginDarkCast(e, state, c.Position, duration)
			return
		}
	}
	offset := h.Position.Sub(e.Position)
	dist := offset.Length()
	dir := offset.Normalize()
	visible := w.Dungeon.LineClear(e.Position, h.Position)
	if visible && dist <= config.DrainRange && e.HP < e.MaxHP && e.StunCooldown <= 0 {
		e.StunCooldown = 4.1
		e.nextDrain = w.Tick + config.DrainWindup
		w.beginDarkCast(e, p.LifeDrain, h.Position, config.DrainTicks)
		return
	}
	if visible && dist <= config.SickleReach && e.AttackCooldown <= 0 {
		e.AttackCooldown = 1.45
		w.beginDarkCast(e, p.SickleCast, w.lanePoint(h, min(.55, .22+dist/25)), config.SickleCastTicks)
		return
	}
	side := dir.Perp()
	if (uint64(e.ID)+w.Tick/90)%2 == 0 {
		side = side.Mul(-1)
	}
	switch {
	case !visible:
		dir = dir.Add(side.Mul(.65)).Normalize()
	case dist < 7:
		dir = side.Mul(.4).Sub(dir).Normalize()
	case dist <= 10:
		// Keep a frontliner between the caster and its target.
		var guard *Enemy
		for _, m := range w.Enemies {
			if m.RoomID == e.RoomID && !m.Dead && (m.Kind == p.SkeletonWarrior || m.Kind == p.Spearman) && (guard == nil || m.ID < guard.ID) {
				guard = m
			}
		}
		dir = side.Mul(.45)
		if guard != nil {
			rear := guard.Position.Sub(h.Position).Normalize().Mul(8.5).Add(h.Position)
			if rear.Distance(e.Position) > 1 {
				dir = rear.Sub(e.Position).Normalize()
			}
		}
	}
	speed := config.Monsters[e.Kind].Speed
	if e.SlowUntil > w.Time {
		speed *= .5
	}
	e.State = "move"
	w.advanceMelee(e, dir, speed, dt)
}

// Finish after projectile and melee hits. An interrupt on the last tick wins,
// and simultaneous corpse users cannot consume the same body twice.
func (w *World) resolveDarkCasts() {
	if e := w.mimic; e != nil && e.captive != nil && e.State != p.MimicSwallow {
		w.releaseCaptive(e)
	}
	var active []*Enemy
	for _, e := range w.Enemies {
		if !e.Dead && e.ImpactTick != 0 && (e.Kind == p.Necromancer || e.Kind == p.Mimic || e.Kind == p.Gargoyle) {
			active = append(active, e)
		}
	}
	if len(active) == 0 {
		return
	}
	sort.Slice(active, func(i, j int) bool { return active[i].ID < active[j].ID })
	for _, e := range active {
		if e.Dead || e.ImpactTick == 0 {
			continue
		}
		if e.Kind == p.Gargoyle {
			w.resolveGargoyle(e)
			continue
		}
		if e.Kind == p.Mimic {
			w.resolveMimic(e)
			continue
		}
		switch e.State {
		case p.RaiseDead, p.CorpseBlast:
			c := w.Enemies[e.HealTargetID]
			if !w.validRemains(e, c) || e.State == p.RaiseDead && (c.raisedBy != 0 || c.golemShard || !skeleton(c.Kind)) {
				e.interrupt(w.Tick)
				continue
			}
			if w.Tick < e.ImpactTick {
				continue
			}
			c.consumed = true
			if e.State == p.RaiseDead {
				m := w.spawnEnemy(w.Dungeon.Room(e.RoomID), dungeon.Spawn{Kind: c.Kind, Position: c.Position})
				m.HP, m.raisedBy = m.MaxHP*.7, e.ID
				m.State, m.PhaseTick = p.Emerging, w.Tick
			} else {
				for _, h := range w.targets() {
					if !h.Dead && h.RoomID == e.RoomID && h.Position.Distance(c.Position) <= config.CorpseBlastRadius && w.Dungeon.LineClear(c.Position, h.Position) {
						w.enemyHitAlong(e.ID, h, config.CorpseBlastDamage, h.Position.Sub(c.Position).Normalize())
					}
				}
			}
		case p.LifeDrain:
			h := w.undeadTarget(e.TargetID)
			if h == nil || h.Dead || h.RoomID != e.RoomID || h.Position.Distance(e.Position) > config.DrainRange || !w.Dungeon.LineClear(e.Position, h.Position) {
				e.interrupt(w.Tick)
				continue
			}
			e.Aim = h.Position
			if w.Tick >= e.nextDrain {
				before := h.Resources.HP
				w.enemyHit(e.ID, h, config.DrainDamage)
				if e.Dead || e.State != p.LifeDrain {
					continue
				}
				healed := min(e.MaxHP-e.HP, before-h.Resources.HP)
				e.HP += healed
				e.healStartHP += healed
				e.nextDrain += config.DrainInterval
			}
			if w.Tick < e.ImpactTick {
				continue
			}
		case p.SickleCast:
			if w.Tick < e.ImpactTick {
				continue
			}
			delta := e.Aim.Sub(e.Position)
			q := w.spawnProjectile(p.SoulSickle, e.ID, true, e.Position, delta, config.SickleSpeed, e.Damage, config.SickleRadius, config.SickleLife)
			q.Height = 1.03
			q.sickle = &sickleFlight{reach: min(config.SickleReach+1, max(5, delta.Length()+2.25)), hits: make(map[*Player]bool)}
		}
		if e.Dead {
			continue
		}
		e.State, e.PhaseTick, e.ImpactTick, e.HealTargetID, e.SwarmReadyTick = e.State+"_end", w.Tick, 0, 0, w.Tick+5
	}
}

func (w *World) dismissRaised(owner *Enemy) {
	for _, m := range w.Enemies {
		if m.raisedBy == owner.ID && !m.Dead {
			m.interrupt(w.Tick)
			m.HP, m.Dead, m.State, m.PhaseTick = 0, true, "dead", w.Tick
			if m.Brain != nil {
				m.Brain.Kill()
			}
		}
	}
}
