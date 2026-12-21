package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

// Static clearance and spacing are guaranteed by Layout.NewDungeon.
// Use the largest radius so any remaining point fits any member of the wave.
func (w *World) freePoints(points []protocol.Vec2, count int) []protocol.Vec2 {
	radius := config.HordeRadius()
	var free []protocol.Vec2
next:
	for _, pos := range points {
		for _, p := range w.Players {
			if !p.Dead && p.Position.Distance(pos) < radius+config.PlayerRadius {
				continue next
			}
		}
		free = append(free, pos)
		if len(free) == count {
			break
		}
	}
	return free
}

func (w *World) warnWave(room *dungeon.Room, retries int) {
	plan := room.Waves[w.wave.Number-1]
	count := len(plan.Kinds)
	// On the last warning include one extra position per possible blocker.
	if retries == config.HordeRetries {
		count += protocol.MaxParty
	}
	w.waveRetries = retries
	w.wave.Phase = protocol.WaveWarning
	w.wave.NextTick = w.Tick + config.HordeWarning
	w.wave.Warnings = w.freePoints(plan.Points, count)
}

// Called after damage and wipe resolution, only when no enemies remain.
// Spawning here also keeps new actors out of this tick's AI and damage pass.
func (w *World) advanceWave(room *dungeon.Room) bool {
	v := &w.wave
	if w.Tick < v.NextTick {
		return false
	}
	switch v.Phase {
	case protocol.WavePause:
		w.warnWave(room, 0)
	case protocol.WaveWarning:
		plan := room.Waves[v.Number-1]
		points := w.freePoints(v.Warnings, len(plan.Kinds))
		if len(points) < len(plan.Kinds) {
			w.warnWave(room, w.waveRetries+1)
			return false
		}
		for i, k := range plan.Kinds {
			w.spawnEnemy(room, dungeon.Spawn{Kind: k, Position: points[i]})
		}
		v.Phase, v.Warnings, v.NextTick = protocol.WaveActive, nil, 0
	case protocol.WaveActive:
		if v.Number == v.Total {
			v.Phase = protocol.WaveComplete
			return true
		}
		v.Number++
		v.Phase = protocol.WavePause
		v.NextTick = w.Tick + config.HordeInterval - config.HordeWarning
	}
	return false
}
