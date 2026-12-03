package simulation

import "dungeonforge/internal/protocol"

func weaponMuzzle(position, direction protocol.Vec2, class protocol.ClassID) (protocol.Vec2, float32) {
	direction = direction.Normalize()
	if direction == (protocol.Vec2{}) {
		direction = protocol.Vec2{Y: 1}
	}
	right := protocol.Vec2{X: direction.Y, Y: -direction.X}
	switch class {
	case protocol.Ranger:
		return position.Add(right.Mul(.48)).Add(direction.Mul(.1)), 1.05
	case protocol.Cleric:
		return position.Add(right.Mul(.55)), 1.9
	default:
		return position, .9
	}
}
