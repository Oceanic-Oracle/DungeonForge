package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"strings"
	"testing"
)

func TestBasicTooltipAndRewards(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	for class, want := range map[protocol.ClassID]string{protocol.Guardian: "1/3  2/5  0/3", protocol.Ranger: "0/3", protocol.Cleric: "2/4"} {
		p := protocol.PlayerState{Class: class, Upgrades: protocol.Upgrades{}, BasicProgress: protocol.BasicProgress{Rare: 1, Epic: 2}}
		for _, r := range config.UpgradeRarities {
			u := protocol.Upgrade{Ability: protocol.BasicAttack, Rarity: r}
			p.Upgrades[u] = true
			russian = false
			_, english, _, _ := rewardInfo(p, protocol.Reward{Upgrade: u}, false)
			russian = true
			title, desc, rarity, details := rewardInfo(p, protocol.Reward{Upgrade: u}, false)
			if title != "Улучшение атаки" || desc == "" || desc == english || rarity != r || details != Text(r) {
				t.Fatal(class, r, title, desc, details)
			}
		}
		progress, lines := basicTooltip(p)
		if progress != want || len(lines) != 5 || !strings.Contains(lines[4], Text("Legendary")) {
			t.Fatal(progress, lines)
		}
	}
}
