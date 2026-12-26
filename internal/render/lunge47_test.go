package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestWarrior47SwingUsesAuthoritativeClock(t *testing.T) {
	e := p.EnemyState{Kind: p.SkeletonWarrior, State: "lunge", PhaseTick: 30}
	for _, s := range []struct {
		frame float64
		want  float32
	}{{29, 0}, {30, 0}, {42, .4}, {48, config.LungeImpact}, {60, 1}} {
		v, ok := warriorSwingProgress(e, s.frame)
		if !ok || v != s.want {
			t.Fatalf("frame %.1f progress %.2f want %.2f", s.frame, v, s.want)
		}
	}
	e.State = "recover"
	if _, ok := warriorSwingProgress(e, 62); ok {
		t.Fatal("miss recovery is not a second swing")
	}
}
