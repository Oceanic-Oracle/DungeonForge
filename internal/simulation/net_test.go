package simulation

import (
	"testing"

	"dungeonforge/internal/protocol"
)

func TestNetFliesOverBystanderAndLandsOnTarget(t *testing.T) {
	w, target := newTestWorld(t, protocol.Guardian)
	if err := w.AddPlayer(2, "Other", protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	other := w.Players[2]
	other.Position = protocol.Vec2{}
	target.Position = protocol.Vec2{X: 4}
	w.throwNet(50, protocol.Vec2{X: -4}, target.Position)
	w.updateProjectiles(1.0 / 3)
	if len(w.Projectiles) != 1 || other.RootedUntil != 0 || target.RootedUntil != 0 {
		t.Fatal("net caught a player before landing")
	}
	for _, p := range w.Projectiles {
		if p.Height < 2.8 || p.Position.Length() > .001 {
			t.Fatalf("expected a high arc at midpoint, got %+v", p)
		}
	}
	w.updateProjectiles(.2)
	for _, p := range w.Projectiles {
		if p.Height >= 2.8 {
			t.Fatal("net did not descend")
		}
	}
	w.updateProjectiles(.2)
	if len(w.Projectiles) != 0 || target.RootedUntil != w.Time+1.5 || other.RootedUntil != 0 {
		t.Fatal("net failed to catch only the landing target")
	}
}

func TestNetCanBeDodgedAndCannotCrossWall(t *testing.T) {
	for _, test := range []struct {
		name        string
		aim, player float32
	}{
		{"dodged", 3, 4}, {"wall", 10, 10},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, p := newTestWorld(t, protocol.Guardian)
			p.Position = protocol.Vec2{X: test.aim}
			w.throwNet(50, protocol.Vec2{}, p.Position)
			p.Position.X = test.player
			w.updateProjectiles(1)
			if len(w.Projectiles) != 0 || p.RootedUntil != 0 {
				t.Fatal("missed net should vanish without rooting")
			}
		})
	}
}
