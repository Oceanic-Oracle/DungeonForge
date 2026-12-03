package view

import "testing"

func TestAttackLungeReturnsToRest(t *testing.T) {
	if AttackLunge(0) != 0 || AttackLunge(1) != 0 {
		t.Fatal("lunge does not return to rest")
	}
	if AttackLunge(.5) < .2 {
		t.Fatal("missing contact lunge")
	}
}
