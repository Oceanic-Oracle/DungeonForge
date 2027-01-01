package config

import (
	p "dungeonforge/internal/protocol"
	"math"
)

// Tracks are expressed in the actor's local space: X = right, Y = forward.
// Renderer & authoritative hit code sample the same knuckle centers.
const (
	GolemSweep             = "golem_sweep"
	GolemSlam              = "golem_slam"
	GolemSweepTicks        = 27
	GolemSweepContactTicks = 6
	GolemSlamTicks         = 36
	GolemRecover           = 17
	GolemKnuckle           = .36
)

func GolemFist(t float32) p.Vec2 {
	a := float64(1.02 - 1.99*max(0, min(1, t)))
	return p.Vec2{X: .12 + 1.62*float32(math.Sin(a)), Y: .13 + 1.62*float32(math.Cos(a))}
}
func GolemSlamFist(side float32) p.Vec2 { return p.Vec2{X: side * .31, Y: 1.55} }
