package config

import "dungeonforge/internal/protocol"

const (
	// Local release points shared by the simulation and character poses.
	BowSide             = -.187
	BowForward          = 1.355
	BowHeight           = 1.114
	StaffSide           = -.446
	StaffForward        = .94
	StaffHeight         = 1.18
	LungeCooldown       = float32(5)
	LungeDuration       = float32(1)
	LungeImpact         = float32(.6)
	LungeTravel         = float32(.2)
	LungeDistance       = float32(3.14)
	LungeHalfWidth      = float32(.95)
	WarriorReach        = float32(2.2)
	NetWindup           = float32(.5)
	NetRecovery         = float32(.4)
	NetReleaseHeight    = float32(1.45)
	NetSpeed            = float32(12)
	ArcherArrowSpeed    = float32(15)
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
	protocol.SkeletonWarrior: {MaxHP: 120, Speed: 4.5, Damage: 20, Radius: .55},
	protocol.SkeletonArcher:  {MaxHP: 90, Speed: 3.7, Damage: 15, Radius: .5},
	protocol.SkeletonCleric:  {MaxHP: 95, Speed: 3.3, Damage: 11, Radius: .5},
}
