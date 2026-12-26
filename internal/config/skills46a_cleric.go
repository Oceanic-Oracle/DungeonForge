package config

import p "dungeonforge/internal/protocol"

func init() {
	for _, row := range []struct {
		id p.SkillID
		a  Ability
	}{
		{p.SunNeedle, Ability{Name: "Sun needle", Rarity: "Common", Effect: "Line up enemies. The ray grows stronger with each wound and ignites pilgrim oil.", Mana: 14, Cooldown: 4, Damage: 28, BonusDamage: 12, Radius: 10, Count: 2}},
		{p.CenserSweep, Ability{Name: "Censer sweep", Rarity: "Common", Effect: "A burst of embers shoves enemies away. The circling censer catches arrows, bolts and nets as you move.", Mana: 18, Cooldown: 6, Radius: 2.4, Duration: 1.4, Count: 2, Damage: 24}},
		{p.PilgrimOil, Ability{Name: "Pilgrim oil", Rarity: "Common", Effect: "Slow foes and hasten allies. A sun needle or burning enemy ignites the oil once without consuming it.", Mana: 16, Cooldown: 8, Radius: 2.2, Duration: 3.5, SlowDuration: .65, Damage: 32}},
		{p.JudgmentBell, Ability{Name: "Judgment bell", Rarity: "Rare", Effect: "Drop the bell ahead of a moving pack. The first toll stuns and hits harder in the inner circle.", Mana: 29, Cooldown: 8, Damage: 40, BonusDamage: 20, Radius: 2.5, Stun: .6, Count: 1}},
		{p.VotiveThread, Ability{Name: "Votive thread", Rarity: "Epic", Effect: "Stretch the healing thread from your candle to sear enemies harder. Walls break the thread.", Ordinary: 1, Cooldown: 10, Damage: 14, BonusDamage: 8, Healing: 7, Count: 3, Radius: 7.5}},
		{p.SeraphDescent, Ability{Name: "Seraph's descent", Rarity: "Legendary", Effect: "Two wings draw foes into a falling lance. The impact heals living allies.", Heavy: 1, Cooldown: 24, Damage: 28, LastDamage: 62, Healing: 24, Radius: 3.6}},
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
					a.SplashDamage = 13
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
