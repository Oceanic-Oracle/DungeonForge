package simulation

import "dungeonforge/internal/protocol"

func weaponMuzzle(position, direction protocol.Vec2, class protocol.ClassID) (protocol.Vec2, float32) {
	switch class {
	case protocol.Ranger:
		return offsetWeaponMuzzle(position, direction, -.187, 1.355, 1.114)
	case protocol.Cleric:
		return offsetWeaponMuzzle(position, direction, -.446, .94, 1.18)
	default:
		return offsetWeaponMuzzle(position, direction, 0, 0, .9)
	}
}

func mageWeaponMuzzle(position, direction protocol.Vec2) (protocol.Vec2, float32) {
	return offsetWeaponMuzzle(position, direction, -.287, .7, 1)
}

func archerWeaponMuzzle(position, direction protocol.Vec2) (protocol.Vec2, float32) {
	return offsetWeaponMuzzle(position, direction, -.355, .94, .89)
}

func offsetWeaponMuzzle(position, direction protocol.Vec2, side, forward, height float32) (protocol.Vec2, float32) {
	direction = direction.Normalize()
	if direction == (protocol.Vec2{}) {
		direction = protocol.Vec2{Y: 1}
	}
	right := protocol.Vec2{X: direction.Y, Y: -direction.X}
	return position.Add(right.Mul(side)).Add(direction.Mul(forward)), height
}
