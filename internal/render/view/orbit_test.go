package view

import (
	"math"
	"testing"
)

func TestShieldOffsetRotatesAroundCharacter(t *testing.T) {
	right := OrbitOffset(0, .65, 0)
	forward := OrbitOffset(math.Pi/2, .65, 0)
	if right.X < .64 || right.Y != 0 {
		t.Fatalf("unexpected rest offset %+v", right)
	}
	if forward.Y < -0.66 || forward.Y > -0.64 || forward.X > .001 {
		t.Fatalf("offset did not orbit %+v", forward)
	}
}
