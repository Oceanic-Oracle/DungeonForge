package config

import "dungeonforge/internal/protocol"

const (
	TrailSpacing        = 1.5
	FireRadius          = .7
	TrailDamagePerTick  = 4
	StrikeBurnSeconds   = 3
	FireTicks           = 3 * protocol.TickRate
	ThunderRadius       = 2.0
	MarkAim             = 18
	MarkLead            = .30
	MarkTicks           = 36
	MarkCooldown        = 8 * protocol.TickRate
	StormRadius         = 6.5
	StormDuration       = 150
	StormWarning        = 21
	StormInterval       = 14
	StormGroups         = 10
	StormSmallRadius    = 1.2
	StormSmallDamage    = 9
	StormHitGap         = 18
	StormHitLimit       = 3
	StormTrace          = 21
	ThunderCenterDamage = 24
	CommandRadius       = 4
)
