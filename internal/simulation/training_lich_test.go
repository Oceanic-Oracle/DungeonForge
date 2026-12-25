package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Exercise the reliable command used by the hub buttons, not a direct call
// to the boss initializer. A new phase must never alter a live arena in place.
func TestTrainingLichPresetsAndRetry(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(17, "Blade", p.Guardian); err != nil {
		t.Fatal(err)
	}
	cmd := func(name string, choice int) error {
		hero := w.Players[17]
		return w.ApplyAction(17, p.Action{Kind: p.ActionTraining, Sequence: hero.LastActionSequence + 1, Epoch: w.practice.Epoch, Command: name, Choice: choice})
	}
	must := func(name string, choice int) {
		t.Helper()
		if err := cmd(name, choice); err != nil {
			t.Fatal(name, choice, err)
		}
	}
	for _, bad := range []int{0, -1, 4, 50} {
		if cmd("lich", bad) == nil || w.Players[17].RoomID != "hub" || w.practice.LichPhase != 0 {
			t.Fatal("bad preset", bad)
		}
	}
	for phase := 1; phase <= 3; phase++ {
		h := w.Players[17]
		h.Resources.HP = float32(50 + phase)
		hubEpoch := w.practice.Epoch
		must("lich", phase)
		if w.practice.Epoch != hubEpoch+1 {
			t.Fatal("missing scene cut")
		}
		if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Epoch: hubEpoch, Sequence: h.LastActionSequence + 1}); err == nil {
			t.Fatal("hub click became an arena attack")
		}
		if err := w.ApplyInput(h.ID, p.Input{Epoch: hubEpoch, Sequence: h.Input.Sequence + 1, Move: p.Vec2{Y: 1}}); err == nil {
			t.Fatal("hub movement leaked into the arena")
		}
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		if s.King != nil || s.Lich == nil || s.Lich.Phase != phase || s.Training.LichPhase != phase || h.RoomID != "lich" || !w.inCombat() {
			t.Fatalf("preset %d: %+v %+v", phase, s.Lich, s.Training)
		}
		for _, door := range w.Dungeon.RoomDoors(w.Dungeon.Room("lich")) {
			if !door.Closed {
				t.Fatal("open arena")
			}
		}
		beforePos := h.Position
		if cmd("lich", 1) == nil || w.practice.LichPhase != phase {
			t.Fatal("in-combat shortcut")
		}
		w.damagePlayer(h, 9999)
		w.Step(config.FixedDelta)
		if !w.Defeat || w.Victory {
			t.Fatal("missing training loss")
		}
		epoch := w.practice.Epoch
		must("repeat", 0)
		w.Step(config.FixedDelta)
		s = w.Snapshot()
		h = w.Players[17]
		if s.Defeat || s.Victory || s.Lich == nil || s.Lich.Phase != phase || w.practice.Epoch != epoch+1 || h.Dead || h.Resources.HP != float32(50+phase) || h.Position.Distance(beforePos) > .05 {
			t.Fatalf("retry %d: hero=%+v lich=%+v", phase, h, s.Lich)
		}
		must("center", 0)
		w.Step(config.FixedDelta)
		s = w.Snapshot()
		if s.Lich != nil || s.King != nil || len(s.Enemies) != 0 || w.Players[17].RoomID != "hub" || s.Victory || s.Defeat {
			t.Fatal("stale encounter after returning", s.Lich)
		}
	}
	// The normal walking entrance also starts the full fight on a fresh visit.
	fresh, err := NewWorldWithLayout(19, dungeon.TrainingLayout(19))
	if err != nil {
		t.Fatal(err)
	}
	fresh.EnableTraining("off")
	if err = fresh.AddPlayer(7, "Walker", p.Ranger); err != nil {
		t.Fatal(err)
	}
	g := fresh.Dungeon.Opening(fresh.Dungeon.Neighbors("lich")[0])
	fresh.Players[7].Position = g.Position.Add(g.Inward.Mul(2))
	fresh.Step(config.FixedDelta)
	if boss := fresh.Snapshot().Lich; boss == nil || boss.Phase != 1 {
		t.Fatalf("walking entry = %+v", boss)
	}
}
