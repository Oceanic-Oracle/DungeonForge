package combat

import (
	"math"

	"dungeonforge/internal/protocol"
)

func LeadingShot(origin, target, targetVelocity protocol.Vec2, projectileSpeed float32) protocol.Vec2 {
	if projectileSpeed <= 0 {
		return target
	}
	t := origin.Distance(target) / projectileSpeed
	if t > 1.5 {
		t = 1.5
	}
	return target.Add(targetVelocity.Mul(t))
}

func SegmentCircle(start, end, center protocol.Vec2, radius float32) bool {
	d := end.Sub(start)
	lengthSq := d.Dot(d)
	t := float32(0)
	if lengthSq > 0.000001 {
		t = center.Sub(start).Dot(d) / lengthSq
		t = float32(math.Max(0, math.Min(1, float64(t))))
	}
	closest := start.Add(d.Mul(t))
	return closest.Distance(center) <= radius
}

func Rotate(v protocol.Vec2, angle float32) protocol.Vec2 {
	s, c := float32(math.Sin(float64(angle))), float32(math.Cos(float64(angle)))
	return protocol.Vec2{X: v.X*c - v.Y*s, Y: v.X*s + v.Y*c}
}
