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
