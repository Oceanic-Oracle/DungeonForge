package config

// Physical distance in tiles, not additional range on the sword's damage sector.
var SwordAdvance = [3]float32{.72, .78, .9}

const (
	CountercutWindow     = uint64(36) // 1.2 seconds at 30 Hz
	CountercutCooldown   = uint64(75)
	CountercutFraction   = float32(.40)
	CountercutMaxHP      = float32(8)
	SwordFinisherFlinch  = float32(.30)
	RangerWithdrawThreat = float32(3)
	RangerWithdrawExtra  = float32(1.1)
	RangerWithdrawRefund = float32(6)
)
