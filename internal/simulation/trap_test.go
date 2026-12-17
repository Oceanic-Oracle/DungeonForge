package simulation

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestRangerPlacesTrapUnderSelf(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Skills[protocol.SlotE] = protocol.Snare
	p.Aim = protocol.Vec2{X: 1}
	if err := w.useAbility(p, protocol.SlotE); err != nil {
		t.Fatal(err)
	}
	if len(w.Traps) != 1 {
		t.Fatalf("got %d traps", len(w.Traps))
	}
	for _, trap := range w.Traps {
		if trap.Position != p.Position || trap.Hostile {
			t.Fatalf("trap is not under Ranger: %+v, Ranger %+v", trap, p.Position)
		}
	}
}

func TestTriggeredTrapRemainsBrieflyVisible(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	p.Position = protocol.Vec2{}
	id := w.newID()
	w.Traps[id] = &Trap{ID: id, Position: protocol.Vec2{}, Hostile: true, Life: 20}
	w.updateTraps(1.0 / 30)
	trap := w.Traps[id]
	if trap == nil || !trap.Triggered || trap.Life <= 0 {
		t.Fatal("triggered trap disappeared immediately")
	}
	if p.SlowUntil <= w.Time {
		t.Fatal("trap did not apply slow")
	}
	state := w.Snapshot().Traps[0]
	if !state.Triggered {
		t.Fatal("triggered visibility not replicated")
	}
	w.updateTraps(.2)
	if w.Traps[id] == nil {
		t.Fatal("trap did not remain visible")
	}
	w.updateTraps(.3)
	if w.Traps[id] != nil {
		t.Fatal("revealed trap did not expire")
	}
}
