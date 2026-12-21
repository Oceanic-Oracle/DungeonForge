package dungeon

import (
	"dungeonforge/internal/protocol"
	"reflect"
	"testing"
)

func TestTraitGeneration(t *testing.T) {
	seen := map[protocol.Trait]bool{}
	for seed := int64(1); seed <= 25; seed++ {
		g, err := Generate(seed)
		if err != nil || g.Fallback {
			t.Fatal(seed, err)
		}
		base, err := Generate(seed)
		if err != nil {
			t.Fatal(err)
		}
		base.OverrideTrait("off")
		for _, mode := range []string{"auto", "trail", "thunder", "commander"} {
			g.OverrideTrait(mode)
			count := 0
			for i, r := range g.Layout.Rooms {
				for j, s := range r.Spawns {
					if s.Trait == "" {
						continue
					}
					count++
					if i != 11 || s.Elite || map[protocol.Trait]protocol.EnemyKind{protocol.BurningTrail: W, protocol.ThunderMark: A, protocol.Commander: C}[s.Trait] != s.Kind {
						t.Fatal(seed, i, s)
					}
					for _, prev := range r.Spawns[:j] {
						if prev.Kind == s.Kind {
							t.Fatal("unstable carrier")
						}
					}
					if mode == "auto" {
						seen[s.Trait] = true
					} else if string(s.Trait) != mode {
						t.Fatal(mode, s)
					}
				}
			}
			if count != 1 {
				t.Fatal(count)
			}
			g.OverrideTrait("off")
			if !reflect.DeepEqual(g.Layout, base.Layout) {
				t.Fatal("changed layout", seed)
			}
		}
	}
	if len(seen) != 3 {
		t.Fatal(seen)
	}
}
