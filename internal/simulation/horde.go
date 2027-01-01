package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

// The private plan reserves space for the entire party and all earlier
// waves, including zombies. Never queue a spawn behind a living enemy.
func (w *World) freePoints(points []protocol.Vec2, count int) []protocol.Vec2 {
	radius := config.HordeRadius()
	if w.Dungeon.IsMaze() {
		radius = config.MazeWaveRadius()
	}
	free := make([]protocol.Vec2, 0, count)
next:
	for _, pos := range points {
		for _, p := range w.Players {
			if !p.Dead && p.Position.Distance(pos) < radius+config.PlayerRadius {
				continue next
			}
		}
		for _, e := range w.Enemies {
			if !e.Dead && e.Position.Distance(pos) < radius+e.Radius {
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

func (w *World) releaseWave(room *dungeon.Room) {
	v := &w.wave
	plan := room.Waves[v.Number]
	kinds := plan.ForParty(w.hordeParty)
	points := w.freePoints(plan.Points, len(kinds))
	if len(points) < len(kinds) {
		// Never drop half a pack or consume its index. Retry next tick.
		return
	}
	for i, k := range kinds {
		e := w.spawnEnemy(room, dungeon.Spawn{Kind: k, Position: points[i]})
		e.State, e.PhaseTick = protocol.Emerging, w.Tick
		e.Aim = room.Bounds.Center()
	}
	v.Number++
	v.Phase, v.NextTick = protocol.WaveActive, 0
	if v.Number < v.Total {
		v.NextTick = w.Tick + plan.Interval
	}
}

// Run after lethal hits and wipe resolution. A scheduled release stays
// committed even if infection adds a zombie during an empty interval.
func (w *World) advanceWave(room *dungeon.Room, alive int) bool {
	v := &w.wave
	empty := alive == 0
	if v.Number == v.Total {
		if empty {
			v.Phase = protocol.WaveComplete
		}
		return empty
	}
	if empty && v.Number > 0 && v.Phase == protocol.WaveActive {
		v.Phase = protocol.WavePause
		v.NextTick = min(v.NextTick, w.Tick+room.Waves[v.Number-1].Pause)
	}
	if w.Tick >= v.NextTick && (!w.Dungeon.IsMaze() || alive <= w.hordeParty) {
		w.releaseWave(room)
	}
	return false
}

// The live encounter's current wave and pause are public feedback. Keep the
// remaining wave count, spawn locations, roster and release schedule private.
// A pause indicates that reinforcement is pending, not when it will spawn.
func (w *World) publicWave() protocol.WaveState {
	v := protocol.WaveState{RoomID: w.wave.RoomID, Phase: w.wave.Phase}
	if w.Dungeon.IsMaze() {
		v.Number = w.wave.Number
	} else if v.Phase == protocol.WavePause {
		v.Phase = protocol.WaveActive
	}
	return v
}
