package render

import (
	"strings"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func TestDashTooltip(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	for class := range config.Classes {
		p := protocol.PlayerState{Class: class, Upgrades: make(protocol.Upgrades)}
		russian = false
		cost, lines := dashTooltip(p)
		if cost != "20 mana" || len(lines) != 1 || !strings.Contains(lines[0], "1.20") {
			t.Fatal(cost, lines)
		}
		for _, r := range config.UpgradeRarities {
			p.Upgrades[protocol.Upgrade{Ability: protocol.Dash, Rarity: r}] = true
		}
		cost, lines = dashTooltip(p)
		mana, cd := "15 mana", "1.20"
		if class == protocol.Ranger {
			mana, cd = "20 mana", "0.96"
		}
		if cost != mana || len(lines) != 5 || !strings.Contains(lines[0], cd) || !strings.Contains(lines[0], cost) {
			t.Fatal(cost, lines)
		}
		for i, r := range config.UpgradeRarities {
			russian = false
			english := dashDescription(class, r)
			russian = true
			ru := dashDescription(class, r)
			if english == "" || english == ru || !strings.Contains(lines[i+1], english) || strings.Contains(ru, "%!") {
				t.Fatal(class, r, english, ru)
			}
		}
	}
}
