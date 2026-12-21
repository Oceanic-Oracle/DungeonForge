package config

import "dungeonforge/internal/protocol"

const (
	HordeFirst    = 3
	HordeLast     = 5
	HordeInterval = 3 * protocol.TickRate
	HordeWarning  = protocol.TickRate
	HordeRetries  = 2
)

func HordeRadius() float32 {
	return max(Monsters[protocol.BoneRat].Radius, Monsters[protocol.ExplodingSkull].Radius)
}

type WaveSize struct{ Rats, Skulls int }

var MazeWaves = []WaveSize{{5, 1}, {6, 2}, {8, 3}}
var HordeWaves = []WaveSize{{4, 0}, {5, 1}, {6, 2}}
