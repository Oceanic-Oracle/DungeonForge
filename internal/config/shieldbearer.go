package config

// Shared planar face and snapshot clock; model origin is the centre of the feet.
// The hero body radius is added for a bash, not for interception: an ordinary
// arrow's shaft must cross the actual width of the raised board.
const (
	GuardRaised     = "guard_raised"
	GuardBash       = "guard_bash"
	GuardBreak      = "guard_broken"
	GuardOpen       = "guard_open"
	GuardFront      = .72
	GuardHalfWidth  = .52
	GuardOffset     = .035       // towards the shield hand
	GuardCos        = .573576436 // cos(55 degrees): total sector 110 degrees
	GuardTurn       = 1.74532925 // 100 degrees/s
	GuardAbsorb     = .62
	GuardCapacity   = 38
	GuardMaxHold    = 100
	GuardWindTicks  = 18
	GuardDriveTicks = 4
	GuardBashReach  = .92
	GuardOpenTicks  = 39
	GuardBreakTicks = 54
)
