package simulation

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestDashBlockedBySlowNetAndStun(t *testing.T) {
	tests := []struct {
		name  string
		apply func(*Player, float32)
	}{
		{name: "trap slow", apply: func(p *Player, until float32) { p.SlowUntil = until }},
		{name: "net", apply: func(p *Player, until float32) { p.RootedUntil = until }},
		{name: "stun", apply: func(p *Player, until float32) { p.StunnedUntil = until }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w, p := newTestWorld(t, protocol.Ranger)
			p.Aim = protocol.Vec2{X: 1}
			test.apply(p, w.Time+2)
			position, mana := p.Position, p.Resources.Mana
			if err := w.dash(p); err == nil {
				t.Fatal("dash accepted under control")
			}
			if p.Position != position || p.Resources.Mana != mana || p.DashCooldown != 0 || len(w.DashEffects) != 0 {
				t.Fatal("blocked dash consumed resources or moved player")
			}
			w.Time += 3
			if err := w.dash(p); err != nil {
				t.Fatalf("dash still blocked after control expired: %v", err)
			}
		})
	}
}
