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

func MotionPhase(seconds float64, speed float32, id uint64) float32 {
	if speed < .1 {
		return 0
	}
	cadence := 5 + float64(speed)*1.1
	phase := seconds*cadence + float64(id)
	return float32(math.Mod(phase, 2*math.Pi))
}

func stepPose(phase float32) StepPose {
	lift := float32(math.Max(0, math.Cos(float64(phase))))
	return StepPose{
		Stride: float32(math.Sin(float64(phase))),
		Lift:   lift,
		Knee:   lift,
	}
}
