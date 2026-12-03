package view

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestRangerCanSeeOwnArmedTrap(t *testing.T) {
	own := protocol.TrapState{OwnerID: 7, Armed: true}
	if !TrapVisible(own, 7) {
		t.Fatal("own armed trap is hidden")
	}
	if TrapVisible(own, 8) {
		t.Fatal("other armed trap should remain hidden")
	}
	hostile := protocol.TrapState{OwnerID: 9, Hostile: true, ArmTime: .5}
	if !TrapVisible(hostile, 7) {
		t.Fatal("trap placement must be visible")
	}
}
