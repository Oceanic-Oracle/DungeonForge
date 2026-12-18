package config

import "dungeonforge/internal/protocol"

const (
	DashDiscount          = 5
	DashCooldownReduction = .20
	DashShieldSeconds     = 1
	DashStunSeconds       = 1
	DashArrowMultiplier   = 2
	DecoySeconds          = 3
	DecoyHP               = 30
	DecoyRange            = 8
	DecoySpeed            = 1.5
	TrailSeconds          = 3
	TrailDamage           = 6
	AllyShieldSeconds     = 2
	DashPathRadius        = .9
)

var UpgradeRarities = [...]string{"Common", "Rare", "Epic", "Legendary"}
var DashWeights = map[string]int{"Common": 24, "Rare": 14, "Epic": 8, "Legendary": 4}

func DashStats(class protocol.ClassID, upgrades protocol.Upgrades) (mana, cooldown float32) {
	mana, cooldown = DashManaCost, DashCooldown
	if upgrades.Dash("Common") {
		if class == protocol.Ranger {
			cooldown *= 1 - DashCooldownReduction
		} else {
			mana -= DashDiscount
		}
	}
	return
}
