package config

import p "dungeonforge/internal/protocol"

func init() {
	for _, row := range []struct {
		id p.SkillID
		a  Ability
	}{
		{p.SunNeedle, Ability{Name: "Sun needle", Rarity: "Common", Effect: "Pierce the first two foes in a narrow line of sunlight.", Mana: 14, Cooldown: 4, Damage: 24, Radius: 10, Count: 2}},
		{p.CenserSweep, Ability{Name: "Censer sweep", Rarity: "Common", Effect: "Sweep back nearby foes and catch arrows, bolts or nets in the circling censer.", Mana: 18, Cooldown: 7, Radius: 2.4, Duration: 0.9, Count: 2}},
		{p.PilgrimOil, Ability{Name: "Pilgrim oil", Rarity: "Common", Effect: "Spill blessed oil at the cursor. Enemies are slowed; allies quicken.", Mana: 16, Cooldown: 8, Radius: 2.2, Duration: 3, SlowDuration: .65}},
		{p.JudgmentBell, Ability{Name: "Judgment bell", Rarity: "Rare", Effect: "A bronze bell drops at the cursor after half a second, dealing damage and briefly stunning.", Mana: 32, Cooldown: 9, Damage: 36, Radius: 2.5, Stun: .45, Count: 1}},
		{p.VotiveThread, Ability{Name: "Votive thread", Rarity: "Epic", Effect: "Plant a votive candle. The moving thread between you wounds foes and mends allies on each of three beats.", Ordinary: 1, Cooldown: 12, Damage: 12, Healing: 5, Count: 3, Radius: 7.5}},
		{p.SeraphDescent, Ability{Name: "Seraph's descent", Rarity: "Legendary", Effect: "Two wings sweep in sequence. A central descending lance then smites enemies and heals living allies.", Heavy: 1, Cooldown: 25, Damage: 30, LastDamage: 46, Healing: 15, Radius: 3.6}},
	} {
		id := row.id
		registerExpandedSkill(p.Cleric, id, row.a, func(a Ability, u p.Upgrades) Ability {
			has := func(r string) bool { return u[p.Upgrade{Ability: id, Rarity: r}] }
			switch id {
			case p.SunNeedle:
				if has("Common") {
					a.Damage += 6
				}
				if has("Rare") {
					a.Radius += 2
				}
				if has("Epic") {
					a.Count++
				}
				if has("Legendary") {
					a.Healing = 3
				}
			case p.CenserSweep:
				if has("Common") {
					a.Mana -= 4
				}
				if has("Rare") {
					a.Radius += .8
				}
				if has("Epic") {
					a.Count++
				}
				if has("Legendary") {
					a.Damage = 13
				}
			case p.PilgrimOil:
				if has("Common") {
					a.Cooldown -= 2
				}
				if has("Rare") {
					a.Radius += .6
				}
				if has("Epic") {
					a.SlowDuration += .8
				}
				if has("Legendary") {
					a.Cleanse = true
				}
			case p.JudgmentBell:
				if has("Common") {
					a.Mana -= 5
				}
				if has("Rare") {
					a.Radius += .7
				}
				if has("Epic") {
					a.SplashDamage = 20
				}
				if has("Legendary") {
					a.Count = 2
				}
			case p.VotiveThread:
				if has("Common") {
					a.Damage += 3
				}
				if has("Rare") {
					a.Radius += 2
				}
				if has("Epic") {
					a.Count++
				}
				if has("Legendary") {
					a.Cleanse = true
				}
			case p.SeraphDescent:
				if has("Common") {
					a.Damage += 7
				}
				if has("Rare") {
					a.Radius += 1.2
				}
				if has("Epic") {
					a.Healing += 13
				}
				if has("Legendary") {
					a.SplashDamage = a.LastDamage * .65
				}
			}
			a.Legendary = has("Legendary")
			return a
		})
	}
}
