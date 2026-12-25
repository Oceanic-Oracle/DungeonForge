package config

import p "dungeonforge/internal/protocol"

func init() {
	specs := []struct {
		id p.SkillID
		a  Ability
	}{
		{p.HareTurn, Ability{Name: "Hare's turn", Rarity: "Common", Effect: "Shoot ahead while springing back. This is not an invulnerable dash.", Mana: 16, Cooldown: 6, Damage: 19, Radius: 2.4}},
		{p.Flintskip, Ability{Name: "Flintskip", Rarity: "Common", Effect: "A flint broadhead skips from its first target to a different nearby foe.", Mana: 21, Cooldown: 6, Damage: 24, SplashDamage: 15, Radius: 3.4, Count: 1}},
		{p.Wallpin, Ability{Name: "Wallpin", Rarity: "Common", Effect: "Shove the first foe in the line of fire. Pin them if the shove is stopped by scenery.", Mana: 19, Cooldown: 7, Damage: 20, Radius: 1.55, RootDuration: 1.25}},
		{p.QuarryBell, Ability{Name: "Quarry bell", Rarity: "Rare", Effect: "Hang a bell on an aimed enemy. The next damaging hit breaks it, harming the quarry and nearby foes.", Mana: 27, Cooldown: 10, Duration: 4, Damage: 32, SplashDamage: 12, Radius: 2.4}},
		{p.FletchingWind, Ability{Name: "Fletching wind", Rarity: "Epic", Effect: "Weave a crosswind in front of you. It tears apart enemy arrows, nets, ordinary bolts and spirit orbs, not boss magic.", Mana: 34, Cooldown: 13, Radius: 2.65, Duration: 3.5, Count: 3}},
		{p.RoyalFalcon, Ability{Name: "Royal falcon", Rarity: "Legendary", Effect: "Send a falcon through foes. When it turns, it aims back at your new position. Each wing pass can hit each foe once.", Mana: 60, Cooldown: 24, Radius: 9.5, Damage: 34, LastDamage: 30}},
	}
	for _, v := range specs {
		id := v.id
		registerExpandedSkill(p.Ranger, id, v.a, func(a Ability, u p.Upgrades) Ability {
			on := func(r string) bool { return u[p.Upgrade{Ability: id, Rarity: r}] }
			a.Legendary = on("Legendary")
			switch id {
			case p.HareTurn:
				if on("Common") {
					a.Damage += 7
				}
				if on("Rare") {
					a.Radius += 1.2
				}
				if on("Epic") {
					a.SlowDuration = 1.5
				}
				if a.Legendary {
					a.SplashDamage = a.Damage * .7
				}
			case p.Flintskip:
				if on("Common") {
					a.Damage += 6
				}
				if on("Rare") {
					a.Radius += 2
				}
				if on("Epic") {
					a.SplashDamage += 9
				}
				if a.Legendary {
					a.Count++
				}
			case p.Wallpin:
				if on("Common") {
					a.Damage += 8
				}
				if on("Rare") {
					a.Radius += 1
				}
				if on("Epic") {
					a.RootDuration += .75
				}
			case p.QuarryBell:
				if on("Common") {
					a.Mana -= 5
				}
				if on("Rare") {
					a.Radius += 1.2
				}
				if on("Epic") {
					a.Damage += 16
				}
				if a.Legendary {
					a.RootDuration = 1
				}
			case p.FletchingWind:
				if on("Common") {
					a.Duration += 1
				}
				if on("Rare") {
					a.Radius += .75
				}
				if on("Epic") {
					a.Count += 2
				}
				if a.Legendary {
					a.Damage = 16
				}
			case p.RoyalFalcon:
				if on("Common") {
					a.Mana -= 10
				}
				if on("Rare") {
					a.Radius += 2.5
				}
				if on("Epic") {
					a.Duration = 1.5
				}
				if a.Legendary {
					a.LastDamage += 24
				}
			}
			return a
		})
	}
}
