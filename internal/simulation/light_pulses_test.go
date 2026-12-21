package simulation

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestWavePulseRecordsOnlyActualContacts(t *testing.T) {
	w, h := newTestWorld(t, p.Cleric)
	h.Position = p.Vec2{}
	w.Players[2] = &Player{ID: 2, Position: p.Vec2{X: 1}, RootedUntil: 5}
	w.Players[3] = &Player{ID: 3, Position: p.Vec2{Y: 1}}
	e := dummyTarget(w, 80, 1, 1)
	at := e.Position
	dummyTarget(w, 81, 6, 0)
	w.applySkill(h, p.Wave, h.Aim, h.Position)
	s := w.Snapshot()
	if len(s.LightPulses) != 1 || s.Areas[0].Owner != h.ID {
		t.Fatal(s.Areas, s.LightPulses)
	}
	a := s.LightPulses[0]
	if a.Owner != h.ID || a.Tick != w.Tick || len(a.Allies) != 1 || a.Allies[0].ID != 2 || len(a.Foes) != 1 || a.Foes[0].At != at || e.Position == at {
		t.Fatal(a)
	}
	w.Dungeon.Doors["warrior_in"].Closed = true
	h.Position = p.Vec2{Y: 13}
	w.Players[2].Position = p.Vec2{Y: 15}
	w.Players[2].SlowUntil = 5
	dummyTarget(w, 82, 0, 15)
	w.applySkill(h, p.Wave, h.Aim, h.Position)
	miss := w.Snapshot().LightPulses[1]
	if len(miss.Foes)+len(miss.Allies) != 0 {
		t.Fatal(miss)
	}
}
func TestSanctuaryPulseLifecycle(t *testing.T) {
	for _, n := range []int{8, 10} {
		w, h := newTestWorld(t, p.Cleric)
		h.Position = p.Vec2{}
		if n == 10 {
			grantSkill(h, p.Sanctuary, "Epic", "Legendary")
		}
		w.applySkill(h, p.Sanctuary, h.Aim, h.Position)
		if (n == 10) != (len(w.lightPulses) == 1 && w.lightPulses[0].Grant) {
			t.Fatal(w.lightPulses)
		}
		for i := 1; i <= n; i++ {
			h.Position.X = 0
			if i == 2 {
				h.Position.X = 7
			}
			before := len(w.lightPulses)
			advanceClericEffects(w, 30)
			if len(w.lightPulses) != before+1 {
				t.Fatal(i)
			}
			pulse := w.lightPulses[before]
			if pulse.Tick != uint64(i*30) || pulse.Grant || pulse.Skill != p.Sanctuary || (len(pulse.Allies) > 0) != (i != 2) {
				t.Fatal(i, pulse)
			}
		}
		if w.sanctified(h) || len(w.Snapshot().Areas) != 0 {
			t.Fatal("seal outlived final pulse")
		}
	}
}

func TestLightPulsesTrainingRepeat(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("")
	if err = w.AddPlayer(1, "Hero", p.Cleric); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	w.applySkill(h, p.Wave, h.Aim, h.Position)
	w.applySkill(h, p.Sanctuary, h.Aim, h.Position)
	if err = w.resetTraining(h, "repeat", ""); err != nil {
		t.Fatal(err)
	}
	snap := w.Snapshot()
	if len(snap.LightPulses)+len(snap.Areas) != 0 {
		t.Fatal("old light in a new encounter")
	}
}
