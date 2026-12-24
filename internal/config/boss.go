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
	KingMiss         = 45
	KingRoarTicks    = 48
	KingStun         = 14
	KingHookTicks    = 32
	KingHookRange    = 12
	KingHookHalf     = .8
	KingPullTicks    = 12
	KingPullStep     = .52
	KingBraceTicks   = 31
	KingRushRange    = 9
	KingRushStep     = .48
	KingRushHalf     = 1.12
	KingRushDamage   = 24
	KingSweepTicks   = 27
	KingSweepRadius  = 3.5
	KingSweepCos     = .5
	KingSweepDamage  = 22
	KingWaveTicks    = 33
	KingWaveHalf     = 1
	KingFlankAngle   = .82
	KingWaveSpeed    = 8
	KingWaveDamage   = 18
	KingExposed      = 75
	KingMultiplier   = 1.30
	KingRitual       = 4 * protocol.TickRate
	KingPeriod       = 16 * protocol.TickRate
	KingLimit        = 2
	AltarHP          = 12
)

// Keep the full roar cue in every phase. This scaling applies to the
// weapon windups and to the client's reconstruction of the sword trail.
func KingWindup(phase int, ticks uint64) uint64 {
	if phase == 3 {
		return ticks * 4 / 5
	}
	return ticks
}
