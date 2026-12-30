package config

import p "dungeonforge/internal/protocol"

const (
	PortalWarmupTicks  = 3 * p.TickRate
	BoneShieldHP       = 42
	DarkInterrupt      = 18
	RaiseTicks         = 24
	BlastTicks         = 28
	CorpseBlastRadius  = 3
	CorpseBlastDamage  = 28
	DrainRange         = 11
	DrainWindup        = 12
	DrainInterval      = 10
	DrainTicks         = DrainWindup + 3*DrainInterval
	DrainDamage        = 6
	SickleCastTicks    = 13
	SickleSpeed        = 17
	SickleRadius       = .52
	SickleReach        = 13
	SickleLife         = 2.15
	MimicWakeTicks     = 14
	MimicBiteTicks     = 11
	MimicTongueTicks   = 16
	MimicLeapTicks     = 21
	MimicRecoverTicks  = 6
	MimicReach         = 2.55
	MimicTongue        = 10
	MimicLanding       = 2.65
	MimicAirTicks      = 11
	MimicReelTicks     = 12
	MimicHoldTicks     = 2 * p.TickRate
	MimicReleaseDamage = 20
)
