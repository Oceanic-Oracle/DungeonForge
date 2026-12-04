package ai

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestArcherFlankAimStaysNearTarget(t *testing.T) {
	b := NewArcherBrain(10)
	obs := observation()
	for i := 0; i < 20; i++ {
		aim := b.calculateAim(obs, AimFlank)
		if aim.Distance(obs.TargetPosition) > 1.4 {
			t.Fatalf("flank aim is too inaccurate: aim=%+v target=%+v", aim, obs.TargetPosition)
		}
	}
}

func TestArcherUsesFlankShotsSparingly(t *testing.T) {
	b := NewArcherBrain(11)
	flank := 0
	for i := 0; i < 1000; i++ {
		if b.chooseAimMode() == AimFlank {
			flank++
		}
	}
	if flank > 100 {
		t.Fatalf("too many inaccurate flank shots: %d/1000", flank)
	}
}

func TestArcherDirectAimUsesCurrentTargetPosition(t *testing.T) {
	b := NewArcherBrain(12)
	obs := observation()
	target := protocol.Vec2{X: 8}
	obs.TargetPosition = target
	if aim := b.calculateAim(obs, AimDirect); aim != target {
		t.Fatalf("direct aim=%+v, want %+v", aim, target)
	}
}
