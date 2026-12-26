package config

import p "dungeonforge/internal/protocol"

func init() {
	specs := []struct {
		id p.SkillID
		a  Ability
	}{
		{p.HareTurn, Ability{Name: "Hare's turn", Rarity: "Common", Effect: "Shoot and spring back, snaring nearby pursuers at takeoff. No invulnerability.", Mana: 15, Cooldown: 5, Damage: 30, Radius: 2.4, RootDuration: .85}},
		{p.Flintskip, Ability{Name: "Flintskip", Rarity: "Common", Effect: "The flint heats up with every bounce, seeking a fresh target each time.", Mana: 22, Cooldown: 6, Damage: 30, SplashDamage: 18, BonusDamage: 7, Radius: 3.4, Count: 2}},
		{p.Wallpin, Ability{Name: "Wallpin", Rarity: "Common", Effect: "Drive a foe into a wall to pin it and deal crushing damage.", Mana: 20, Cooldown: 5.5, Damage: 34, BonusDamage: 30, Radius: 1.55, RootDuration: 1.25}},
		{p.QuarryBell, Ability{Name: "Quarry bell", Rarity: "Rare", Effect: "Mark an enemy. The bell echoes half the next wound as extra damage across the blast.", Mana: 25, Cooldown: 8, Duration: 4, Damage: 32, SplashDamage: 16, BonusDamage: 24, Radius: 2.4}},
		{p.FletchingWind, Ability{Name: "Fletching wind", Rarity: "Epic", Effect: "Razor feathers cut and slow each enemy once. They intercept ordinary projectiles, including spirit orbs.", Mana: 30, Cooldown: 11, Radius: 2.65, Duration: 3.5, Count: 3, Damage: 32, SlowDuration: 1.6}},
		{p.RoyalFalcon, Ability{Name: "Royal falcon", Rarity: "Legendary", Effect: "Reposition before the falcon turns. Catch the same enemy on both passes for a rending strike.", Mana: 52, Cooldown: 20, Radius: 9.5, Damage: 40, LastDamage: 32, BonusDamage: 30}},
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
					a.SplashDamage = 16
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
