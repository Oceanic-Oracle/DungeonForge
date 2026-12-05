package view

import "math"

func SmoothAngle(current, target, responsiveness, dt float32) float32 {
	if dt <= 0 || responsiveness <= 0 {
		return current
	}
	delta := float32(math.Mod(float64(target-current+math.Pi), math.Pi*2))
	if delta < 0 {
		delta += math.Pi * 2
	}
	delta -= math.Pi
	amount := 1 - float32(math.Exp(float64(-responsiveness*dt)))
	return current + delta*amount
}
