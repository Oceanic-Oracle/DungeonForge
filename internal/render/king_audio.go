package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type kingSound struct {
	id                cueID
	start             uint64
	level, pan, pitch float32
}

// Use the same buffered clock as the pressure waves and the moving blade.
// The latest server tick can already be on the next pass.
func kingSoundFrame(s p.Snapshot, h p.PlayerState, right p.Vec2) kingSound {
	k := s.King
	if k == nil || k.Phase != 2 || s.WaitingHost != 0 || s.Defeat || s.Victory {
		return kingSound{}
	}
	for _, e := range s.Enemies {
		if e.ID != k.ID || e.Kind != p.Morgrave || e.Dead || e.RoomID != h.RoomID {
			continue
		}
		dir := e.Position.Sub(h.Position)
		// Spread a close crossing over several frames instead of flipping
		// instantly between the left and right channels at the listener.
		distance := dir.Length()
		side := right.Dot(dir) / (3 + distance)
		switch k.Action {
		case p.Recover:
			if k.LastAction == p.Roar && k.Contact > 0 && s.Tick >= k.Contact && s.Tick < k.End {
				// The cry fills the room, even beyond melee range.
				return kingSound{kingRoarCue, k.Contact, .62, .5 - .19*side, 1}
			}
		case p.Pounce:
			if k.Pass == 0 || k.RunLength <= 0 || s.Tick < k.Start || s.Tick >= k.End {
				break
			}
			// Alternate voices so the preceding pass can decay naturally.
			id := kingRushCue
			if k.Pass%2 == 0 {
				id = kingRushAltCue
			}
			level := .53 / (1 + distance*distance/100)
			pitch := combatPitch(k.Pass - 1)
			if config.KingHarmlessRun(k.Pass, k.LastAction) {
				level *= .58
				pitch *= .91
			}
			return kingSound{id, k.Start, level, .5 - .45*side, pitch}
		}
		break
	}
	return kingSound{}
}

func (f kingSound) startsAfter(prev, now uint64) bool {
	return f.start > prev && f.start <= now && now-f.start <= 2*p.SnapshotEvery
}

func (a *gameAudio) updateKing(s p.Snapshot, h p.PlayerState, right p.Vec2) {
	prev := a.kingTick
	a.kingTick = max(prev, s.Tick)
	f := kingSoundFrame(s, h, right)
	if a.kingVoice == kingRoarCue && f.id != kingRoarCue {
		if sound, ok := a.sounds[kingRoarCue]; ok {
			rl.StopSound(sound)
		}
	}
	a.kingVoice = f.id
	if f.id == "" {
		return
	}
	if f.startsAfter(prev, s.Tick) {
		a.play(f.id, f.level*a.combatGain, f.pan, f.pitch)
	} else if sound, ok := a.sounds[f.id]; ok && rl.IsSoundPlaying(sound) {
		rl.SetSoundPan(sound, f.pan)
		rl.SetSoundVolume(sound, f.level*a.combatGain)
	}
}
