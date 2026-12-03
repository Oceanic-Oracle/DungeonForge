package config

import "dungeonforge/internal/protocol"

const (
	FixedDelta          = float32(1.0 / 30.0)
	PlayerRadius        = float32(0.55)
	PlayerSpeed         = float32(5.2)
	DashDistance        = float32(4.0)
	DashCooldown        = float32(1.2)
	DashInvulnerability = float32(0.18)
	ManaRegen           = float32(7.0)
	InteractionRange    = float32(2.5)
	InputTimeout        = float32(0.3)
)

type Ability struct {
	Name            string
	Mana            float32
	Ordinary, Heavy int
	Cooldown        float32
}

type Class struct {
	Name                            string
	MaxHP, MaxMana                  float32
	Ordinary, Heavy, Dashes         int
	AttackDamage, AttackRange       float32
	AttackCooldown, ProjectileSpeed float32
	Abilities                       map[protocol.AbilitySlot]Ability
}

var Classes = map[protocol.ClassID]Class{
	protocol.Guardian: {
		Name: "Страж", MaxHP: 180, MaxMana: 100, Ordinary: 3, Heavy: 1, Dashes: 2,
		AttackDamage: 22, AttackRange: 2.3, AttackCooldown: .65,
		Abilities: map[protocol.AbilitySlot]Ability{
			protocol.SlotQ: {Name: "Опека", Mana: 25, Ordinary: 1, Cooldown: 8},
			protocol.SlotE: {Name: "Клич", Mana: 20, Ordinary: 1, Cooldown: 10},
			protocol.SlotR: {Name: "Бастион", Mana: 40, Heavy: 1, Cooldown: 18},
		},
	},
	protocol.Ranger: {
		Name: "Следопыт", MaxHP: 110, MaxMana: 110, Ordinary: 3, Heavy: 2, Dashes: 2,
		AttackDamage: 15, AttackRange: 15, AttackCooldown: .5, ProjectileSpeed: 19,
		Abilities: map[protocol.AbilitySlot]Ability{
			protocol.SlotQ: {Name: "Мощный выстрел", Mana: 25, Heavy: 1, Cooldown: 5},
			protocol.SlotE: {Name: "Силки", Mana: 20, Ordinary: 1, Cooldown: 8},
			protocol.SlotR: {Name: "Веер стрел", Mana: 35, Heavy: 1, Cooldown: 12},
		},
	},
	protocol.Cleric: {
		Name: "Клирик", MaxHP: 125, MaxMana: 130, Ordinary: 4, Heavy: 1, Dashes: 2,
		AttackDamage: 13, AttackRange: 14, AttackCooldown: .65, ProjectileSpeed: 17,
		Abilities: map[protocol.AbilitySlot]Ability{
			protocol.SlotQ: {Name: "Исцеление", Mana: 30, Ordinary: 1, Cooldown: 3},
			protocol.SlotE: {Name: "Очищение", Mana: 20, Ordinary: 1, Cooldown: 6},
			protocol.SlotR: {Name: "Святилище", Mana: 40, Heavy: 1, Cooldown: 16},
		},
	},
}

type Monster struct {
	MaxHP, Speed, Damage, Radius float32
}

var Monsters = map[protocol.EnemyKind]Monster{
	protocol.SkeletonWarrior: {MaxHP: 75, Speed: 3.2, Damage: 16, Radius: .55},
	protocol.SkeletonArcher:  {MaxHP: 60, Speed: 3.5, Damage: 12, Radius: .5},
}
