package view

import "dungeonforge/internal/protocol"

// Local distances along the ranger's aim at full draw.
const (
	RangerNockForward = .137
	RangerArrowLength = .9
)

type ProjectileAppearance struct {
	HalfLength, ShaftRadius float32
	HeadRadius, HeadLength  float32
}

func AppearanceForProjectile(kind protocol.ProjectileKind) ProjectileAppearance {
	if kind == protocol.PowerArrow {
		return ProjectileAppearance{HalfLength: .7, ShaftRadius: .11, HeadRadius: .3, HeadLength: .4}
	}
	return ProjectileAppearance{HalfLength: .4, ShaftRadius: .055, HeadRadius: .16, HeadLength: .22}
}

func ProjectileEndpoints(position, velocity protocol.Vec2, halfLength float32) (tail, head protocol.Vec2) {
	direction := velocity.Normalize()
	if direction == (protocol.Vec2{}) {
		direction = protocol.Vec2{Y: 1}
	}
	return position.Sub(direction.Mul(halfLength)), position.Add(direction.Mul(halfLength))
}
