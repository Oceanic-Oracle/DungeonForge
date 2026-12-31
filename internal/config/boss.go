package config

import "dungeonforge/internal/protocol"

const (
	KingHP                = 900
	KingExtra             = .65
	MazeKingHP            = 1050
	MazeKingPerAlly       = 900
	KingSpeed             = 3.8
	KingStopRange         = 1.55
	KingSlowFactor        = .5
	KingAltarRange        = 3
	KingDoubleSummon      = 3
	KingSecond            = .50
	KingThird             = .35 // legacy captures only; the encounter has two phases
	KingIntro             = 45
	KingHewTicks          = 16
	KingHewReach          = 9.0
	KingHewHalf           = .70               // legacy lane presentation, unused by v40 simulation
	KingHewHalfAngle      = .7330382858376184 // 42 degrees
	KingHewRecovery       = 27
	KingFractureTicks     = 39
	KingStepTicks         = 6
	KingStepSpeed         = 6.3
	KingStepReach         = KingStepTicks * KingStepSpeed * FixedDelta
	KingLastRunSpeed      = 35
	KingHitGrace          = 18
	KingHewDamage         = 23
	KingRoarRecover       = KingStun + 24 // hold the scream, then allow an actionable pickup window
	KingOrbitSpeed        = 8.4
	KingOrbitTicks        = 18
	KingOrbitRadius       = 3.8
	KingHuntTicks         = 15
	KingPounceHalf        = .98 // rounded centre overlap of the two visible bodies
	KingPounceSpeed       = 30
	KingPounceSpread      = 2.0 // initial lateral aim spread, metres on the target plane
	KingPounceReach       = 12.0
	KingPounceMinReach    = 7.0
	KingPounceAttackReach = 15.0 // only extend a targeted lane to cross and overshoot
	KingPounceOverrun     = 2.0
	KingLeapSlot          = 8 // every other six-leg series replaces its attack slot
	KingPounceDamage      = 12
	KingLeapWindup        = 18
	KingLeapAir           = 14
	KingLeapRecovery      = 18
	KingLeapReach         = 12.0
	KingLeapMinReach      = 2.5
	KingLeapLeadSeconds   = .30  // sample lateral motion once, before the crouch
	KingLeapMaxLead       = 1.15 // keep the original position inside the landing footprint
	KingLeapRadius        = 1.6
	KingLeapHeightMax     = 1.8
	KingLeapDamage        = 19
	KingLeapImpactTicks   = 90 // fixed landing scar, no lingering damage
	KingLeapBurstTicks    = 20 // short initial debris burst
	KingBrakeMinTicks     = 5
	KingBrakeAverage      = .8
	KingPounceCount       = 6   // five attack/flank legs, harmless side return, then an open window
	KingLastStand         = .18 // faster cadence, not a third phase
	KingQuickOrbit        = 9
	KingRecovery          = 9
	KingComboRecovery     = 21
	KingAdvance           = 1
	KingComboGap          = 9
	KingMiss              = 45
	KingRoarTicks         = 48
	KingStun              = 75 // one-time transformation, 2.5 seconds
	KingHookTicks         = 32
	KingHookRange         = 12
	KingHookHalf          = .8
	KingPullTicks         = 12
	KingPullStep          = .52
	KingBraceTicks        = 31
	KingRushRange         = 9
	KingRushStep          = .48
	KingRushHalf          = 1.12
	KingRushDamage        = 24
	KingBashTicks         = 16
	KingBashRecovery      = 24
	KingBashDamage        = 14
	KingBashStun          = 9    // 0.3s at 30Hz; the remaining recovery is actionable
	KingBashReach         = 1.13 // physical free-hand socket, metres ahead of boss
	KingBashSide          = .20  // metres to the model's right (free hand)
	KingBashRadius        = .21  // knuckle radius; add the player's body radius
	KingBashPush          = .55
	KingBashStepTicks     = 7
	KingBashStepSpeed     = 2.7
	KingBashStepReach     = KingBashStepTicks * KingBashStepSpeed * FixedDelta
	KingBashTrigger       = KingBashReach + KingBashRadius + PlayerRadius + KingBashStepReach - .10
	KingSweepTicks        = 10
	KingSweepLoadTicks    = 6
	KingSweepFollowTicks  = 3
	KingSweepRadius       = 2.45
	KingSweepCos          = .5
	KingSweepDamage       = 18
	KingWaveTicks         = 33
	KingWaveHalf          = 1
	KingFlankAngle        = .82
	KingWaveSpeed         = 8
	KingWaveDamage        = 18
	KingExposed           = 39
	KingLastExposed       = 30
	KingRestGap           = 2.2
	KingMultiplier        = 1.30
	KingRitual            = 4 * protocol.TickRate
	KingPeriod            = 16 * protocol.TickRate
	KingLimit             = 2
	AltarHP               = 12
)

// Keep the full roar cue in every phase. This scaling applies to the
// weapon windups and to the client's reconstruction of the sword trail.
func KingWindup(phase int, ticks uint64) uint64 {
	if phase == 3 {
		return ticks * 4 / 5
	}
	return ticks
}

// KingHarmlessRun is shared by the authoritative hit test and dash VFX.
// Safe departure gives the hero a fair exit from the punish window;
// safe return deliberately ends beside the hero without contact damage.
func KingHarmlessRun(pass uint32, lastAction protocol.KingAction) bool {
	return pass > 0 && (pass%KingPounceCount == 0 || lastAction == protocol.Exposed)
}

// Shared Morgrave key pickup is physical proximity in the actual room.
const CryptKeyPickupRadius float32 = 1.05
