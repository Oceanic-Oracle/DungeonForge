package config

import (
	p "dungeonforge/internal/protocol"
	"math"
)

// The animation clock and horizontal projection of the sharpened blade are shared
// by the server and both renderers. Coordinates are knight-local (+Z faces aim).
const (
	KnightMiss          = "knight_guard_dropped"
	KnightGuard         = "knight_guard"
	KnightFirst         = "knight_forehand"
	KnightSecond        = "knight_backhand"
	KnightRiposte       = "knight_riposte"
	KnightOpen          = "knight_open"
	KnightAdvance       = "knight_advance"
	KnightParryStart    = 16 // an unprotected tell before the first eligible hit
	KnightParryEnd      = 29 // exclusive
	KnightGuardCooldown = 165
	KnightOpenTicks     = 32
	KnightBladeBase     = .25
	KnightBladeTip      = 1.64
)

type KnightBladePose struct{ X, Y, Z, Yaw, Pitch float32 }

func dialKnight(a, b KnightBladePose, t float32) KnightBladePose {
	t = max(0, min(1, t))
	t = t * t * (3 - 2*t)
	mix := func(a, b float32) float32 { return a + (b-a)*t }
	return KnightBladePose{mix(a.X, b.X), mix(a.Y, b.Y), mix(a.Z, b.Z), mix(a.Yaw, b.Yaw), mix(a.Pitch, b.Pitch)}
}

// Each stroke has a visible gather, four-to-six active ticks and a held finish.
func KnightTiming(state string) (wind, active, end int) {
	switch state {
	case KnightFirst:
		return 20, 6, 36
	case KnightSecond:
		return 18, 6, 34
	case KnightRiposte:
		return 19, 5, 34
	}
	return
}
func KnightSword(state string, t float32) KnightBladePose {
	idle := KnightBladePose{.07, 1.30, .43, .42, .90}
	cross := KnightBladePose{.20, 1.50, .49, -1.60, .12}
	low := KnightBladePose{.05, 1.13, .46, .74, -.45}
	right := KnightBladePose{.25, 1.62, .42, 1.53, .88}
	left := KnightBladePose{-.22, 1.36, .47, -1.34, .10}
	leftHigh := KnightBladePose{-.24, 1.42, .43, -1.5, .57}
	finish := KnightBladePose{.24, 1.38, .49, 1.32, .08}
	brace := KnightBladePose{.15, 1.26, .42, .18, .27}
	thrust := KnightBladePose{0, 1.34, .71, 0, .03}
	var a, b, c KnightBladePose
	switch state {
	case KnightGuard:
		return dialKnight(idle, cross, t/12)
	case KnightMiss:
		if t < 7 {
			return dialKnight(cross, low, t/7)
		}
		fallthrough
	case KnightOpen:
		return dialKnight(low, idle, (t-20)/12)
	case KnightFirst:
		a, b, c = idle, right, left
	case KnightSecond:
		a, b, c = left, leftHigh, finish
	case KnightRiposte:
		a, b, c = cross, brace, thrust
	default:
		return idle
	}
	wind, active, end := KnightTiming(state)
	if t <= float32(wind) {
		return dialKnight(a, b, t/float32(wind-4))
	}
	if t <= float32(wind+active) {
		return dialKnight(b, c, (t-float32(wind))/float32(active))
	}
	if state == KnightFirst {
		return c
	}
	return dialKnight(c, low, (t-float32(wind+active))/float32(end-wind-active))
}
func (v KnightBladePose) Axis() (x, y, z float32) {
	sn, cs := math.Sincos(float64(v.Yaw))
	sp, cp := math.Sincos(float64(v.Pitch))
	return float32(sn * cp), float32(sp), float32(cs * cp)
}
func (v KnightBladePose) Point(at float32) (x, y, z float32) {
	ax, ay, az := v.Axis()
	return v.X + ax*at, v.Y + ay*at, v.Z + az*at
}
func (v KnightBladePose) Ground(pos, dir p.Vec2, at float32) p.Vec2 {
	x, _, z := v.Point(at)
	return pos.Add(p.Vec2{X: dir.Y*x + dir.X*z, Y: -dir.X*x + dir.Y*z})
}
