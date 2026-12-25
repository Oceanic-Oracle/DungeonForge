package config

import p "dungeonforge/internal/protocol"

func init() {
	type def struct {
		id p.SkillID
		a  Ability
	}
	for _, v := range []def{
		{p.ShieldBash, Ability{Name: "Shield ram", Rarity: "Common", Effect: "Check the nearest foe in front with your shield and interrupt its attack.", Mana: 16, Cooldown: 4.8, Radius: 2.8, Damage: 24, Stun: .55, Count: 1}},
		{p.IronStep, Ability{Name: "Iron step", Rarity: "Common", Effect: "Rush along a clear lane and cut enemies along the way. Not an invulnerable dodge.", Mana: 18, Cooldown: 6, Radius: 3.3, Damage: 23}},
		{p.Riposte, Ability{Name: "Watchful riposte", Rarity: "Common", Effect: "Brace against one frontal hit, absorb 70% of it and counter in front of you.", Mana: 13, Cooldown: 6.5, Duration: .8, Radius: 3.4, Damage: 38, Count: 1, DamagePercent: 70}},
		{p.ChainGrasp, Ability{Name: "Iron harpoon", Rarity: "Rare", Effect: "Hook a foe along your aim and drag it towards you. Bosses take damage but cannot be moved.", Mana: 25, Cooldown: 9, Radius: 8, Damage: 22, Count: 1}},
		{p.Earthsplitter, Ability{Name: "Fault line", Rarity: "Epic", Effect: "Split the floor in front of you: successive stone teeth deal damage where they erupt.", Mana: 34, Cooldown: 12, Radius: 1.45, Count: 3, Damage: 25}},
		{p.LastBastion, Ability{Name: "Last standard", Rarity: "Legendary", Effect: "Plant a standard that absorbs damage in charges for nearby heroes. Its last guard bursts against foes.", Mana: 52, Cooldown: 23, Duration: 6, Radius: 3.8, Count: 3, TemporaryHP: 17, Damage: 40}},
	} {
		id := v.id
		registerExpandedSkill(p.Guardian, id, v.a, func(a Ability, u p.Upgrades) Ability {
			has := func(r string) bool { return u[p.Upgrade{Ability: id, Rarity: r}] }
			a.Legendary = has("Legendary")
			switch id {
			case p.ShieldBash:
				if has("Common") {
					a.Mana -= 4
				}
				if has("Rare") {
					a.Stun += .35
				}
				if has("Epic") {
					a.ProjectileSpeed = 1.6
				}
				if a.Legendary {
					a.Count = 3
				}
			case p.IronStep:
				if has("Common") {
					a.Cooldown -= 1.5
				}
				if has("Rare") {
					a.Radius += 1.2
				}
				if has("Epic") {
					a.Duration = 1.3
				}
				if a.Legendary {
					a.SplashDamage = 19
				}
			case p.Riposte:
				if has("Common") {
					a.Cooldown -= 1.5
				}
				if has("Rare") {
					a.Duration += .4
				}
				if has("Epic") {
					a.Refund = 7
				}
				if a.Legendary {
					a.Count = 3
				}
			case p.ChainGrasp:
				if has("Common") {
					a.Mana -= 5
				}
				if has("Rare") {
					a.Radius += 2
				}
				if has("Epic") {
					a.RootDuration = .85
				}
				if a.Legendary {
					a.Count = 2
				}
			case p.Earthsplitter:
				if has("Common") {
					a.Damage += 5
				}
				if has("Rare") {
					a.Count++
				}
				if has("Epic") {
					a.SlowDuration = 1.4
				}
				if a.Legendary {
					a.LastDamage = a.Damage * .65
				}
			case p.LastBastion:
				if has("Common") {
					a.Mana -= 10
				}
				if has("Rare") {
					a.Radius += 1.2
				}
				if has("Epic") {
					a.Count++
				}
				if a.Legendary {
					a.Healing = 18
				}
			}
			return a
		})
	}
}
