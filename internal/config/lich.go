package config

import "dungeonforge/internal/protocol"

// Lich is the three-stage final encounter. All durations use the existing
// authoritative 30 Hz clock. Values are provisional for playtesting.
const (
	LichHP                    = 1400
	LichExtra                 = .65
	MazeLichPerAlly           = 1300
	LichSecond                = .66
	LichThird                 = .40
	LichRadius                = .66
	LichIntroTicks            = 96
	LichRevealPause           = 8
	LichGlideTicks            = 22
	LichGlideFinalTicks       = 20
	LichGlideDistance         = 2.8
	LichGlideRetreatGap       = 3.2
	LichGlideApproachGap      = 8.5
	LichVolleyTicks           = 18
	LichVolleyRecover         = 13
	LichVolleyDamage          = 18
	LichVolleySpeed           = 19
	LichVolleyRadius          = .22
	LichVolleySpread          = .22
	LichVolleySpacing         = .78
	LichVolleyCount           = 5
	LichVolleyFollowTicks     = 15
	LichVolleyLeadMax         = 2.1
	LichVolleyOffset          = .08
	LichCurseTicks            = 27
	LichCurseRecover          = 14
	LichCurseRadius           = 2.6
	LichCurseSideRadius       = 1.32
	LichCurseSideOffset       = 4.65
	LichCurseDamage           = 21
	LichCurseFear             = 18
	LichCurseSilence          = 30
	LichCurseLife             = 90
	LichCursePulse            = 30
	LichCursePulseDamage      = 10
	LichTeleportTicks         = 14
	LichTeleportRecover       = 13
	LichCrystalTicks          = 24
	LichCrystalRecover        = 17
	LichCrystalHP             = 60
	LichCrystalRadius         = .48
	LichCrystalCount          = 2
	LichWardClericCount       = 2
	LichWardClericHP          = 74
	LichWardClericDamage      = 12
	LichWardHealCount         = 3
	LichWardHealAmount        = 40
	LichWardHealRange         = 14
	LichWardHealTicks         = 23
	LichWardHealCooldown      = 3.2
	LichWardHealInterrupt     = 20
	LichCrystalDistance       = 8.5
	LichCrystalSeparation     = 10
	LichTeleportDistance      = 9.5
	LichTeleportHeroGap       = 7.5
	LichSummonTicks           = 22
	LichSummonRecover         = 16
	LichSummonLimit           = 3
	LichSummonAlive           = 2
	LichSummonHP              = 64
	LichSummonDamage          = 11
	LichDrainTicks            = 39
	LichDrainRecover          = 18
	LichDrainInterruptRecover = 32
	LichDrainInterruptDamage  = 26
	LichDrainInterruptExtra   = 8
	LichDrainRange            = 9
	LichDrainDamage           = 27
	LichDrainHeal             = 28
	LichHealBudget            = 84
	LichPrisonTicks           = 25
	LichPrisonLockAhead       = 12
	LichPrisonLeadMax         = 1.5
	LichPrisonRecover         = 24
	LichPrisonRadius          = 1.8
	LichPrisonBody            = .55
	LichPrisonHP              = 28
	LichPrisonHold            = 90
	LichPrisonSocket          = 1.25
	LichRaiseTicks            = 26
	LichRaiseRecover          = 16
	LichRaiseLimit            = 1
	LichReapTicks             = 26
	LichReapRecover           = 17
	LichReapRadius            = 9.5
	LichReapWaveTicks         = 22
	LichReapWaveFade          = 5
	LichReapWaveHalfWidth     = .35
	LichReapDamage            = 34
	LichReapHeal              = 14
	LichCollapseTicks         = 26
	LichCollapseRecover       = 16
	LichCollapsePulse         = 30
	LichCollapseDamage        = 12
	LichCollapseMax           = 4
	LichCollapseRadius        = 3.1
	LichSafeCross             = 2.15
	LichSafeOuter             = 1.25
	LichControlGap            = 5 * protocol.TickRate
	LichCastEcho              = 18
	LichTransitionRecover     = 16
	LichThreadRotationGap     = 8 * protocol.TickRate
)

// Solo campaign only. A single hero must personally deal with every
// ward and healer, so give time for the journey without shortening the
// actual casts, weakening their damage, or changing their presentation.
const (
	LichSoloWardClericHP   = 62
	LichSoloWardHealCount  = 2
	LichSoloPause          = 8
	LichSoloCrystalPause   = 10
	LichSoloPreparation    = .15
	LichSoloPreparationCap = .85
)

// The last phase accelerates casts and pauses without eliminating any
// escape cue or the post-cast response window.
func LichTempo(phase int, ticks uint64) uint64 {
	if phase == 3 {
		return max(uint64(10), ticks*4/5)
	}
	return ticks
}

// Five actual projectiles form each salvo; the phase determines how many
// freshly aimed salvos make up one uninterrupted attack sequence.
func LichVolleyBursts(phase int) int { return max(1, min(3, phase)) }

func LichVolleyBurstRecover(phase int) uint64 {
	if phase == 3 {
		return 6
	}
	return 7
}

// The Reap zone's Radius is its maximum reach, not a simultaneous damaging
// disk. This shared radius is the moving physical blade front. After the
// travel window the remaining visible echo cannot harm anyone.
func LichReapFront(elapsed float64) float32 {
	return float32(max(0, min(1, elapsed/LichReapWaveTicks))) * LichReapRadius
}

// A deliberate floating step accelerates and settles instead of snapping
// between positions. Server and presentation use the same normalized clock.
func LichGlideDuration(phase int) uint64 {
	if phase == 3 {
		return LichGlideFinalTicks
	}
	return LichGlideTicks
}

func LichGlideProgress(elapsed, duration float64) float32 {
	if duration <= 0 {
		return 1
	}
	u := max(0, min(1, elapsed/duration))
	return float32(u * u * (3 - 2*u))
}
