package render

import (
	"fmt"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func dashDescription(class protocol.ClassID, rarity string) string {
	switch rarity {
	case "Common":
		if class == protocol.Ranger {
			return fmt.Sprintf(Text("Cooldown reduced by %.0f%%."), 100*config.DashCooldownReduction)
		}
		return fmt.Sprintf(Text("Costs %d less mana."), config.DashDiscount)
	case "Rare":
		switch class {
		case protocol.Guardian:
			return fmt.Sprintf(Text("Gain Aegis for %d s."), config.DashShieldSeconds)
		case protocol.Ranger:
			return Text("Leave a Snare at the start. Two traps total.")
		case protocol.Cleric:
			return fmt.Sprintf(Text("Burning trail deals %d damage per second for %d s."), config.TrailDamage, config.TrailSeconds)
		}
	case "Epic":
		switch class {
		case protocol.Guardian:
			return fmt.Sprintf(Text("Interrupt and stun enemies along the path for %d s."), config.DashStunSeconds)
		case protocol.Ranger:
			return fmt.Sprintf(Text("Next basic arrow deals x%d damage. Does not stack."), config.DashArrowMultiplier)
		case protocol.Cleric:
			return fmt.Sprintf(Text("Grant other allies along the path Aegis for %d s."), config.AllyShieldSeconds)
		}
	case "Legendary":
		switch class {
		case protocol.Guardian:
			return Text("Dash through nets and slows, removing both.")
		case protocol.Ranger:
			return fmt.Sprintf(Text("Leave a moving decoy with %d HP for %d s. It draws enemies and never shoots."), config.DecoyHP, config.DecoySeconds)
		case protocol.Cleric:
			return Text("Teleport through nets and slows, removing both.")
		}
	}
	return ""
}

func dashTooltip(p protocol.PlayerState) (string, []string) {
	mana, cd := config.DashStats(p.Class, p.Upgrades)
	cd *= 1 - config.RelicBonus(p.Relics, protocol.Sundial)
	cost := fmt.Sprintf(Text("%.0f mana"), mana)
	lines := []string{fmt.Sprintf(Text("Dash up to %.0f m / %s / CD %.2f s"), config.DashDistance, cost, cd)}
	for _, rarity := range config.UpgradeRarities {
		if p.Upgrades.Dash(rarity) {
			lines = append(lines, Text(rarity)+" - "+dashDescription(p.Class, rarity))
		}
	}
	if p.Class == protocol.Ranger {
		lines = append(lines, fmt.Sprintf(altarText("Dash away from a nearby foe: up to %.1f m; regain %.0f mana past %.0f m.", "Рывок от близкого врага: до %.1f м. Вернётся %.0f маны, если отскочить дальше %.0f м."), config.DashDistance+config.RangerWithdrawExtra, config.RangerWithdrawRefund, config.DashDistance))
	}
	return cost, lines
}
