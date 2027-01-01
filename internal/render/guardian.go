package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
)

var skillUpgrades = map[protocol.SkillID]map[string]string{
	protocol.Heal:      {"Common": "+10 HP to primary heal", "Rare": "+3 m healing range", "Epic": "Remove control and weakness from the primary target.", "Legendary": "Heal a second injured hero for 50%."},
	protocol.HolyFire:  {"Common": "+10 direct damage", "Rare": "-5 mana cost", "Epic": "+2 s burning", "Legendary": "Ignite other foes within 3 m on impact."},
	protocol.Wave:      {"Common": "+10 wave damage", "Rare": "+1 m radius", "Epic": "-3 s cooldown", "Legendary": "Stun foes hit for 1.5 s."},
	protocol.Sanctuary: {"Common": "+2 HP per pulse", "Rare": "+1 m radius", "Epic": "+2 s duration", "Legendary": "At cast, heroes inside gain 15 mana and Aegis for 2 s."},
	protocol.PowerShot: {"Common": "+20% damage", "Rare": "+25% arrow speed.", "Epic": "Slow the target by 50% for 2 s.", "Legendary": "Deal 25 damage to other foes within 2.5 m."},
	protocol.Snare:     {"Common": "-5 mana cost", "Rare": "+1 m radius", "Epic": "+1 s root duration", "Legendary": "Root all foes in range."},
	protocol.Rain:      {"Common": "-5 mana cost", "Rare": "+1 m radius", "Epic": "+1 s duration (10 volleys)", "Legendary": "Triple damage on the final volley."},
	protocol.Hunters:   {"Common": "+15 HP per archer", "Rare": "+3 s duration", "Epic": "Archers deal 70% of base damage.", "Legendary": "Summon a third archer."},
	protocol.Cleave:    {"Common": "+20% damage", "Rare": "+1 m radius", "Epic": "Hit 2+ enemies to regain 10 mana once per cast.", "Legendary": "Strike in a full circle."},
	protocol.Aegis:     {"Common": "-5 mana cost", "Rare": "+2 m radius", "Epic": "+1 s duration", "Legendary": "Remove control and weakness from everyone shielded on cast."},
	protocol.Shout:     {"Common": "-2 s cooldown", "Rare": "+1 m radius", "Epic": "+0.5 s stun", "Legendary": "Allies in range also gain 30% speed for 4 s."},
	protocol.Avatar:    {"Common": "-10 mana cost", "Rare": "+20 temporary HP", "Epic": "+2 s duration", "Legendary": "Direct sword kills add 1 s each, up to 5 s per cast."},
}

func skillEffect(id protocol.SkillID, a config.Ability) string {
	if describe := expandedDescriptions[id]; describe != nil {
		return describe(a)
	}
	var effect string
	switch id {
	case protocol.Heal:
		effect = fmt.Sprintf(Text("Heal the lowest HP fraction within %g m (including you) for %g HP."), a.Radius, a.Healing)
		if a.Legendary {
			effect += fmt.Sprintf(Text(" Second hero: %g HP."), a.Healing/2)
		}
	case protocol.HolyFire:
		effect = fmt.Sprintf(Text("%g direct + %d/s for %g s (%g total)."), a.Damage, config.BurnDamage, a.Duration, a.Damage+a.Duration*config.BurnDamage)
		if a.Legendary {
			effect += fmt.Sprintf(Text(" Within %g m: %g burn damage."), a.Radius, a.Duration*config.BurnDamage)
		}
	case protocol.Wave:
		effect = fmt.Sprintf(Text("%g m, %g damage. Interrupt, push 3 m, remove control and weakness."), a.Radius, a.Damage)
	case protocol.Sanctuary:
		effect = fmt.Sprintf(Text("%g m for %g s. +%g HP/s, %g damage/s, 35%% protection, control immunity."), a.Radius, a.Duration, a.Healing, a.Damage)
	case protocol.PowerShot:
		effect = fmt.Sprintf(Text("%.4g damage at %g m/s. Knocks back."), a.Damage, a.ProjectileSpeed)
	case protocol.Snare:
		targets := Text("first foe")
		if a.Legendary {
			targets = Text("all foes")
		}
		effect = fmt.Sprintf(Text("At feet, %g s, max 2. Root %s for %g s. Slow secondary targets by 50%% for %g s within %g m."), a.Duration, targets, a.RootDuration, a.SlowDuration, a.Radius)
	case protocol.Rain:
		effect = fmt.Sprintf(Text("%g m, %g s. %d volleys every 0.5 s for %g each, last %g (total %g)."), a.Radius, a.Duration, a.Count, a.Damage, a.LastDamage, float32(a.Count-1)*a.Damage+a.LastDamage)
	case protocol.Hunters:
		effect = fmt.Sprintf(Text("%d archers for %g s. %g HP each, %g damage (%g%% of base)."), a.Count, a.Duration, a.ArcherHP, a.Damage, a.DamagePercent)
	case protocol.Cleave:
		angle := 180
		if a.Legendary {
			angle = 360
		}
		effect = fmt.Sprintf(Text("%.4g damage, %g m, %d°."), a.Damage, a.Radius, angle)

	case protocol.Aegis:
		effect = fmt.Sprintf(Text("Remove your slow. You and allies within %g m at cast take 60%% less damage for %g s."), a.Radius, a.Duration)
	case protocol.Shout:
		effect = fmt.Sprintf(Text("Interrupt, stun %g s and taunt 5 s within %g m. Gain 30%% speed for %g s."), a.Stun, a.Radius, a.Duration)
	case protocol.Avatar:
		effect = fmt.Sprintf(Text("%g s of +50%% basic damage, +40%% reach, immunity to new debuffs and %g temporary HP."), a.Duration, a.TemporaryHP)
	default:
		return Text(a.Effect)
	}
	return effect
}

func skillCardEffect(id protocol.SkillID, a config.Ability) string {
	effect := skillEffect(id, a)
	if id == protocol.Heal && a.Cleanse || (id == protocol.Cleave || id == protocol.Riposte) && a.Refund > 0 || id == protocol.PowerShot && a.SlowDuration > 0 {
		effect += " " + Text(skillUpgrades[id]["Epic"])
	}
	if a.Legendary && (id == protocol.Wave || id == protocol.Sanctuary || id == protocol.PowerShot || id == protocol.Aegis || id == protocol.Shout || id == protocol.Avatar) || a.Cleanse && (id == protocol.PilgrimOil || id == protocol.VotiveThread) {
		effect += " " + Text(skillUpgrades[id]["Legendary"])
	}
	return effect
}

func skillTooltip(p protocol.PlayerState, id protocol.SkillID, a config.Ability) []string {
	lines := []string{Text(a.Name) + " / " + skillDetails(a), skillEffect(id, a)}
	for _, r := range config.UpgradeRarities {
		if p.Upgrades[protocol.Upgrade{Ability: id, Rarity: r}] {
			lines = append(lines, Text(r)+" / "+Text(skillUpgrades[id][r]))
		}
	}
	return lines
}
