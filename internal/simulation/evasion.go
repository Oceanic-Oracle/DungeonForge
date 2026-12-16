package simulation

import (
	"math"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/protocol"
)

func (w *World) evadeDirection(enemy *Enemy, _ float32) protocol.Vec2 {
	if enemy.MaxHP <= 0 || enemy.HP*10 >= enemy.MaxHP*3 {
		return protocol.Vec2{}
	}
	threat := w.incomingProjectile(enemy)
	if threat == nil {
		return protocol.Vec2{}
	}
	directions := evasionDirections(enemy, threat)
	if enemy.DodgeCooldown > 0 {
		direction, _, _ := w.bestEvasion(enemy, directions, 1.2)
		return direction
	}
	const (
		distance = float32(3.4)
		cooldown = float32(1.4)
	)
	old := enemy.Position
	direction, next, moved := w.bestEvasion(enemy, directions, distance)
	if moved < .5 {
		return direction
	}
	enemy.Position = next
	enemy.DodgeCooldown = cooldown
	w.recordDash(enemy.ID, old, next)
	return direction
}

func (w *World) incomingProjectile(enemy *Enemy) *Projectile {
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
		if time < 0 || time > .9 || time >= bestTime {
			continue
		}
		closest := projectile.Position.Add(projectile.Velocity.Mul(time))
		if closest.Distance(enemy.Position) > enemy.Radius+projectile.Radius+.65 {
			continue
		}
		if threat == nil || time < bestTime || time == bestTime && projectile.ID < threat.ID {
			threat = projectile
			bestTime = time
		}
	}
	return threat
}

func evasionDirections(enemy *Enemy, threat *Projectile) []protocol.Vec2 {
	offset := enemy.Position.Sub(threat.Position)
	cross := offset.X*threat.Velocity.Y - offset.Y*threat.Velocity.X
	side := float32(1)
	if cross < 0 || cross == 0 && enemy.ID%2 == 0 {
		side = -1
	}
	preferred := threat.Velocity.Normalize().Perp().Mul(side)
	angles := []float32{0, math.Pi, -math.Pi / 4, math.Pi / 4, -3 * math.Pi / 4, 3 * math.Pi / 4, math.Pi / 2, -math.Pi / 2}
	directions := make([]protocol.Vec2, 0, len(angles))
	for _, angle := range angles {
		directions = append(directions, combat.Rotate(preferred, angle))
	}
	return directions
}

func (w *World) bestEvasion(enemy *Enemy, directions []protocol.Vec2, distance float32) (protocol.Vec2, protocol.Vec2, float32) {
	bestDirection := protocol.Vec2{}
	bestPosition := enemy.Position
	bestMoved := float32(0)
	bestScore := float32(-1)
	for _, direction := range directions {
		candidate := w.Dungeon.Move(enemy.Position, direction.Mul(distance), enemy.Radius)
		moved := candidate.Distance(enemy.Position)
		if moved < .05 {
			continue
		}
		// Reward actual displacement across the projectile path, including
		// sliding along a wall. Open space alone can favor running into it.
		lateral := float32(math.Abs(float64(candidate.Sub(enemy.Position).Dot(directions[0]))))
		score := moved + lateral + w.openSpaceScore(candidate, enemy.Radius)*.06
		if score > bestScore {
			bestDirection = direction
			bestPosition = candidate
			bestMoved = moved
			bestScore = score
		}
	}
	return bestDirection, bestPosition, bestMoved
}
