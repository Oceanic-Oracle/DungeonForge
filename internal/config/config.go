package config

import "dungeonforge/internal/protocol"

// GameVersion is the release label shared by the main menu and distribution archives.
const GameVersion = "v20"

const (
	// Local release points shared by the simulation and character poses.
	BowSide             = -.187
	BowForward          = 1.355
	BowHeight           = 1.114
	StaffSide           = -.446
	StaffForward        = .94
	StaffHeight         = 1.18
	ArcherTrapWindup    = .75
	ArcherTrapArming    = .80
	LungeCooldown       = float32(5)
	LungeDuration       = float32(1)
	LungeImpact         = float32(.6)
	LungeTravel         = float32(.2)
	LungeDistance       = float32(3.14)
	LungeHalfWidth      = float32(.95)
	RatBiteTicks        = 5
	RatPounceReach      = 3
	RatReach            = 1.1
	RatWindupTicks      = 7
	RatShortFlightTicks = 4
	RatFlightTicks      = 6
	RatFlightDistance   = 4.5
	SkullTrackTicks     = 14
	SkullFlashTicks     = 3
	BlastCore           = 1.3
	SkullFlightTicks    = 16
	SkullFlightDistance = 6.0
	SkullTrigger        = 2
	BlastRadius         = 2.6
	SkullWindupTicks    = SkullTrackTicks + SkullFlashTicks + SkullFlightTicks
	SwarmRecoveryTicks  = protocol.TickRate
	SpiritScreamRadius  = 5.2
	SpiritScreamWindup  = 24
	SpiritOrbWindup     = 12
	SpiritTouchWindup   = 8
	SpiritRecovery      = 10
	SpiritVeilRecovery  = 12
	SpiritFearTicks     = 54
	SpiritVeilTicks     = 24
	SpiritColdTicks     = 30
	SpiritColdRadius    = 4.5
	GhoulWindup         = 16
	GhoulTrackTicks     = 10
	GhoulFlight         = 7
	GhoulClawTicks      = 8
	GhoulReturnTicks    = 9
	GhoulDevourTicks    = 42
	GhoulBiteRadius     = 1.15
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
	BonusDamage                                               float32
	Healing, ManaBonus, ShieldDuration                        float32
	Cleanse                                                   bool
	ProjectileSpeed, SlowDuration, SplashDamage, RootDuration float32
	ArcherHP, DamagePercent, LastDamage                       float32
	Count                                                     int
	Name, Rarity, Effect                                      string
	Ordinary, Heavy                                           int
	Mana                                                      float32
	Cooldown                                                  float32
	Radius, Duration, Damage, Stun, TemporaryHP, Refund       float32
	Legendary                                                 bool
}

type Class struct {
	Name                            string
	MaxHP, MaxMana, ManaRegen       float32
	Ordinary, Heavy                 int
	AttackDamage, AttackRange       float32
	AttackCooldown, ProjectileSpeed float32
	Abilities                       map[protocol.SkillID]Ability
}

// SoloClass returns a copy. Team, training and legacy games keep the
// original class definitions, even when only one teammate survives.
func SoloClass(id protocol.ClassID) Class {
	c := Classes[id]
	switch id {
	case protocol.Cleric:
		c.AttackDamage, c.AttackCooldown = 22, .55
	case protocol.Ranger:
		c.AttackDamage = 17
	}
	return c
}

var Classes = map[protocol.ClassID]Class{
	protocol.Guardian: {
		Name: "Guardian", MaxHP: 180, MaxMana: 100, ManaRegen: 9,
		AttackDamage: 22, AttackRange: 2.3, AttackCooldown: .65,
		Abilities: map[protocol.SkillID]Ability{
			protocol.Cleave: {Name: "Cleave", Rarity: "Common", Mana: 20, Cooldown: 5, Effect: "45 damage in a frontal semicircle, 3.5 m."},
			protocol.Aegis:  {Name: "Aegis", Rarity: "Rare", Mana: 30, Cooldown: 8, Effect: "Remove your slow. Allies within 4 m and you take 60% less damage for 4 s."},
			protocol.Shout:  {Name: "War shout", Rarity: "Epic", Mana: 40, Cooldown: 12, Effect: "Interrupt, stun 1.5 s and taunt 5 s within 5 m. Gain 30% speed for 4 s."},
			protocol.Avatar: {Name: "Avatar of war", Rarity: "Legendary", Mana: 70, Cooldown: 35, Effect: "10 s of +50% basic damage, +40% reach, immunity to new debuffs and 40 temporary HP."},
		},
	},
	protocol.Ranger: {
		Name: "Ranger", MaxHP: 110, MaxMana: 100, ManaRegen: 11,
		AttackDamage: 15, AttackRange: 15, AttackCooldown: .5, ProjectileSpeed: 19,
		Abilities: map[protocol.SkillID]Ability{
			protocol.PowerShot: {Name: "Power shot", Rarity: "Common", Mana: 25, Cooldown: 5, Effect: "Fast oversized arrow deals 50 damage and pushes the target back."},
			protocol.Snare:     {Name: "Snare", Rarity: "Rare", Mana: 25, Cooldown: 8, Effect: "Trap at feet (15 s, max 2). Root first foe 1.5 s, slow others within 2.5 m by 50% for 3 s."},
			protocol.Rain:      {Name: "Arrow rain", Rarity: "Epic", Mana: 45, Cooldown: 15, Effect: "At cursor, radius 3.5 m. Deal 10 every 0.5 s for 4 s (80 max)."},
			protocol.Hunters:   {Name: "Ghost hunter", Rarity: "Legendary", Mana: 70, Cooldown: 35, Effect: "Two independent archers for 10 s, 30 HP each, 50% basic shot damage."},
		},
	},
	protocol.Cleric: {
		Name: "Cleric", MaxHP: 125, MaxMana: 100, ManaRegen: 10, Ordinary: 2, Heavy: 1,
		AttackDamage: 13, AttackRange: 14, AttackCooldown: .65, ProjectileSpeed: 17,
		Abilities: map[protocol.SkillID]Ability{
			protocol.Heal:      {Name: "Heal", Rarity: "Common", Ordinary: 1, Cooldown: 3, Effect: "Restore 30 HP to the most injured ally within 8 m, including yourself."},
			protocol.HolyFire:  {Name: "Holy fire", Rarity: "Rare", Mana: 25, Cooldown: 6, Effect: "Projectile deals 30 damage plus 6 per second for 4 s."},
			protocol.Wave:      {Name: "Light wave", Rarity: "Epic", Mana: 40, Cooldown: 12, Effect: "Within 5 m deal 40, interrupt and push 3 m. Remove control and weakness from allies."},
			protocol.Sanctuary: {Name: "Sanctuary", Rarity: "Legendary", Heavy: 1, Cooldown: 25, Effect: "5 m at cursor for 8 s. Allies gain 5 HP/s, 35% protection and control immunity. Foes lose 5 HP/s."},
		},
	},
}

var RewardWeights = map[string]int{"health": 30, "resource": 30, "Common": 40, "Rare": 25, "Epic": 15, "Legendary": 5}

// FountainWeights sets the full-pool totals before removing unavailable rarities.
// The opening draft is separate and always offers three common skills.
var FountainWeights = [...]struct{ NewSkills, ActiveUpgrades int }{
	{85, 0}, {85, 50}, {65, 75}, {40, 100},
}

type Monster struct{ MaxHP, Speed, Damage, Radius float32 }

// SwordChain timings are whole simulation ticks. MinDot is the cosine of half the arc.
var SwordChain = [...]struct {
	Ticks          uint64
	Damage, MinDot float32
}{
	{15, 18, .5},       // 120 degrees
	{17, 20, .3420201}, // 140 degrees
	{21, 28, .0871557}, // 170 degrees
}

var Monsters = map[protocol.EnemyKind]Monster{
	protocol.Lich:            {MaxHP: LichHP, Radius: LichRadius},
	protocol.LichCrystal:     {MaxHP: LichCrystalHP, Radius: LichCrystalRadius},
	protocol.LichPrison:      {MaxHP: LichPrisonHP, Radius: LichPrisonBody},
	protocol.LichAnchor:      {MaxHP: LichAnchorHP, Radius: LichAnchorRadius},
	protocol.Morgrave:        {MaxHP: KingHP, Radius: .56, Speed: KingSpeed},
	protocol.SummonAltar:     {MaxHP: AltarHP, Radius: .52},
	protocol.CaveSpider:      {MaxHP: 52, Speed: 3.85, Damage: 10, Radius: .54},
	protocol.BoneRat:         {MaxHP: 15, Speed: 6.4, Damage: 4, Radius: .28},
	protocol.Spirit:          {MaxHP: 45, Speed: 3.3, Damage: 9, Radius: .46},
	protocol.Ghoul:           {MaxHP: 55, Speed: 4.8, Damage: 8, Radius: .48},
	protocol.Zombie:          {MaxHP: 48, Speed: 3.2, Damage: 12, Radius: .48},
	protocol.ExplodingSkull:  {MaxHP: 25, Speed: 6.9, Damage: 30, Radius: .38},
	protocol.Shieldbearer:    {MaxHP: 82, Speed: 2.45, Damage: 11, Radius: .42},
	protocol.PossessedKnight: {MaxHP: 104, Speed: 2.64, Damage: 13, Radius: .52},
	protocol.Spearman:        {MaxHP: 70, Speed: 3.3, Damage: 15, Radius: .48},
	protocol.BoneGolem:       {MaxHP: 270, Speed: 2.45, Damage: 17, Radius: .90},
	protocol.SkeletonWarrior: {MaxHP: 120, Speed: 4.5, Damage: 20, Radius: .55},
	protocol.SkeletonArcher:  {MaxHP: 90, Speed: 3.7, Damage: 15, Radius: .5},
	protocol.SkeletonCleric:  {MaxHP: 95, Speed: 3.3, Damage: 11, Radius: .5},
	protocol.Necromancer:     {MaxHP: 148, Speed: 4.7, Damage: 17, Radius: .5},
	protocol.Gargoyle:        {MaxHP: 88, Speed: 3.6, Damage: 13, Radius: .62},
	protocol.Mimic:           {MaxHP: 290, Speed: 6.9, Damage: 22, Radius: .72},
}
