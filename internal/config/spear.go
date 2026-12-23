package config

import (
	p "dungeonforge/internal/protocol"
	"math"
)

const SpearWidth = .36

func SpearTiming(state string) (wind, active int) {
	switch state {
	case "brace":
		return 5, 30
	case "sweep":
		return 14, 9
	case "thrust":
		return 12, 5
	case "spear_lunge":
		return 23, 8
	}
	return 0, 0
}

// SpearTip returns the offset from the wielder at a possibly fractional snapshot tick.
func SpearTip(state string, dir p.Vec2, age float32) p.Vec2 {
	wind, n := SpearTiming(state)
	if n == 0 {
		return dir.Mul(1.45)
	}
	t := min(1, max(0, (age-float32(wind))/float32(n-1)))
	pull := min(1, max(0, age/float32(wind)))
	if state == "sweep" {
		a := float64((2*t-1)*pull) * 1.12
		return dir.Mul(float32(math.Cos(a)) * 1.55).Add(dir.Perp().Mul(float32(math.Sin(a)) * 1.55))
	}
	if state == "brace" {
		return dir.Mul(1.45 + 1.05*pull)
	}
	return dir.Mul(1.45 - .55*pull + 1.6*t)
}
