package simulation

import (
	"dungeonforge/internal/protocol"
	"math"
)

func (w *World) evadeDirection(enemy *Enemy, dt float32) protocol.Vec2 {
	if enemy.DodgeTime > 0 {
		enemy.DodgeTime -= dt
		return enemy.DodgeDirection
	}
	if enemy.DodgeCooldown > 0 {
		return protocol.Vec2{}
	}
	var threat *Projectile
	bestTime := float32(math.Inf(1))
	for _, projectile := range w.Projectiles {
		if projectile.Hostile {
			continue
		}
		offset := enemy.Position.Sub(projectile.Position)
		speedSquared := projectile.Velocity.Dot(projectile.Velocity)
		if speedSquared < .01 {
			continue
		}
		time := offset.Dot(projectile.Velocity) / speedSquared
		if time < 0 || time > .7 || time >= bestTime {
			continue
		}
		closest := projectile.Position.Add(projectile.Velocity.Mul(time))
		if closest.Distance(enemy.Position) > enemy.Radius+projectile.Radius+.55 {
			continue
		}
		if threat == nil || time < bestTime || time == bestTime && projectile.ID < threat.ID {
			threat = projectile
			bestTime = time
		}
	}
	if threat == nil {
		return protocol.Vec2{}
	}
	offset := enemy.Position.Sub(threat.Position)
	cross := offset.X*threat.Velocity.Y - offset.Y*threat.Velocity.X
	side := float32(1)
	if cross < 0 || cross == 0 && enemy.ID%2 == 0 {
		side = -1
	}
	direction := threat.Velocity.Normalize().Perp().Mul(side)
	if w.Dungeon.Move(enemy.Position, direction.Mul(.6), enemy.Radius).Distance(enemy.Position) < .1 {
		direction = direction.Mul(-1)
	}
	enemy.DodgeDirection = direction
	enemy.DodgeTime = .18
	enemy.DodgeCooldown = .75
	return direction
}
