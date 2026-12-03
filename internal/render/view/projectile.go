package view

import "dungeonforge/internal/protocol"

func ProjectileEndpoints(position, velocity protocol.Vec2, halfLength float32) (tail, head protocol.Vec2) {
	direction := velocity.Normalize()
	if direction == (protocol.Vec2{}) {
		direction = protocol.Vec2{Y: 1}
	}
	return position.Sub(direction.Mul(halfLength)), position.Add(direction.Mul(halfLength))
}
