package simulation

import (
	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func (w *World) spawnProjectile(kind protocol.ProjectileKind, owner protocol.EntityID, hostile bool, position, direction protocol.Vec2, speed, damage, radius, life float32) *Projectile {
	direction = direction.Normalize()
	if direction == (protocol.Vec2{}) {
		direction = protocol.Vec2{Y: 1}
	}
	id := w.newID()
	projectile := &Projectile{ID: id, Kind: kind, OwnerID: owner, Hostile: hostile, Position: position, SpawnPosition: position, Height: .65, Velocity: direction.Mul(speed), Radius: radius, Life: life, Damage: damage}
	if kind == protocol.Net {
		projectile.NetFlight = life
		projectile.Height = config.NetReleaseHeight
	}
	w.Projectiles[id] = projectile
	return projectile
}

func (w *World) throwNet(owner protocol.EntityID, origin, aim protocol.Vec2) {
	delta := aim.Sub(origin)
	duration := max(.55, delta.Length()/config.NetSpeed)
	w.spawnProjectile(protocol.Net, owner, true, origin, delta, delta.Length()/duration, 0, .8, duration)
}

// Only the landing point can snare a player. Check the horizontal path
// against dungeon walls throughout the flight, including the final tick.
func (w *World) advanceNet(p *Projectile, dt float32) {
	p.Life = max(0, p.Life-dt)
	elapsed := p.NetFlight - p.Life
	next := p.SpawnPosition.Add(p.Velocity.Mul(elapsed))
	if !w.Dungeon.LineClear(p.Position, next) {
		delete(w.Projectiles, p.ID)
		return
	}
	p.Position = next
	t := elapsed / p.NetFlight
	p.Height = config.NetReleaseHeight*(1-t) + .35*t + 8*t*(1-t)
	if p.Life > 0 {
		return
	}
	delete(w.Projectiles, p.ID)
	var caught *Player
	nearest := p.Radius
	for _, player := range w.targets() {
		d := player.Position.Distance(next)
		if !player.Dead && d <= nearest && w.Dungeon.LineClear(next, player.Position) &&
			(caught == nil || d < nearest || player.ID < caught.ID) {
			caught, nearest = player, d
		}
	}
	if caught != nil {
		w.applySlowToPlayer(caught, 1.5, true)
	}
}

func (w *World) updateProjectiles(dt float32) {
	for id, p := range w.Projectiles {
		if p.Kind == protocol.Net {
			if p.NetFlight <= 0 {
				delete(w.Projectiles, id)
				continue
			}
			w.advanceNet(p, dt)
			continue
		}
		p.Life -= dt
		if p.Life <= 0 {
			delete(w.Projectiles, id)
			continue
		}
		next := p.Position.Add(p.Velocity.Mul(dt))
		if !w.Dungeon.LineClear(p.Position, next) {
			delete(w.Projectiles, id)
			continue
		}
		hit := false
		if p.Hostile {
			for _, player := range w.targets() {
				if player.Dead || !combat.SegmentCircle(p.Position, next, player.Position, p.Radius+.55) {
					continue
				}
				w.damagePlayer(player, p.Damage)
				hit = true
				break
			}
		} else {
			for _, enemy := range w.Enemies {
				if enemy.Dead || !combat.SegmentCircle(p.Position, next, enemy.Position, p.Radius+enemy.Radius) || (p.Kind == protocol.Arrow && !w.Dungeon.LineClear(next, enemy.Position)) {
					continue
				}
				w.damageEnemy(enemy, p.Damage, p.OwnerID)
				switch p.Kind {
				case protocol.PowerArrow:
					enemy.Position = w.Dungeon.Move(enemy.Position, p.Velocity.Normalize().Mul(.9), enemy.Radius)
				case protocol.FireBolt:
					enemy.NextBurn = w.Time + 1
					enemy.BurnUntil = w.Time + 4
					enemy.Burner = p.OwnerID
				}
				hit = true
				break
			}
		}
		if hit {
			delete(w.Projectiles, id)
			continue
		}
		p.Position = next
	}
}

func (w *World) updateTraps(dt float32) {
	for id, t := range w.Traps {
		t.Life -= dt
		if t.ArmTime > 0 {
			t.ArmTime -= dt
		}
		if t.Life <= 0 {
			delete(w.Traps, id)
			continue
		}
		if t.ArmTime > 0 || t.Triggered {
			continue
		}
		triggered := false
		if t.Hostile {
			for _, p := range w.targets() {
				if !p.Dead && p.Position.Distance(t.Position) < 1 {
					w.applySlowToPlayer(p, 2.5, false)
					triggered = true
					break
				}
			}
		} else {
			var first *Enemy
			for _, e := range w.Enemies {
				if !e.Dead && e.Position.Distance(t.Position) < 1 && w.Dungeon.LineClear(t.Position, e.Position) && (first == nil || e.ID < first.ID) {
					first = e
				}
			}
			if first != nil {
				first.RootUntil = w.Time + 1.5
				for _, e := range w.Enemies {
					if e != first && !e.Dead && e.Position.Distance(t.Position) <= 2.5 && w.Dungeon.LineClear(t.Position, e.Position) {
						e.SlowUntil = w.Time + 3
					}
				}
				triggered = true
				w.Areas = append(w.Areas, zone{Area: protocol.Area{Skill: protocol.Snare, Center: t.Position, Radius: 2.5, Until: w.Time + .5}})
			}
		}
		if triggered {
			t.Triggered = true
			t.Life = .45
		}
	}
}
