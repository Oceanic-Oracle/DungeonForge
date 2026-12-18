package simulation

import (
	"dungeonforge/internal/protocol"
	"fmt"
	"testing"
)

func TestBasicRewardSample(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	counts := map[string]int{}
	for i := 0; i < 10000; i++ {
		seen := map[string]bool{}
		for _, o := range w.rollOffer(p, fmt.Sprint(i)).Choices {
			k := string(o.Upgrade.Ability)
			if o.Skill != "" {
				k = "skill"
			} else if k != "" {
				if seen[k] {
					t.Fatal("duplicate ability", k)
				}
				counts["upgrade slots"]++
				seen["upgrade"] = true
				counts[k+" "+o.Upgrade.Rarity]++
			} else {
				continue
			}
			counts[k+" slots"]++
			seen[k] = true
		}
		for k := range seen {
			counts[k+" offers"]++
		}
		if seen["dash"] && seen["basic_attack"] {
			counts["both"]++
		}
	}
	t.Log(counts)
	if counts["both"] == 0 || counts["basic_attack Common"] <= counts["basic_attack Legendary"] || counts["basic_attack Legendary"] == 0 {
		t.Fatal(counts)
	}
}
