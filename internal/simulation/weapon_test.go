package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func TestBasicProjectilesReleaseFromVisibleWeapon(t *testing.T) {
	tests := []struct {
		class    protocol.ClassID
		kind     protocol.ProjectileKind
		side, up float32
		forward  float32
	}{
		{protocol.Ranger, protocol.Arrow, -.187, 1.114, 1.355},
		{protocol.Cleric, protocol.Bolt, -.446, 1.18, .94},
	}
	for _, test := range tests {
		w, p := newTestWorld(t, test.class)
		p.Position = protocol.Vec2{}
		p.Aim = protocol.Vec2{Y: 1}
		if err := w.attack(p); err != nil {
			t.Fatal(err)
		}
		if len(w.Projectiles) != 0 || !p.AttackPending {
			t.Fatal("projectile spawned before the release animation")
		}
		for step := 0; step < 30 && len(w.Projectiles) == 0; step++ {
			w.updatePlayerAttack(p, config.FixedDelta)
		}
		if len(w.Projectiles) != 1 {
			t.Fatal("missing release projectile")
		}
		for _, projectile := range w.Projectiles {
			if projectile.Kind != test.kind || projectile.Height != test.up {
				t.Fatalf("wrong projectile %+v", projectile)
			}
			if projectile.Position.X < test.side-.001 || projectile.Position.X > test.side+.001 || projectile.Position.Y < test.forward-.001 || projectile.Position.Y > test.forward+.001 {
				t.Fatalf("projectile does not start at weapon: %+v", projectile.Position)
			}
			if projectile.SpawnPosition != projectile.Position {
				t.Fatal("spawn position not replicated")
			}
		}
		if !p.AttackPending || !p.AttackHitDone {
			t.Fatal("attack recovery was skipped")
		}
	}
}

func TestBasicProjectilesUseAimFromReleaseTick(t *testing.T) {
	for _, class := range []protocol.ClassID{protocol.Ranger, protocol.Cleric} {
		w, p := newTestWorld(t, class)
		p.Aim = protocol.Vec2{Y: 1}
		if err := w.attack(p); err != nil {
			t.Fatal(err)
		}
		for p.AttackStateLeft-config.FixedDelta > p.AttackDuration*.5 {
			w.updatePlayers(config.FixedDelta)
		}
		aim := protocol.Vec2{X: 1}
		if err := w.ApplyInput(p.ID, protocol.Input{Sequence: 1, Aim: aim}); err != nil {
			t.Fatal(err)
		}
		w.updatePlayers(config.FixedDelta)
		if len(w.Projectiles) != 1 {
			t.Fatalf("%v: expected one projectile on release", class)
		}
		origin, _ := weaponMuzzle(p.Position, aim, class)
		for _, shot := range w.Projectiles {
			if shot.SpawnPosition != origin || shot.Velocity != aim.Mul(config.Classes[class].ProjectileSpeed) {
				t.Fatalf("%v: wrong release position or velocity: %+v", class, shot)
			}
		}
	}
}

func TestSkeletonClericReleasesBoltDuringStaffCast(t *testing.T) {
	w, p, cleric, _ := clericTestWorld(t)
	cleric.HealCharges = 0
	cleric.Damage = 12
	w.updateCleric(cleric, p, config.FixedDelta)
	if cleric.State != "shoot" || len(w.Projectiles) != 0 {
		t.Fatal("skeleton cleric did not telegraph its shot")
	}
	for step := 0; step < 30 && len(w.Projectiles) == 0; step++ {
		w.updateCleric(cleric, p, config.FixedDelta)
	}
	if len(w.Projectiles) != 1 {
		t.Fatal("skeleton cleric did not release its bolt")
	}
	for _, projectile := range w.Projectiles {
		if projectile.Height != 1 {
			t.Fatalf("bolt height = %v, want staff tip height", projectile.Height)
		}
	}
}
