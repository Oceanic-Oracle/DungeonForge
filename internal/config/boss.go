package config

import "dungeonforge/internal/protocol"

const (
	KingHP           = 900
	KingExtra        = .65
	KingSpeed        = 2.8
	KingStopRange    = 2
	KingSlowFactor   = .5
	KingAltarRange   = 3
	KingDoubleSummon = 3
	KingSecond       = .70
	KingThird        = .35
	KingIntro        = 45
	KingRecovery     = 30
	KingAdvance      = 24
	KingComboGap     = 9
	KingSweepTicks   = 27
	KingSweepRadius  = 3.5
	KingSweepCos     = .5
	KingSweepDamage  = 22
	KingWaveTicks    = 33
	KingWaveHalf     = 1
	KingWaveSpeed    = 8
	KingWaveDamage   = 18
	KingExposed      = 75
	KingMultiplier   = 1.30
	KingRitual       = 4 * protocol.TickRate
	KingPeriod       = 16 * protocol.TickRate
	KingLimit        = 2
	AltarHP          = 12
)
