package render

import (
	"testing"

	"dungeonforge/internal/protocol"
)

func TestSkillMouseSelection(t *testing.T) {
	p := protocol.PlayerState{Skills: map[protocol.AbilitySlot]protocol.SkillID{"Q": protocol.Cleave, "R": protocol.Aegis}}
	var s slotSelection
	gesture := func(from, to protocol.AbilitySlot) protocol.Action {
		s.update(p, from, true, false)
		a, _ := s.update(p, to, false, true)
		return a
	}
	if gesture("Q", "Q").Kind != "" || gesture("R", "R") != (protocol.Action{Kind: protocol.ActionSwapSkills, Slot: "Q", TargetSlot: "R"}) {
		t.Fatal("two clicks did not swap")
	}
	if gesture("Q", "E") != (protocol.Action{Kind: protocol.ActionSwapSkills, Slot: "Q", TargetSlot: "E"}) {
		t.Fatal("drag to empty slot failed")
	}
	if gesture("E", "Q").Kind != "" || gesture("R", "").Kind != "" || gesture("R", "R").Kind != "" || gesture("R", "R").Kind != "" {
		t.Fatal("invalid drag or cancel sent an action")
	}
}
