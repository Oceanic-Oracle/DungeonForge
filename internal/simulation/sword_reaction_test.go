package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestSwordTrainingCounterattack(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err := w.AddPlayer(1, "Hero", p.Guardian); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	h.Aim = p.Vec2{X: 1}
	e := dummyTarget(w, 40, h.Position.X+1, h.Position.Y)
	e.Kind, e.Damage, e.StunCooldown = p.SkeletonWarrior, 20, 10
	e.Threat = make(map[p.EntityID]float32)
	start, hp := e.Position, h.Resources.HP
	w.updateWarrior(e, h, config.FixedDelta)
	if e.State != "attack" {
		t.Fatal(e.State)
	}
	// Advance both attacks at 30 Hz. The first hit lands during the
	// skeleton's windup, three ticks before its own damage frame.
	for i, ticks := range []int{15, 17, 21} {
		if err := w.attack(h); err != nil {
			t.Fatal(err)
		}
		before := e.HP
		for tick := 1; tick <= ticks; tick++ {
			w.Tick++
			w.Time += config.FixedDelta
			w.updatePlayers(config.FixedDelta)
			if e.AttackPending {
				w.updateWarrior(e, h, config.FixedDelta)
			}
			if (e.HP < before) != (tick >= []int{9, 11, 13}[i]) || e.Position != start {
				t.Fatal("sword contact", i+1, tick, e.HP, e.Position)
			}
			if w.Tick < 12 && (!e.AttackPending || h.Resources.HP != hp) || w.Tick >= 12 && h.Resources.HP >= hp {
				t.Fatal("counterattack", w.Tick, e.State, h.Resources.HP)
			}
		}
		checkValue(t, before-e.HP, []float32{18, 20, 28}[i])
	}
}
