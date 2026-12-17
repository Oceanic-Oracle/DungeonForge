package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

type zone struct {
	protocol.Area
	owner          protocol.EntityID
	next, interval float32
}

func (w *World) immune(p *Player) bool {
	return p.ControlImmuneUntil > w.Time || p.AvatarUntil > w.Time || w.sanctified(p)
}
func (w *World) sanctified(p *Player) bool {
	for _, a := range w.Areas {
		if a.Skill == protocol.Sanctuary && a.Until > w.Time && p.Position.Distance(a.Center) <= a.Radius {
			return true
		}
	}
	return false
}
func (e *Enemy) interrupt() {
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

func (w *World) applySkill(p *Player, id protocol.SkillID, dir, point protocol.Vec2) {
	area := func(pos protocol.Vec2, radius, duration, interval float32) {
		w.Areas = append(w.Areas, zone{Area: protocol.Area{Skill: id, Center: pos, Direction: dir, Radius: radius, Until: w.Time + duration}, owner: p.ID, next: w.Time + interval, interval: interval})
	}
	switch id {
	case protocol.Cleave, protocol.Shout, protocol.Wave:
		radius := float32(5)
		if id == protocol.Cleave {
			radius = 3.5
		}
		area(p.Position, radius, .55, 0)
		if id == protocol.Shout {
			p.HasteUntil = w.Time + 4
		}
		if id == protocol.Wave {
			for _, ally := range w.Players {
				if !ally.Dead && ally.Position.Distance(p.Position) <= radius {
					ally.SlowUntil = 0
					ally.RootedUntil = 0
				}
			}
		}
		for _, e := range w.Enemies {
			delta := e.Position.Sub(p.Position)
			if e.Dead || delta.Length() > radius || !w.Dungeon.LineClear(p.Position, e.Position) {
				continue
			}
			switch id {
			case protocol.Cleave:
				if delta.Dot(dir) >= 0 {
					w.damageEnemy(e, 45, p.ID)
				}
			case protocol.Shout:
				e.interrupt()
				e.State = "stunned"
				e.StateLeft = 1.5
				e.Taunter = p.ID
				e.TauntUntil = w.Time + 5
				e.TargetID = p.ID
			case protocol.Wave:
				e.interrupt()
				w.damageEnemy(e, 40, p.ID)
				e.Position = w.Dungeon.Move(e.Position, delta.Normalize().Mul(3), e.Radius)
			}
		}
	case protocol.Aegis:
		p.SlowUntil = 0
		area(p.Position, 4, .6, 0)
		for _, ally := range w.Players {
			if !ally.Dead && ally.Position.Distance(p.Position) <= 4 {
				ally.ShieldUntil = w.Time + 4
			}
		}
	case protocol.Avatar:
		p.AvatarUntil = w.Time + 10
		p.TemporaryHP = 40
		p.SlowUntil, p.RootedUntil = 0, 0
	case protocol.PowerShot, protocol.HolyFire:
		origin, h := weaponMuzzle(p.Position, dir, p.Class)
		if !w.Dungeon.LineClear(p.Position, origin) {
			origin = p.Position
		}
		if id == protocol.PowerShot {
			w.spawnProjectile(protocol.PowerArrow, p.ID, false, origin, dir, 22, 50, .28, 3).Height = h
		} else {
			w.spawnProjectile(protocol.FireBolt, p.ID, false, origin, dir, 17, 30, .21, 3).Height = h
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
		w.Traps[key] = &Trap{ID: key, OwnerID: p.ID, Position: p.Position, Life: 15}
	case protocol.Rain:
		area(point, 3.5, 4, .5)
	case protocol.Hunters:
		w.summon(p, dir)
	case protocol.Heal:
		area(point, 1, .65, 0)
	case protocol.Sanctuary:
		area(point, 5, 8, 1)
	}
}

func (w *World) updateSkills(dt float32) {
	for _, p := range w.Players {
		if p.AvatarUntil <= w.Time {
			p.TemporaryHP = 0
		}
	}
	for _, e := range w.Enemies {
		if !e.Dead && e.NextBurn > 0 && w.Time+.0001 >= e.NextBurn {
			w.damageEnemy(e, 6, e.Burner)
			e.NextBurn++
			if e.NextBurn > e.BurnUntil+.0001 {
				e.NextBurn = 0
			}
		}
	}
	keep := w.Areas[:0]
	for _, a := range w.Areas {
		if a.Skill == protocol.Sanctuary {
			for _, p := range w.Players {
				if p.Dead || p.Position.Distance(a.Center) > a.Radius {
					continue
				}
				p.SlowUntil, p.RootedUntil, p.StunnedUntil = 0, 0, 0
				if w.Time+.0001 >= a.next {
					p.Resources.HP = min(p.Resources.MaxHP, p.Resources.HP+6)
				}
			}
		}
		if a.interval > 0 && w.Time+.0001 >= a.next {
			damage := float32(10)
			if a.Skill == protocol.Sanctuary {
				damage = 5
			}
			for _, e := range w.Enemies {
				if a.Skill == protocol.Dash {
					if !e.Dead && w.onDashPath(a.Path, e.Position) {
						w.damageEnemy(e, config.TrailDamage, a.owner)
					}
				} else if !e.Dead && e.Position.Distance(a.Center) <= a.Radius {
					w.damageEnemy(e, damage, a.owner)
				}
			}
			a.next += a.interval
		}
		if a.Until > w.Time+.0001 {
			keep = append(keep, a)
		}
	}
	w.Areas = keep
	w.updateGhosts(dt)
}

func (w *World) summon(p *Player, dir protocol.Vec2) {
	for _, side := range []float32{-1, 1} {
		id := w.newID()
		pos := w.Dungeon.Move(p.Position, dir.Perp().Mul(side*1.35), config.PlayerRadius)
		w.Ghosts[id] = &Player{ID: id, Owner: p.ID, Class: protocol.Ranger, Side: side, Position: pos, Aim: dir, Expires: w.Time + 10, Resources: protocol.Resources{HP: 30, MaxHP: 30}}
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
			if e.Dead {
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
			w.spawnProjectile(protocol.Arrow, g.ID, false, origin, target.Position.Sub(origin), def.ProjectileSpeed, def.AttackDamage*.5, .18, 3).Height = h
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
