package config

import p "dungeonforge/internal/protocol"

// EruptionDelay returns the offset in ticks of an Earthsplitter crest,
// counting the return trip after the outward crests.
func EruptionDelay(index int) uint64 { return uint64(4 + 5*index) }

func init() {
	type def struct {
		id p.SkillID
		a  Ability
	}
	for _, v := range []def{
		{p.ShieldBash, Ability{Name: "Shield ram", Rarity: "Common", Effect: "Interrupt a wind-up with the shield for bonus damage.", Mana: 14, Cooldown: 4, Radius: 2.8, Damage: 30, BonusDamage: 22, Stun: .7, Count: 1}},
		{p.IronStep, Ability{Name: "Iron step", Rarity: "Common", Effect: "Dash through enemies. A delayed blade cuts the same lane again. No invulnerability.", Mana: 18, Cooldown: 5.5, Radius: 3.3, Damage: 26, LastDamage: 14}},
		{p.Riposte, Ability{Name: "Watchful riposte", Rarity: "Common", Effect: "Parry one frontal hit. Time it early in the stance for a full block and a stronger counter.", Mana: 14, Cooldown: 6, Duration: .8, Radius: 4, Damage: 44, BonusDamage: 22, Count: 1, DamagePercent: 70}},
		{p.ChainGrasp, Ability{Name: "Iron harpoon", Rarity: "Rare", Effect: "Reel in a foe. A long drag tears the chain free for extra damage. Anchored targets take it immediately.", Mana: 23, Cooldown: 8, Radius: 8, Damage: 28, BonusDamage: 20, Count: 1}},
		{p.Earthsplitter, Ability{Name: "Fault line", Rarity: "Epic", Effect: "Aim the last eruption at the pack. Its impact is stronger. Overlapping teeth deal half damage after the first.", Mana: 34, Cooldown: 10, Radius: 1.45, Count: 3, Damage: 38, BonusDamage: 22}},
		{p.LastBastion, Ability{Name: "Last standard", Rarity: "Legendary", Effect: "Raise a standard. Each block sends a shockwave through the circle. The last charge detonates.", Mana: 48, Cooldown: 21, Duration: 7, Radius: 3.8, Count: 3, TemporaryHP: 20, Damage: 48, BonusDamage: 10}},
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
