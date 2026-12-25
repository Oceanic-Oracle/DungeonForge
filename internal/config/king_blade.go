package config

import (
	"math"

	p "dungeonforge/internal/protocol"
)

// KingSweepAngle is the same signed local angular path used by the
// authoritative blade collision and by the rendered blade. Age is measured
// from Sweep.Start, continuing through the first ticks of Recover.
func KingSweepAngle(side int8, age float32) float32 {
	s := float32(1)
	if side < 0 {
		s = -1
	}
	if age <= KingSweepTicks {
		u := max(float32(0), (age-KingSweepLoadTicks)/(KingSweepTicks-KingSweepLoadTicks))
		return -s * 1.91 * float32(math.Cos(math.Pi*.5*float64(u)))
	}
	u := min(float32(1), (age-KingSweepTicks)/KingSweepFollowTicks)
	return s * 1.70 * float32(math.Sin(math.Pi*.5*float64(u)))
}

// KingSweepBlade gives the planar projection of the sharpened segment in
// local game metres (+X right, +Y forward). These dimensions describe the
// visible 44g sword, not a sector covering empty space behind the blade.
func KingSweepBlade(angle float32) (root, tip p.Vec2) {
	s, c := math.Sincos(float64(angle))
	d := p.Vec2{X: .9624252 * float32(s), Y: float32(c)}
	grip := p.Vec2{X: -.28 + .57*d.X, Y: .33 + .78*d.Y}
	return grip.Add(d.Mul(.37)).Mul(.62), grip.Add(d.Mul(2.58)).Mul(.62)
}

// KingBashFist is the free-hand impact socket in local game metres,
// +X right/+Y forward. Both pose and contact use this same point.
func KingBashFist() p.Vec2 {
	return p.Vec2{X: KingBashSide, Y: KingBashReach}
}
