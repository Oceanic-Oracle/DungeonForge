package view

import "math"

type StepPose struct {
	Stride, Lift, Knee float32
}

func GaitOffsets(phase float32) (left, right float32) {
	value := float32(math.Sin(float64(phase)))
	return value, -value
}

func GaitPose(phase float32) (left, right StepPose) {
	return stepPose(phase), stepPose(phase + math.Pi)
}

func stepPose(phase float32) StepPose {
	lift := float32(math.Max(0, math.Cos(float64(phase))))
	return StepPose{
		Stride: float32(math.Sin(float64(phase))),
		Lift:   lift,
		Knee:   lift,
	}
}
