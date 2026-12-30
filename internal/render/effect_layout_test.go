package render

import "testing"

func TestEffectRows(t *testing.T) {
	for _, w := range []int{800, 1280, 1920} {
		p := hotbar(w, w*9/16).bounds
		for _, positive := range []bool{true, false} {
			a, b, c := effectRect(p, 0, positive), effectRect(p, 1, positive), effectRect(p, 3, positive)
			if (b.X > a.X) != positive || c.X != a.X || c.Y+c.Height >= a.Y || a.Y+a.Height >= p.Y-28 {
				t.Fatalf("width %d: %v %v %v", w, a, b, c)
			}
		}
	}
}

func TestCombatHints(t *testing.T) {
	if !combatHint("dash is on cooldown") || !combatHint("not enough mana") || combatHint("Hero gained a level") {
		t.Fatal("unexpected notice filter")
	}
}
