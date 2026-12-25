package config

import p "dungeonforge/internal/protocol"

// Physical geometry and timing shared directly by authority and rendering.
// Time remains the fixed 30 Hz combat clock, even at a high rendering FPS.
const (
	LichGraspWindup        = 27
	LichGraspFastWindup    = 24
	LichGraspTravel        = 18
	LichGraspLaneSpacing   = 3.4
	LichGraspFade          = 8
	LichGraspRecover       = 20
	LichGraspRadius        = .95
	LichHandRadius         = LichGraspRadius
	LichGraspDamage        = 30
	LichGraspBehind        = 4.2
	LichGraspFollow        = 3.2
	LichAnchorHP           = 62
	LichAnchorRadius       = .52
	LichThreadWindup       = 24
	LichThreadFastWindup   = 21
	LichThreadTravel       = 70
	LichThreadHalfWidth    = .24
	LichThreadDamage       = 27
	LichThreadRecover      = 22
	LichThreadBreakRecover = 30
	LichThreadMinRange     = 4.2
	LichThreadMaxRange     = 9.0
	LichThreadMaxArc       = 1.75 // radians, not degrees
	LichThreadMinArc       = .70
)

func LichGraspWindupTicks(phase int) uint64 {
	if phase >= 3 {
		return LichGraspFastWindup
	}
	return LichGraspWindup
}
func LichThreadWindupTicks(phase int) uint64 {
	if phase >= 3 {
		return LichThreadFastWindup
	}
	return LichThreadWindup
}

// The warning is stationary at Origin until Release. The actual attack
// then advances uniformly to Target. After Finish the hand is harmless.
func LichHandPosition(hand *p.LichHandState, tick float64) p.Vec2 {
	if hand == nil {
		return p.Vec2{}
	}
	if hand.Finish <= hand.Release {
		return hand.Origin
	}
	t := float32(max(0, min(1, (tick-float64(hand.Release))/float64(hand.Finish-hand.Release))))
	return hand.Origin.Add(hand.Target.Sub(hand.Origin).Mul(t))
}

// One primary plus separate parallel flanks. Tight map geometry may reduce
// the actual lane count, but never invent an obstructed or overlapping path.
func LichGraspCount(phase int) int { return min(3, max(2, phase+1)) }
