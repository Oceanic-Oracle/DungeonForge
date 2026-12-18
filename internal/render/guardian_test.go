package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"strings"
	"testing"
)

func TestGuardianRewardsAndTooltips(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	for class, skills := range config.UpgradeableSkills {
		for _, id := range skills {
			p := protocol.PlayerState{Class: class, Skills: map[protocol.AbilitySlot]protocol.SkillID{"Q": id}, Upgrades: protocol.Upgrades{}}
			for _, r := range config.UpgradeRarities {
				p.Upgrades[protocol.Upgrade{Ability: id, Rarity: r}] = true
			}
			a := view.Assigned(p, "Q")
			if id == protocol.HolyFire && (a.Mana != 20 || !strings.Contains(skillCardEffect(id, a), "76")) || id == protocol.Wave && a.Cooldown != 9 {
				t.Fatal(a)
			}
			if id == protocol.Rain && !strings.Contains(skillCardEffect(id, a), "120") {
				t.Fatal(a)
			}
			if id == protocol.Shout && a.Cooldown != 10 || id == protocol.Aegis && a.Mana != 25 || id == protocol.Avatar && a.Mana != 60 {
				t.Fatal(a)
			}
			for _, ru := range []bool{false, true} {
				russian = ru
				lines := skillTooltip(p, id, a)
				if len(lines) != 6 || !strings.Contains(lines[0], Text(a.Name)) || strings.Contains(lines[1], "%!") {
					t.Fatal(lines)
				}
				for i, r := range config.UpgradeRarities {
					u := protocol.Upgrade{Ability: id, Rarity: r}
					title, desc, rarity, detail := rewardInfo(p, protocol.Reward{Upgrade: u}, false)
					if title != Text(a.Name) || desc == "" || ru && desc == skillUpgrades[id][r] || rarity != r || !strings.Contains(detail, Text(r)) || !strings.Contains(lines[2+i], desc) {
						t.Fatal(id, r, title, desc, detail)
					}
				}
			}
		}
	}
}
