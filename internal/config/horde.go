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

func MazeWaveRadius() float32 {
	return max(HordeRadius(),
		Monsters[protocol.SkeletonWarrior].Radius, Monsters[protocol.SkeletonArcher].Radius)
}

// The compact campaign has its own pacing. The short generated dungeon and
// the practice range keep their original, fully overlapping horde.
const (
	MazeHordes      = 6
	MazeMinWaves    = 7
	MazeMaxWaves    = 9
	MazeMinInterval = 6 * protocol.TickRate
	MazeMaxInterval = 9 * protocol.TickRate
	MazeMinPause    = protocol.TickRate * 2 / 3
	MazeMaxPause    = protocol.TickRate * 4 / 3
)

// Enemy count in one wave, before any surviving enemies from earlier waves.
func MazeWaveLimit(party int) int { return 3 + 2*(party-1) }
