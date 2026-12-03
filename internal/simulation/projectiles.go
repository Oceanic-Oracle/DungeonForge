package simulation

import (
	"dungeonforge/internal/combat"
	"dungeonforge/internal/protocol"
)

func (w *World) spawnProjectile(kind protocol.ProjectileKind, owner protocol.EntityID, hostile bool, position, direction protocol.Vec2, speed, damage, radius, life float32) *Projectile {
	direction = direction.Normalize()
	if direction == (protocol.Vec2{}) {
		direction = protocol.Vec2{Y: 1}
	}
	id := w.newID()
	projectile := &Projectile{ID: id, Kind: kind, OwnerID: owner, Hostile: hostile, Position: position, SpawnPosition: position, Height: .65, Velocity: direction.Mul(speed), Radius: radius, Life: life, Damage: damage}
	w.Projectiles[id] = projectile
	return projectile
}

func (w *World) updateProjectiles(dt float32) {
	for id, p := range w.Projectiles {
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
			for _, player := range w.Players {
				if player.Dead || !combat.SegmentCircle(p.Position, next, player.Position, p.Radius+.55) {
					continue
				}
				if p.Kind == protocol.Net {
					w.applySlowToPlayer(player, 1.5, true)
				} else {
					w.damagePlayer(player, p.Damage)
				}
				hit = true
				break
			}
		} else {
			for _, enemy := range w.Enemies {
				if enemy.Dead || !combat.SegmentCircle(p.Position, next, enemy.Position, p.Radius+enemy.Radius) {
					continue
				}
				w.damageEnemy(enemy, p.Damage, p.OwnerID)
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
			for _, p := range w.Players {
				if !p.Dead && p.Position.Distance(t.Position) < 1 {
					w.applySlowToPlayer(p, 2.5, false)
					triggered = true
					break
				}
			}
		} else {
			for _, e := range w.Enemies {
				if !e.Dead && e.Position.Distance(t.Position) < 1 {
					e.SlowUntil = w.Time + 3
					triggered = true
					break
				}
			}
		}
		if triggered {
			t.Triggered = true
			t.Life = .45
		}
	}
}
