package view

import (
	"dungeonforge/internal/protocol"
	"math"
)

func OrbitOffset(yaw, side, forward float32) protocol.Vec2 {
	sine, cosine := float32(math.Sin(float64(yaw))), float32(math.Cos(float64(yaw)))
	return protocol.Vec2{X: cosine*side + sine*forward, Y: -sine*side + cosine*forward}
}
