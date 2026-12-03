package view

import "testing"

func TestMeleeSwingHasWindupStrikeAndSmoothRecovery(t *testing.T) {
	if MeleeSwing(0) != 0 || MeleeSwing(1) != 0 {
		t.Fatal("swing does not start and finish at rest")
	}
	if MeleeSwing(.3) >= 0 {
		t.Fatal("missing raised windup")
	}
	if MeleeSwing(.6) <= 1.4 {
		t.Fatal("missing forward strike")
	}
	if MeleeSwing(.8) <= 0 || MeleeSwing(.8) >= 1.45 {
		t.Fatal("missing smooth recovery")
	}
	for i := 0; i <= 100; i++ {
		angle := MeleeSwing(float32(i) / 100)
		if angle < -0.91 || angle > 1.46 {
			t.Fatalf("blade points outside safe arc at %d: %f", i, angle)
		}
	}
}
