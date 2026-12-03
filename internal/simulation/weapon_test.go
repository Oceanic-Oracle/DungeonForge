package simulation

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestBasicProjectilesStartAtVisibleWeapon(t *testing.T) {
	tests := []struct {
		class  protocol.ClassID
		kind   protocol.ProjectileKind
		height float32
	}{{protocol.Ranger, protocol.Arrow, 1.05}, {protocol.Cleric, protocol.Bolt, 1.9}}
	for _, test := range tests {
		w, p := newTestWorld(t, test.class)
		p.Position = protocol.Vec2{}
		p.Aim = protocol.Vec2{Y: 1}
		if err := w.attack(p); err != nil {
			t.Fatal(err)
		}
		if len(w.Projectiles) != 1 {
			t.Fatal("missing projectile")
		}
		for _, projectile := range w.Projectiles {
			if projectile.Kind != test.kind || projectile.Height != test.height {
				t.Fatalf("wrong projectile %+v", projectile)
			}
			if projectile.Position.X < .45 || projectile.Position.X > .6 {
				t.Fatalf("projectile starts at feet: %+v", projectile.Position)
			}
			if projectile.SpawnPosition != projectile.Position {
				t.Fatal("spawn position not replicated")
			}
		}
	}
}
