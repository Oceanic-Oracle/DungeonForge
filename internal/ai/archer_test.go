package ai

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func observation() Observation {
	return Observation{TargetID: 1, HasTarget: true, Visible: true, Distance: 8, SelfPosition: protocol.Vec2{}, TargetPosition: protocol.Vec2{X: 8}, TargetVelocity: protocol.Vec2{Y: 2}}
}

func runUntil(t *testing.T, b *ArcherBrain, limit int, predicate func(Decision) bool) Decision {
	t.Helper()
	for i := 0; i < limit; i++ {
		d := b.Step(1.0/30, observation())
		if predicate(d) {
			return d
		}
	}
	t.Fatal("decision not reached")
	return Decision{}
}

func TestArcherFiresProjectileDecision(t *testing.T) {
	b := NewArcherBrain(1)
	d := runUntil(t, b, 100, func(d Decision) bool { return d.Fire })
	if d.Aim == (protocol.Vec2{}) {
		t.Fatal("missing aim")
	}
}

func TestArcherRetreatsInsteadOfUsingEverything(t *testing.T) {
	b := NewArcherBrain(2)
	obs := observation()
	obs.Distance = 2
	obs.TargetPosition = protocol.Vec2{X: 2}
	d := b.Step(1.0/30, obs)
	if !d.Retreat || d.State != Retreat {
		t.Fatalf("got %+v", d)
	}
	if d.Fire || d.PlaceTrap || d.ThrowNet {
		t.Fatal("combined exclusive special actions")
	}
}

func TestArcherTrapAndNetHaveWindup(t *testing.T) {
	b := NewArcherBrain(3)
	runUntil(t, b, 100, func(d Decision) bool { return d.State == PlaceTrap })
	placed := false
	for i := 0; i < 30; i++ {
		if b.Step(1.0/30, observation()).PlaceTrap {
			placed = true
		}
	}
	if !placed {
		t.Fatal("trap never placed")
	}
	runUntil(t, b, 400, func(d Decision) bool { return d.State == ThrowNet })
	thrown := false
	for i := 0; i < 35; i++ {
		if b.Step(1.0/30, observation()).ThrowNet {
			thrown = true
		}
	}
	if !thrown {
		t.Fatal("net never thrown")
	}
}

func TestDeadBrainDoesNothing(t *testing.T) {
	b := NewArcherBrain(1)
	b.Kill()
	d := b.Step(1, observation())
	if d.State != Dead || d.Fire || d.Move != (protocol.Vec2{}) {
		t.Fatalf("got %+v", d)
	}
}
func TestReleaseBeforeRecovery(t *testing.T) {
	b := NewArcherBrain(3)
	b.netCooldown = 0
	obs := observation()
	if d := b.Step(1.0/30, obs); d.State != ThrowNet {
		t.Fatalf("no windup %+v", d)
	}
	for tick := 1; tick <= 27; tick++ {
		d := b.Step(1.0/30, obs)
		if d.ThrowNet != (tick == 15) || (tick >= 15 && tick < 27 && d.State != RecoverNet) {
			t.Fatalf("tick %d %+v", tick, d)
		}
	}
}

func TestArcherShotGivesAStationaryApproachWindow(t *testing.T) {
	b := NewArcherBrain(7)
	release := runUntil(t, b, 100, func(d Decision) bool { return d.Fire })
	if release.State != Settle || release.Move != (protocol.Vec2{}) {
		t.Fatal(release)
	}
	obs := observation()
	obs.Distance = 2
	for i := 0; i < 9; i++ {
		d := b.Step(1.0/30, obs)
		if d.State != Settle || d.Move != (protocol.Vec2{}) || d.Fire || d.Retreat || d.PlaceTrap || d.ThrowNet {
			t.Fatal(i, d)
		}
	}
}
