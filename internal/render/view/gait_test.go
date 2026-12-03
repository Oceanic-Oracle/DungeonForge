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
