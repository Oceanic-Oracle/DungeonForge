package view

import "testing"

func TestMeleeSwingCoversWindupAndFollowThrough(t *testing.T) {
	if MeleeSwing(0) >= 0 {
		t.Fatal("missing windup")
	}
	if MeleeSwing(1) <= 0 {
		t.Fatal("missing follow-through")
	}
	if MeleeSwing(.5) < -0.001 || MeleeSwing(.5) > .001 {
		t.Fatal("swing does not cross center")
	}
	if MeleeSwing(-1) != MeleeSwing(0) || MeleeSwing(2) != MeleeSwing(1) {
		t.Fatal("swing is not clamped")
	}
}
