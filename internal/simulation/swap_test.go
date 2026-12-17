package simulation

import (
	"testing"

	"dungeonforge/internal/protocol"
)

func TestSkillSwap(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	p.Skills["Q"], p.Skills["R"] = protocol.Cleave, protocol.Aegis
	p.Cooldowns[protocol.Cleave] = 3
	p.StunnedUntil = w.Time + 2
	swap := func(from, to protocol.AbilitySlot) error {
		return w.ApplyAction(p.ID, protocol.Action{Sequence: p.LastActionSequence + 1, Kind: protocol.ActionSwapSkills, Slot: from, TargetSlot: to})
	}
	if swap("Q", "R") != nil || p.Skills["Q"] != protocol.Aegis || p.Skills["R"] != protocol.Cleave {
		t.Fatal("swap failed")
	}
	if swap("R", "E") != nil || len(p.Skills) != 2 || playerState(p).Cooldowns["E"] != 3 {
		t.Fatal("cooldown did not follow skill into empty slot")
	}
	if swap("R", "Q") == nil || swap("E", "X") == nil || swap("Q", "Q") == nil || len(p.RewardHistory) != 0 || p.Level != 1 {
		t.Fatal("invalid swap or progression change")
	}
}
