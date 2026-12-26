package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
	"strings"
)

var basicEffects = map[protocol.ClassID]map[string]string{
	protocol.Guardian: {"Rare": "Every third swing that hits deals +50% damage.", "Epic": "Every fifth swing that hits restores 5 HP.", "Legendary": "Every third swing that hits sends a 6 m wave for 15 damage per enemy."},
	protocol.Ranger:   {"Rare": "+25% arrow speed.", "Epic": "The main arrow pierces once, dealing 50% damage to the next enemy.", "Legendary": "Every third shot adds two arrows at +/-12 degrees for 40% damage each."},
	protocol.Cleric:   {"Rare": "Recover 3 mana on bolt hit.", "Epic": "Every fourth bolt hit heals the most injured ally within 8 m for 6 HP, including you.", "Legendary": "Bolts hit up to two other nearest visible enemies within 4 m for 8 damage each."},
}

func basicDescription(class protocol.ClassID, r string) string {
	if r == "Common" {
		return Text("+15% basic attack damage.")
	}
	return Text(basicEffects[class][r])
}

func basicTooltip(p protocol.PlayerState) (string, []string) {
	lines := []string{Text("Basic attack")}
	var counters []string
	for _, rarity := range config.UpgradeRarities {
		if !p.Upgrades.Basic(rarity) {
			continue
		}
		count, period := 0, 0
		switch p.Class {
		case protocol.Guardian:
			switch rarity {
			case "Rare":
				count, period = p.BasicProgress.Rare, config.SwordCritEvery
			case "Epic":
				count, period = p.BasicProgress.Epic, config.SwordHealEvery
			case "Legendary":
				count, period = p.BasicProgress.Legendary, config.SwordWaveEvery
			}
		case protocol.Ranger:
			if rarity == "Legendary" {
				count, period = p.BasicProgress.Legendary, config.FanEvery
			}
		case protocol.Cleric:
			if rarity == "Epic" {
				count, period = p.BasicProgress.Epic, config.BoltHealEvery
			}
		}
		label := Text(rarity)
		if period > 0 {
			v := fmt.Sprintf("%d/%d", count, period)
			counters = append(counters, v)
			label += " " + v
		}
		lines = append(lines, label+" - "+basicDescription(p.Class, rarity))
	}
	if p.Class == protocol.Guardian {
		lines = append(lines, altarText("Step into reach. The third cut briefly staggers non-boss foes.", "Шаг к цели при взмахе. Третий удар ненадолго пошатывает обычных врагов."), altarText("Solo: countercut within 1 s of taking damage to recover up to 6 HP.", "Соло: попади мечом за 1 с после ранения, чтобы вернуть до 6 HP."))
	}
	return strings.Join(counters, "  "), lines
}
