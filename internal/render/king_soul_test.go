package render

import (
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func TestKingRuneWindup(t *testing.T) {
	for _, tc := range []struct {
		action protocol.KingAction
		load   float32
	}{
		{protocol.Sweep, config.KingSweepLoadTicks},
		{protocol.KingHew, kingHewLoad * config.KingHewTicks},
	} {
		k := &protocol.KingState{Action: tc.action}
		if kingRuneCharge(k, 0) != 0 || kingRuneCharge(k, tc.load/2) != .5 || kingRuneCharge(k, tc.load) != 1 {
			t.Fatal("runes did not charge with windup", tc.action)
		}
		k.LastAction, k.Action = tc.action, protocol.Recover
		if kingRuneCharge(k, 0) != 1 || kingRuneCharge(k, config.KingComboRecovery) != 0 {
			t.Fatal("runes did not fade before next attack", tc.action)
		}
	}
	if kingRuneCharge(&protocol.KingState{Action: protocol.KingBash}, config.KingBashTicks) != 0 {
		t.Fatal("fist strike signalled a sword attack")
	}
}

func TestKingSoulFireFollowsPose(t *testing.T) {
	k := &protocol.KingState{Phase: 1, Action: protocol.Approach}
	if kingSoulFire(k, royalPose{}, 0) != 0 {
		t.Fatal("fire before transformation")
	}
	k.Phase, k.Action = 2, protocol.Roar
	if kingSoulFire(k, royalPose{}, .44*config.KingRoarTicks) != 0 || kingSoulFire(k, royalPose{}, config.KingRoarTicks) != 1 {
		t.Fatal("fire must rise between planting the blade and roaring")
	}
	k.Action = protocol.Exposed
	for _, duration := range []float32{config.KingExposed, config.KingLastExposed} {
		at := func(age float32) float32 {
			return kingSoulFire(k, exhaustedKing(age, duration), age)
		}
		if at(0) <= 0 || at(duration/2) != 0 || at(duration) != 1 {
			t.Fatal("fire did not die down and return with the exposed pose", duration)
		}
	}
}
