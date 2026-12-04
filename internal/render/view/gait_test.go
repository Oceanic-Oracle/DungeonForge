package view

import (
	"math"
	"testing"
)

func TestGaitUsesOppositeLimbs(t *testing.T) {
	left, right := GaitOffsets(math.Pi / 2)
	if left < .99 || right > -.99 {
		t.Fatalf("got %f %f", left, right)
	}
	left, right = GaitOffsets(0)
	if left != 0 || right != 0 {
		t.Fatal("gait is not centered")
	}
}

func TestGaitLiftsAndBendsSwingingFoot(t *testing.T) {
	left, right := GaitPose(0)
	if left.Lift < .99 || left.Knee < .99 {
		t.Fatalf("swing foot does not lift and bend: %+v", left)
	}
	if right.Lift != 0 || right.Knee != 0 {
		t.Fatalf("opposite foot is not planted: %+v", right)
	}
	left, _ = GaitPose(math.Pi / 2)
	if left.Stride < .99 || left.Lift > .001 {
		t.Fatalf("forward foot is not planted at stride end: %+v", left)
	}
}

func TestMotionPhaseAdvancesSmoothlyAtUnixTime(t *testing.T) {
	const seconds = float64(1_700_000_000)
	const speed = float32(5.2)
	first := MotionPhase(seconds, speed, 1)
	second := MotionPhase(seconds+1.0/60.0, speed, 1)
	want := float32((5 + float64(speed)*1.1) / 60)
	if math.Abs(float64(second-first-want)) > .0001 {
		t.Fatalf("phase delta=%v, want %v (first=%v second=%v)", second-first, want, first, second)
	}
}
