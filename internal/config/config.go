package config

import "dungeonforge/internal/protocol"

const (
	FixedDelta          = float32(1.0 / 30.0)
	PlayerRadius        = float32(0.55)
	PlayerSpeed         = float32(5.2)
	DashDistance        = float32(4.0)
	DashCooldown        = float32(1.2)
	DashManaCost        = float32(20)
	DashInvulnerability = float32(0.18)
	InteractionRange    = float32(2.5)
	InputTimeout        = float32(0.3)
)

type Ability struct {
	Name            string
	Ordinary, Heavy int
	Mana            float32
	Cooldown        float32
}

type Class struct {
	Name                            string
	MaxHP, MaxMana, ManaRegen       float32
	Ordinary, Heavy                 int
	AttackDamage, AttackRange       float32
	AttackCooldown, ProjectileSpeed float32
	Abilities                       map[protocol.AbilitySlot]Ability
}

var Classes = map[protocol.ClassID]Class{
	protocol.Guardian: {
		Name: "Guardian", MaxHP: 180, MaxMana: 100, ManaRegen: 9,
		AttackDamage: 22, AttackRange: 2.3, AttackCooldown: .65,
		Abilities: map[protocol.AbilitySlot]Ability{
			protocol.SlotQ: {Name: "Aegis", Mana: 30, Cooldown: 8},
			protocol.SlotE: {Name: "War shout", Mana: 35, Cooldown: 10},
			protocol.SlotR: {Name: "Bastion", Mana: 60, Cooldown: 18},
		},
	},
	protocol.Ranger: {
		Name: "Ranger", MaxHP: 110, MaxMana: 100, ManaRegen: 11,
		AttackDamage: 15, AttackRange: 15, AttackCooldown: .5, ProjectileSpeed: 19,
		Abilities: map[protocol.AbilitySlot]Ability{
			protocol.SlotQ: {Name: "Power shot", Mana: 30, Cooldown: 5},
			protocol.SlotE: {Name: "Snare", Mana: 25, Cooldown: 8},
			protocol.SlotR: {Name: "Arrow fan", Mana: 55, Cooldown: 12},
		},
	},
	protocol.Cleric: {
		Name: "Cleric", MaxHP: 125, MaxMana: 100, ManaRegen: 10, Ordinary: 4, Heavy: 1,
		AttackDamage: 13, AttackRange: 14, AttackCooldown: .65, ProjectileSpeed: 17,
		Abilities: map[protocol.AbilitySlot]Ability{
			protocol.SlotQ: {Name: "Heal", Ordinary: 1, Cooldown: 3},
			protocol.SlotE: {Name: "Cleanse", Ordinary: 1, Cooldown: 6},
			protocol.SlotR: {Name: "Sanctuary", Heavy: 1, Cooldown: 16},
		},
	},
}

type Monster struct{ MaxHP, Speed, Damage, Radius float32 }

var Monsters = map[protocol.EnemyKind]Monster{
	protocol.SkeletonWarrior: {MaxHP: 120, Speed: 3.4, Damage: 20, Radius: .55},
	protocol.SkeletonArcher:  {MaxHP: 90, Speed: 3.7, Damage: 15, Radius: .5},
	protocol.SkeletonCleric:  {MaxHP: 95, Speed: 3.3, Damage: 11, Radius: .5},
}
