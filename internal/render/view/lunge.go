package view

import "math"

func AttackLunge(progress float32) float32 {
	if progress <= .25 || progress >= .8 {
		return 0
	}
	value := (progress - .25) / .55
	return float32(math.Sin(float64(value)*math.Pi)) * .28
}
