package config

import "dungeonforge/internal/protocol"

const (
	HordeFirst       = 3
	HordeLast        = 5
	HordeMinWaves    = 2
	HordeMaxWaves    = 5
	HordeMinInterval = 12 * protocol.TickRate
	HordeMaxInterval = 20 * protocol.TickRate
	HordeMinPause    = 2 * protocol.TickRate
	HordeMaxPause    = 4 * protocol.TickRate
	HordeRise        = protocol.TickRate
)

func HordeBudget(party int) int { return 24 + 12*(party-1) }

func HordeRadius() float32 {
	return max(Monsters[protocol.BoneRat].Radius, Monsters[protocol.ExplodingSkull].Radius,
		Monsters[protocol.Ghoul].Radius, Monsters[protocol.Spirit].Radius, Monsters[protocol.Spearman].Radius)
}
