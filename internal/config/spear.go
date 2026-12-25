package config

import (
	p "dungeonforge/internal/protocol"
	"math"
)

// Physical weapon width, not the player hitbox. The receiver's body radius
// is added by the authority when resolving the moving blade.
const (
	SpearWidth            = .23
	SpearThrustStep       = .42
	SpearLungeStep        = 1.50
	SpearRecoveryHold     = 7
	SpearRecoveryLock     = SpearRecoveryHold
	SpearBackstepTicks    = 10
	SpearBackstepDistance = .85
	SpearPairGap          = 7
)

func SpearTiming(state string) (wind, active int) {
	switch state {
	case "brace":
		return 7, 18
	case "sweep":
		return 10, 8
	case "thrust":
		return 9, 5
	case "spear_lunge":
		return 14, 8
	}
	return 0, 0
}

func SpearRecovery(state string) int {
	switch state {
	case "brace":
		return 20
	case "sweep":
		return 26
	case "thrust":
		return 21
	case "spear_lunge":
		return 24
	}
	return 20
}

// SpearAdvance is the cumulative committed body step. At the end of the
// windup he is still planted; the drive accelerates and settles over the
// active ticks. The authority applies only the incremental real movement,
// respecting root/slow/walls instead of snapping to an elapsed-time goal.
func SpearAdvance(state string, age float32) float32 {
	wind, n := SpearTiming(state)
	if n == 0 {
		return 0
	}
	distance := float32(0)
	switch state {
	case "thrust":
		distance = SpearThrustStep
	case "spear_lunge":
		distance = SpearLungeStep
	}
	u := min(1, max(0, (age-float32(wind-1))/float32(n)))
	return distance * u * u * (3 - 2*u)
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
		a := float64((2*t-1)*pull) * 1.22
		return dir.Mul(float32(math.Cos(a)) * 1.65).Add(dir.Perp().Mul(float32(math.Sin(a)) * 1.65))
	}
	if state == "brace" {
		return dir.Mul(1.45 + 1.05*pull)
	}
	return dir.Mul(1.45 - .59*pull + 1.64*t)
}

// Only the blade near its tip can thrust/pin someone. The low sweep also
// deliberately carries the visible shaft through the close frontal arc.
func SpearBladeBase(state string, tip p.Vec2) p.Vec2 {
	if state == "sweep" {
		return tip.Mul(.32)
	}
	return tip.Sub(tip.Normalize().Mul(.32))
}
