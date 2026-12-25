package config

import "dungeonforge/internal/protocol"

const AvatarReachBonus = .4
const AvatarExtensionLimit = 5

// The order also determines the seeded draw among eligible skills.
var GuardianSkills = [...]protocol.SkillID{protocol.Cleave, protocol.Aegis, protocol.Shout, protocol.Avatar}

var RangerSkills = [...]protocol.SkillID{protocol.PowerShot, protocol.Snare, protocol.Rain, protocol.Hunters}

var ClericSkills = [...]protocol.SkillID{protocol.Heal, protocol.HolyFire, protocol.Wave, protocol.Sanctuary}

const BurnDamage = 6

var UpgradeableSkills = map[protocol.ClassID][]protocol.SkillID{
	protocol.Guardian: GuardianSkills[:], protocol.Ranger: RangerSkills[:], protocol.Cleric: ClericSkills[:],
}

const VolleyTicks = protocol.TickRate / 2

func SkillStats(id protocol.SkillID, a Ability, upgrades protocol.Upgrades) Ability {
	has := func(r string) bool { return upgrades[protocol.Upgrade{Ability: id, Rarity: r}] }
	switch id {
	case protocol.Cleave:
		a.Damage, a.Radius = 45, 3.5
		if has("Common") {
			a.Damage *= 1.2
		}
		if has("Rare") {
			a.Radius++
		}
		if has("Epic") {
			a.Refund = 10
		}
	case protocol.Aegis:
		a.Radius, a.Duration = 4, 4
		if has("Common") {
			a.Mana -= 5
		}
		if has("Rare") {
			a.Radius += 2
		}
		if has("Epic") {
			a.Duration++
		}
	case protocol.Shout:
		a.Radius, a.Stun, a.Duration = 5, 1.5, 4
		if has("Common") {
			a.Cooldown -= 2
		}
		if has("Rare") {
			a.Radius++
		}
		if has("Epic") {
			a.Stun += .5
		}
	case protocol.Avatar:
		a.TemporaryHP, a.Duration = 40, 10
		if has("Common") {
			a.Mana -= 10
		}
		if has("Rare") {
			a.TemporaryHP += 20
		}
		if has("Epic") {
			a.Duration += 2
		}
	case protocol.PowerShot:
		a.Damage, a.ProjectileSpeed = 50, 22
		if has("Common") {
			a.Damage *= 1.2
		}
		if has("Rare") {
			a.ProjectileSpeed *= 1.25
		}
		if has("Epic") {
			a.SlowDuration = 2
		}
		if has("Legendary") {
			a.Radius, a.SplashDamage = 2.5, 25
		}
	case protocol.Snare:
		a.Duration, a.Radius, a.RootDuration, a.SlowDuration = 15, 2.5, 1.5, 3
		if has("Common") {
			a.Mana -= 5
		}
		if has("Rare") {
			a.Radius++
		}
		if has("Epic") {
			a.RootDuration++
		}
	case protocol.Rain:
		a.Radius, a.Duration, a.Damage = 3.5, 4, 10
		if has("Common") {
			a.Mana -= 5
		}
		if has("Rare") {
			a.Radius++
		}
		if has("Epic") {
			a.Duration++
		}
		a.Count = int(a.Duration*protocol.TickRate) / VolleyTicks
		a.LastDamage = a.Damage
		if has("Legendary") {
			a.LastDamage *= 3
		}
	case protocol.Hunters:
		a.Count, a.ArcherHP, a.Duration, a.DamagePercent = 2, 30, 10, 50
		if has("Common") {
			a.ArcherHP += 15
		}
		if has("Rare") {
			a.Duration += 3
		}
		if has("Epic") {
			a.DamagePercent = 70
		}
		if has("Legendary") {
			a.Count++
		}
		a.Damage = Classes[protocol.Ranger].AttackDamage * a.DamagePercent / 100
	case protocol.Heal:
		a.Healing, a.Radius = 30, 8
		if has("Common") {
			a.Healing += 10
		}
		if has("Rare") {
			a.Radius += 3
		}
		a.Cleanse = has("Epic")
	case protocol.HolyFire:
		a.Damage, a.Duration, a.ProjectileSpeed = 30, 4, 17
		if has("Common") {
			a.Damage += 10
		}
		if has("Rare") {
			a.Mana -= 5
		}
		if has("Epic") {
			a.Duration += 2
		}
		if has("Legendary") {
			a.Radius = 3
		}
		a.Count = int(a.Duration)
	case protocol.Wave:
		a.Damage, a.Radius = 40, 5
		if has("Common") {
			a.Damage += 10
		}
		if has("Rare") {
			a.Radius++
		}
		if has("Epic") {
			a.Cooldown -= 3
		}
		if has("Legendary") {
			a.Stun = 1.5
		}
	case protocol.Sanctuary:
		a.Healing, a.Damage, a.Radius, a.Duration = 5, 5, 5, 8
		if has("Common") {
			a.Healing += 2
		}
		if has("Rare") {
			a.Radius++
		}
		if has("Epic") {
			a.Duration += 2
		}
		if has("Legendary") {
			a.ManaBonus, a.ShieldDuration = 15, 2
		}
		a.Count = int(a.Duration)
	default:
		if stats := expandedSkillStats[id]; stats != nil {
			return stats(a, upgrades)
		}
		return a
	}
	a.Legendary = has("Legendary")
	return a
}
