package simulation

import (
	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"math"
)

type zone struct {
	protocol.Area
	guardian46         *guardian46State
	cleric46           *cleric46State
	ranger46           *rangerZone46
	nextVolley         uint64
	remaining          int
	damage, lastDamage float32
	owner              protocol.EntityID
	next, interval     float32
	healing            float32
}

func (w *World) immune(p *Player) bool {
	return p.ControlImmuneUntil > w.Time || p.AvatarUntil > w.Time || w.sanctified(p)
}
func (w *World) insideArea(a protocol.Area, pos protocol.Vec2) bool {
	return pos.Distance(a.Center) <= a.Radius && w.Dungeon.LineClear(a.Center, pos)
}

// Preserve the existing first-covering-field, non-stacking rule. Return
// that same zone so ordinary protection can be attributed to its caster.
func (w *World) sanctuaryAt(p *Player) *zone {
	for i := range w.Areas {
		a := &w.Areas[i]
		if a.Skill == protocol.Sanctuary && w.insideArea(a.Area, p.Position) {
			return a
		}
	}
	return nil
}
func (w *World) sanctified(p *Player) bool { return w.sanctuaryAt(p) != nil }
func (e *Enemy) interrupt(tick uint64) {
	if e.gargoyleSleeping {
		return
	}
	if e.Kind == protocol.PossessedKnight {
		e.PhaseTick = tick
		clear(e.knightHits)
	}
	if e.ImpactTick != 0 {
		e.ImpactTick = 0
		e.PhaseTick = tick
		e.SwarmReadyTick = tick + config.SwarmRecoveryTicks
	}
	e.AttackPending = false
	e.AttackStuns = false
	e.HealTargetID = 0
	if e.State != "stunned" {
		e.State = "move"
		e.StateLeft = 0
	}
	e.Velocity = protocol.Vec2{}
	if e.Brain != nil {
		e.Brain.Interrupt()
	}
}

// All Aegis sources confer the same protection. A shorter shield does not
// replace the active deadline or its owner; equal/greater deadlines retain
// the existing latest-grant ownership rule used by the castable Aegis.
func (h *Player) grantShield(caster *Player, skill protocol.SkillID, until float32) {
	if h.ShieldUntil <= until {
		h.ShieldUntil = until
		h.shieldCaster, h.shieldSkill = caster, skill
	}
}

func (w *World) applySkill(p *Player, id protocol.SkillID, dir, point protocol.Vec2) {
	stats := config.SkillStats(id, config.Classes[p.Class].Abilities[id], p.Upgrades)
	w.applySkillStats(p, id, dir, point, stats)
}

func (w *World) applySkillStats(p *Player, id protocol.SkillID, dir, point protocol.Vec2, a config.Ability) {
	if spec, ok := expandedSkills[id]; ok {
		spec.cast(w, p, id, dir, point, a)
		return
	}
	area := func(pos protocol.Vec2, radius, duration float32) {
		w.Areas = append(w.Areas, zone{Area: protocol.Area{Skill: id, Center: pos, Direction: dir, Radius: radius, Until: w.Time + duration}, owner: p.ID})
	}

	visible := func(pos protocol.Vec2) bool {
		return pos.Distance(p.Position) <= a.Radius && w.Dungeon.LineClear(p.Position, pos)
	}
	switch id {
	case protocol.Cleave, protocol.Shout, protocol.Wave:
		aim := dir
		if id == protocol.Cleave && a.Legendary {
			// A directionless cleave draws a full circle in both renderers.
			dir = protocol.Vec2{}
		}
		area(p.Position, a.Radius, .55)
		cast := len(w.Areas) - 1
		if id == protocol.Cleave {
			w.Areas[cast].CastTick = w.Tick
			w.Areas[cast].Path = []protocol.Vec2{aim}
		}
		if id == protocol.Shout {
			// Instant gameplay is unchanged; stamp the already-authoritative
			// contact tick on its cosmetic area for buffered foot animation.
			w.Areas[cast].CastTick = w.Tick
			for _, ally := range w.Players {
				if ally == p || (a.Legendary && !ally.Dead && visible(ally.Position)) {
					ally.HasteUntil = max(ally.HasteUntil, w.Time+a.Duration)
				}
			}
		}
		var pulse protocol.LightPulse
		if id == protocol.Wave {
			w.Areas[cast].CastTick = w.Tick
			pulse = protocol.LightPulse{Skill: id, Owner: p.ID, Tick: w.Tick, Center: p.Position}
			for _, ally := range w.Players {
				if !ally.Dead && visible(ally.Position) {
					if w.cleanse(ally) {
						pulse.Allies = append(pulse.Allies, protocol.LightContact{ID: ally.ID, At: ally.Position})
					}
				}
			}
		}
		hits := 0
		for _, e := range w.Enemies {
			if !e.targetable() || !visible(e.Position) {
				continue
			}
			delta := e.Position.Sub(p.Position)
			switch id {
			case protocol.Cleave:
				if a.Legendary || delta.Dot(dir) >= 0 {
					w.Areas[cast].Path = append(w.Areas[cast].Path, e.Position)
					w.skillDamage(e, a.Damage, p.ID, id)
					hits++
				}
			case protocol.Shout:
				if e.anchored() {
					e.Taunter = p.ID
					e.TauntUntil = w.Time + 5
					continue
				}
				e.interrupt(w.Tick)
				e.State = "stunned"
				e.StateLeft = max(e.StateLeft, a.Stun)
				e.Taunter = p.ID
				e.TauntUntil = w.Time + 5
				e.TargetID = p.ID
			case protocol.Wave:
				pulse.Foes = append(pulse.Foes, protocol.LightContact{ID: e.ID, At: e.Position})
				if e.anchored() {
					w.skillDamage(e, a.Damage, p.ID, id)
					continue
				}
				e.interrupt(w.Tick)
				w.skillDamage(e, a.Damage, p.ID, id)
				if !e.Dead && a.Stun > 0 {
					e.State = "stunned"
					e.StateLeft = max(e.StateLeft, a.Stun)
				}
				e.Position = w.moveEnemy(e, delta.Normalize().Mul(3))
			}
		}
		if id == protocol.Wave {
			w.lightPulses = append(w.lightPulses, pulse)
		}
		if hits >= 2 && a.Refund > 0 {
			p.Resources.Mana = min(p.Resources.MaxMana, p.Resources.Mana+a.Refund)
		}
	case protocol.Aegis:
		w.removeCondition(p, protocol.Slow)
		area(p.Position, a.Radius, .6)
		for _, ally := range w.Players {
			if !ally.Dead && (ally == p || visible(ally.Position)) {
				ally.grantShield(p, id, w.Time+a.Duration)
				if a.Legendary {
					w.cleanse(ally)
				}
			}
		}
	case protocol.Avatar:
		p.AvatarStart = w.Tick
		p.AvatarExtensions = 0
		p.AvatarUntil = w.Time + a.Duration
		p.TemporaryHP = a.TemporaryHP
		w.cleanse(p)
	case protocol.PowerShot, protocol.HolyFire:
		origin, h := weaponMuzzle(p.Position, dir, p.Class)
		if !w.Dungeon.LineClear(p.Position, origin) {
			origin = p.Position
		}
		if id == protocol.PowerShot {
			arrow := w.spawnProjectile(protocol.PowerArrow, p.ID, false, origin, dir, a.ProjectileSpeed, a.Damage, .28, 3)
			arrow.Height = h
			arrow.SlowDuration, arrow.SplashRadius, arrow.SplashDamage = a.SlowDuration, a.Radius, a.SplashDamage
		} else {
			p.holyFireUntil = w.Tick + 12
			bolt := w.spawnProjectile(protocol.FireBolt, p.ID, false, origin, dir, a.ProjectileSpeed, a.Damage, .21, 3)
			bolt.Height, bolt.BurnCount, bolt.SplashRadius = h, a.Count, a.Radius
		}
	case protocol.Snare:
		var oldest *Trap
		count := 0
		for _, t := range w.Traps {
			if !t.Hostile && t.OwnerID == p.ID && !t.Triggered {
				count++
				if oldest == nil || t.ID < oldest.ID {
					oldest = t
				}
			}
		}
		if count >= 2 {
			delete(w.Traps, oldest.ID)
		}
		key := w.newID()
		w.Traps[key] = &Trap{ID: key, OwnerID: p.ID, Position: p.Position, Life: a.Duration, Radius: a.Radius, RootDuration: a.RootDuration, SlowDuration: a.SlowDuration, RootAll: a.Legendary}
	case protocol.Rain:
		w.Areas = append(w.Areas, zone{Area: protocol.Area{Skill: id, CastTick: w.Tick, VolleyCount: a.Count, Center: point, Radius: a.Radius, Until: w.Time + a.Duration, StrongFinal: a.Legendary}, owner: p.ID, nextVolley: w.Tick + config.VolleyTicks, remaining: a.Count, damage: a.Damage, lastDamage: a.LastDamage})
	case protocol.Hunters:
		w.summonArchers(p, dir, a)
	case protocol.Heal:
		area(point, 1, .65)
	case protocol.Sanctuary:
		z := zone{Area: protocol.Area{Skill: id, CastTick: w.Tick, VolleyCount: a.Count, Center: point, Radius: a.Radius, Until: w.Time + a.Duration}, owner: p.ID, nextVolley: w.Tick + protocol.TickRate, remaining: a.Count, damage: a.Damage, healing: a.Healing}
		w.Areas = append(w.Areas, z)
		if a.Legendary {
			pulse := protocol.LightPulse{Skill: id, Owner: p.ID, Tick: w.Tick, Center: point, Grant: true}
			for _, ally := range w.Players {
				if !ally.Dead && w.insideArea(z.Area, ally.Position) {
					pulse.Allies = append(pulse.Allies, protocol.LightContact{ID: ally.ID, At: ally.Position})
					ally.Resources.Mana = min(ally.Resources.MaxMana, ally.Resources.Mana+a.ManaBonus)
					ally.grantShield(p, id, w.Time+a.ShieldDuration)
				}
			}
			w.lightPulses = append(w.lightPulses, pulse)
		}
	}
}

func (w *World) updateSkills(dt float32) {
	for _, p := range w.Players {
		w.tickIgnition(p)
		if p.holyFireUntil <= w.Tick {
			p.holyFireUntil = 0
		}
		if p.AvatarUntil <= w.Time {
			p.TemporaryHP = 0
		}
	}
	for _, e := range w.Enemies {
		if !e.Dead && e.BurnRemaining > 0 && w.Tick >= e.NextBurn {
			w.skillDamage(e, config.BurnDamage, e.Burner, protocol.HolyFire)
			e.BurnRemaining--
			e.NextBurn += protocol.TickRate
		}
	}
	// Tick in place before compacting: a damage reaction may consume another
	// skill's ward, so copying a zone before its last reaction would restore
	// already spent charges. Zones spawned during the update tick next frame.
	startLen := len(w.Areas)
	alive := make([]bool, startLen)
	for i := 0; i < startLen && i < len(w.Areas); i++ {
		a := &w.Areas[i]
		if spec, ok := expandedSkills[a.Skill]; ok && spec.tick != nil {
			alive[i] = spec.tick(w, a, dt)
			continue
		}
		var pulse protocol.LightPulse
		if a.Skill == protocol.Sanctuary {
			pulse = protocol.LightPulse{Skill: a.Skill, Owner: a.owner, Tick: w.Tick, Center: a.Center}
			for _, p := range w.Players {
				if p.Dead || !w.insideArea(a.Area, p.Position) {
					continue
				}
				w.cleanse(p)
				if w.Tick >= a.nextVolley {
					pulse.Allies = append(pulse.Allies, protocol.LightContact{ID: p.ID, At: p.Position})
					w.restoreHP(w.contributor(a.owner), p, a.healing, a.Skill)
				}
			}
		}
		if a.Skill == protocol.Rain || a.Skill == protocol.Sanctuary {
			if w.Tick >= a.nextVolley {
				damage := a.damage
				if a.Skill == protocol.Rain && a.remaining == 1 {
					damage = a.lastDamage
				}
				for _, e := range w.Enemies {
					if e.targetable() && w.insideArea(a.Area, e.Position) {
						if a.Skill == protocol.Sanctuary {
							pulse.Foes = append(pulse.Foes, protocol.LightContact{ID: e.ID, At: e.Position})
						}
						w.skillDamage(e, damage, a.owner, a.Skill)
					}
				}
				if a.Skill == protocol.Rain {
					a.nextVolley += config.VolleyTicks
				} else {
					w.lightPulses = append(w.lightPulses, pulse)
					a.nextVolley += protocol.TickRate
				}
				a.remaining--
			}
			if a.remaining > 0 {
				alive[i] = true
			}
			continue
		}
		if a.Skill == protocol.Dash && w.Time+.0001 >= a.next {
			for _, e := range w.Enemies {
				if e.targetable() && w.onDashPath(a.Path, e.Position) {
					w.skillDamage(e, config.TrailDamage, a.owner, a.Skill)
				}
			}
			a.next += a.interval
		}
		if a.Until > w.Time+.0001 {
			alive[i] = true
		}
	}
	// Boss defeat can deliberately clear every active area during damage.
	if len(w.Areas) >= startLen {
		keep := w.Areas[:0]
		for i, a := range w.Areas {
			if i >= startLen || alive[i] {
				keep = append(keep, a)
			}
		}
		w.Areas = keep
	}
	w.updateGhosts(dt)
}

func (w *World) summon(p *Player, dir protocol.Vec2) {
	w.summonArchers(p, dir, config.SkillStats(protocol.Hunters, config.Classes[p.Class].Abilities[protocol.Hunters], p.Upgrades))
}

func (w *World) summonArchers(p *Player, dir protocol.Vec2, a config.Ability) {
	if dir == (protocol.Vec2{}) {
		dir = protocol.Vec2{Y: 1}
	}
	offsets := []protocol.Vec2{dir.Perp().Mul(-1), dir.Perp(), dir.Mul(-1)}
	for i := 0; i < 16; i++ {
		offsets = append(offsets, combat.Rotate(dir, float32(i)*math.Pi/8))
	}
	spawned := 0
	for _, distance := range []float32{1.35, 2.6, 3.8} {
	candidates:
		for _, offset := range offsets {
			pos := w.Dungeon.Move(p.Position, offset.Mul(distance), config.PlayerRadius)
			if pos.Distance(p.Position) < 2*config.PlayerRadius || !w.Dungeon.CanOccupy(pos, config.PlayerRadius) || !w.Dungeon.LineClear(p.Position, pos) {
				continue
			}
			for _, g := range w.Ghosts {
				if pos.Distance(g.Position) < 2*config.PlayerRadius {
					continue candidates
				}
			}
			id := w.newID()
			side := []float32{-1, 1, -1.5}[spawned]
			w.Ghosts[id] = &Player{ID: id, Owner: p.ID, Class: protocol.Ranger, Side: side, Position: pos, Aim: dir, Expires: w.Time + a.Duration, ShotDamage: a.Damage, Resources: protocol.Resources{HP: a.ArcherHP, MaxHP: a.ArcherHP}}
			spawned++
			if spawned == a.Count {
				return
			}
		}
	}
}

func (w *World) targets() []*Player {
	list := w.sortedPlayers()
	for _, g := range w.Ghosts {
		list = append(list, g)
	}
	return list
}

func (w *World) updateGhosts(dt float32) {
	def := config.Classes[protocol.Ranger]
	for id, g := range w.Ghosts {
		w.expireConditions(g)
		owner := w.Players[g.Owner]
		if g.Dead || (owner == nil && !g.Decoy) || g.Expires <= w.Time {
			delete(w.Ghosts, id)
			continue
		}
		if g.Decoy {
			w.moveDecoy(g, dt)
			continue
		}
		var target, nearest *Enemy
		best, close := float32(1e6), float32(1e6)
		for _, e := range w.Enemies {
			if !e.targetable() {
				continue
			}
			dist := g.Position.Distance(e.Position)
			if dist < close {
				nearest, close = e, dist
			}
			if dist > def.AttackRange || !w.Dungeon.LineClear(g.Position, e.Position) {
				continue
			}
			if e.ID == owner.LastTarget {
				dist = -1
			}
			if dist < best {
				target, best = e, dist
			}
		}
		move := owner.Position.Add(owner.Aim.Perp().Mul(3 * g.Side)).Sub(g.Position)
		if nearest != nil {
			goal := target
			if goal == nil {
				goal = nearest
			}
			g.Aim = goal.Position.Sub(g.Position).Normalize()
			move = g.Aim.Perp().Mul(.4 * g.Side)
			if target == nil {
				move = w.seekShot(g, goal)
			}
			if close < 5 {
				move = move.Add(g.Position.Sub(nearest.Position).Normalize().Mul(1.6))
			}
		}
		g.AttackCooldown -= dt
		if g.StunnedUntil > w.Time || g.RootedUntil > w.Time {
			move = protocol.Vec2{}
		}
		speed := float32(4)
		if g.SlowUntil > w.Time {
			speed *= .45
		}
		old := g.Position
		g.Position = w.Dungeon.Move(old, move.Mul(1/max(1, move.Length())).Mul(dt*speed), config.PlayerRadius)
		g.Velocity = g.Position.Sub(old).Mul(1 / dt)
		if target != nil && g.StunnedUntil <= w.Time && g.AttackCooldown <= 0 {
			origin, h := weaponMuzzle(g.Position, g.Aim, g.Class)
			if !w.Dungeon.LineClear(g.Position, origin) || origin.Distance(target.Position) > g.Position.Distance(target.Position) {
				origin = g.Position
			}
			if !w.Dungeon.LineClear(origin, target.Position) {
				continue
			}
			w.spawnProjectile(protocol.Arrow, g.ID, false, origin, target.Position.Sub(origin), def.ProjectileSpeed, g.ShotDamage, .18, 3).Height = h
			g.AttackCooldown = def.AttackCooldown
		}
		g.AttackPending = g.AttackCooldown > 0
		g.AttackDuration = def.AttackCooldown
		g.AttackStateLeft = max(0, g.AttackCooldown)
	}
}

// Compare nearby walkable positions on both sides of an obstruction.
func (w *World) seekShot(g *Player, goal *Enemy) protocol.Vec2 {
	side := g.Aim.Perp().Mul(g.Side)
	best := float32(-1e6)
	var move protocol.Vec2
	for _, dir := range []protocol.Vec2{g.Aim.Add(side), side, g.Aim.Sub(side), side.Mul(-1), g.Aim} {
		pos := w.Dungeon.Move(g.Position, dir.Normalize().Mul(2), config.PlayerRadius)
		delta := pos.Sub(g.Position)
		if delta.Length() < .3 {
			continue
		}
		score := delta.Length() - pos.Distance(goal.Position)
		if w.Dungeon.LineClear(pos, goal.Position) {
			score += 10
		}
		if score > best {
			best, move = score, delta.Normalize()
		}
	}
	return move
}
