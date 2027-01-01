package render

import (
	"fmt"
	"maps"
	"math"
	"strconv"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Comparisons derive from the same authoritative definitions as reward
// application. Only describe a numeric change when its meaning is known;
// keep the original qualitative effect for special / conditional mechanics.
func comparisonValue(label string, before, after float32, unit string) string {
	if before == after {
		return ""
	}
	n := func(v float32) string { return strconv.FormatFloat(math.Round(float64(v)*100)/100, 'f', -1, 64) }
	s := label + ": " + n(before) + " → " + n(after)
	if unit != "" {
		s += " " + unit
	}
	return s
}

func retainedUpgrades(h p.PlayerState, id p.SkillID) int {
	n := 0
	for _, r := range config.UpgradeRarities {
		if h.Upgrades[p.Upgrade{Ability: id, Rarity: r}] {
			n++
		}
	}
	return n
}

func rewardComparison(h p.PlayerState, o p.Reward, slot bool) string {
	if o.Skill != "" {
		if n := retainedUpgrades(h, o.Skill); n > 0 {
			return fmt.Sprintf(altarText("Saved upgrades: %d", "Сохранено улучшений: %d"), n)
		}
		return ""
	}
	if slot {
		return ""
	}
	u := o.Upgrade
	r := h.Resources
	sec := altarText("s", "с")
	if u.Ability == "" {
		switch o.Stat {
		case "resource":
			if h.Class == p.Cleric && r.MaxOrdinary > 0 {
				return comparisonValue(altarText("Max cells", "Макс. ячеек"), float32(r.MaxOrdinary), float32(r.MaxOrdinary+1), "")
			}
			if h.Class != p.Cleric && r.MaxMana > 0 {
				return comparisonValue(altarText("Max mana", "Макс. мана"), r.MaxMana, r.MaxMana+20, "")
			}
		case "health":
			if r.MaxHP > 0 {
				return comparisonValue(altarText("Max HP", "Макс. ОЗ"), r.MaxHP, r.MaxHP+25, "")
			}
		}
		return ""
	}
	if h.Upgrades[u] || u.Rarity == "" {
		return ""
	}
	// These upgrades affect another hero only. Retain the offer and its
	// mechanics; make the requirement explicit regardless of party size.
	if u.Ability == p.Heal && u.Rarity == "Legendary" || u.Ability == p.Shout && u.Rarity == "Legendary" || h.Class == p.Cleric && u.Ability == p.Dash && u.Rarity == "Epic" {
		return altarText("Requires another hero", "Нужен другой герой")
	}
	after := maps.Clone(h.Upgrades)
	if after == nil {
		after = p.Upgrades{}
	}
	after[u] = true
	if u.Ability == p.BasicAttack {
		// The common upgrade is a constant multiplier on the basic attack.
		// Don't claim class damage or DPS: solo definitions, sword steps,
		// criticals and relics all vary.
		if u.Rarity == "Common" {
			return comparisonValue(altarText("Base multiplier", "Множитель урона"), 100, 100*config.BasicDamage, "%")
		}
	} else if u.Ability == p.Dash {
		m1, c1 := config.DashStats(h.Class, h.Upgrades)
		m2, c2 := config.DashStats(h.Class, after)
		if m1 != m2 {
			return comparisonValue(altarText("Mana cost", "Мана"), m1, m2, "")
		}
		// Same relic factor as the actual dash and tooltip.
		mult := 1 - config.RelicBonus(h.Relics, p.Sundial)
		if c1 != c2 {
			return comparisonValue(altarText("Cooldown", "КД"), c1*mult, c2*mult, sec)
		}
	} else if a, ok := config.Classes[h.Class].Abilities[u.Ability]; ok {
		id := u.Ability
		b1, b2 := config.SkillStats(id, a, h.Upgrades), config.SkillStats(id, a, after)
		if b1.Mana != b2.Mana {
			return comparisonValue(altarText("Mana cost", "Мана"), b1.Mana, b2.Mana, "")
		}
		if b1.Cooldown != b2.Cooldown {
			return comparisonValue(altarText("Cooldown", "КД"), b1.Cooldown, b2.Cooldown, sec)
		}
		switch id {
		case p.Cleave, p.PowerShot, p.Wave:
			if b1.Damage != b2.Damage {
				return comparisonValue(altarText("Damage", "Урон"), b1.Damage, b2.Damage, "")
			}
		case p.HolyFire:
			if b1.Damage != b2.Damage {
				return comparisonValue(altarText("Direct damage", "Прямой урон"), b1.Damage, b2.Damage, "")
			}
		case p.Heal:
			if b1.Healing != b2.Healing {
				return comparisonValue(altarText("Healing", "Лечение"), b1.Healing, b2.Healing, "")
			}
			if b1.Radius != b2.Radius {
				return comparisonValue(altarText("Range", "Дальность"), b1.Radius, b2.Radius, altarText("m", "м"))
			}
		case p.Hunters:
			if b1.ArcherHP != b2.ArcherHP {
				return comparisonValue(altarText("Archer HP", "ОЗ призрака"), b1.ArcherHP, b2.ArcherHP, "")
			}
			if b1.Count != b2.Count {
				return comparisonValue(altarText("Archers", "Призраков"), float32(b1.Count), float32(b2.Count), "")
			}
		case p.Rain:
			if b1.Count != b2.Count {
				return comparisonValue(altarText("Volleys", "Залпов"), float32(b1.Count), float32(b2.Count), "")
			}
		case p.Avatar:
			if b1.TemporaryHP != b2.TemporaryHP {
				return comparisonValue(altarText("Temporary HP", "Временные ОЗ"), b1.TemporaryHP, b2.TemporaryHP, "")
			}
		}
		// The old skills have a consistent use of the radius field. On the
		// expanded skills it also denotes reach/span, so leave those to the
		// existing qualitative description rather than mislabeling a value.
		if id == p.Cleave || id == p.Aegis || id == p.Shout || id == p.Snare || id == p.Rain || id == p.Wave || id == p.Sanctuary {
			if b1.Radius != b2.Radius {
				return comparisonValue(altarText("Radius", "Радиус"), b1.Radius, b2.Radius, altarText("m", "м"))
			}
		}
		for _, s := range skillSlots {
			if h.Skills[s] == id {
				return fmt.Sprintf(altarText("Slot %s · upgrades %d → %d", "Слот %s · улучшения %d → %d"), rewardBindLabel(s), retainedUpgrades(h, id), retainedUpgrades(h, id)+1)
			}
		}
	}
	// Qualitative upgrades have no universal damage/cooldown conversion.
	n := retainedUpgrades(h, u.Ability)
	return fmt.Sprintf(altarText("Upgrades: %d → %d", "Улучшения: %d → %d"), n, n+1)
}
