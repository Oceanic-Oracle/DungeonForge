package config

import "dungeonforge/internal/protocol"

var BasicWeights = map[string]int{"Common": 24, "Rare": 14, "Epic": 8, "Legendary": 4}
var UpgradeWeights = map[protocol.SkillID]map[string]int{protocol.Dash: DashWeights, protocol.BasicAttack: BasicWeights}

const (
	BasicDamage      = 1.15
	SwordCritEvery   = 3
	SwordCrit        = 1.5
	SwordHealEvery   = 5
	SwordHeal        = 5
	SwordWaveEvery   = 3
	SwordWaveLength  = 6
	SwordWaveRadius  = .6
	SwordWaveDamage  = 15
	BasicBeamSeconds = .35
	ArrowSpeed       = 1.25
	PierceDamage     = .5
	FanEvery         = 3
	FanDegrees       = 12
	FanDamage        = .4
	BoltMana         = 3
	BoltHealEvery    = 4
	BoltHeal         = 6
	BoltChainRange   = 4
	BoltChainDamage  = 8
	BoltChainTargets = 2
)
