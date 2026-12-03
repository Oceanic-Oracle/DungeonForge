package view

import "math"

func GaitOffsets(phase float32) (left, right float32) {
	value := float32(math.Sin(float64(phase)))
	return value, -value
}
