package config

// KingBrakeDistance is the fraction of a final harmless return traversed
// at normalized time u. Its derivative decreases from 1.25 to zero; the
// absolute speed never exceeds the ordinary run, because braked duration
// is scaled by 1/KingBrakeAverage before rounding up to a simulation tick.
func KingBrakeDistance(u float32) float32 {
	u = max(0, min(1, u))
	u2 := u * u
	return (5*u - u*u2*u2) / 4
}

// KingBrakeSpeed is d/du of KingBrakeDistance, not a velocity in m/s.
// Multiply by whole lane length / whole lane duration in seconds.
func KingBrakeSpeed(u float32) float32 {
	u = max(0, min(1, u))
	u2 := u * u
	return 1.25 * (1 - u2*u2)
}

// KingLeapHeight is the airborne root displacement (world metres) at
// elapsed simulation ticks from the beginning of the locked leap cue.
func KingLeapHeight(age float32) float32 {
	u := max(0, min(1, (age-KingLeapWindup)/KingLeapAir))
	return 4 * KingLeapHeightMax * u * (1 - u)
}
