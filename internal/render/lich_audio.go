package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Use separate playback voices so a party member's spells can't interrupt
// the entrance, or get cut off when the training arena is reset.
const (
	lichWindCue   cueID = "lich-wind"
	lichChargeCue cueID = "lich-charge"
	lichBurstCue  cueID = "lich-burst"
)

// The first snapshot of a training epoch can already be in the intro.
// Remember consumed stages independently of the combat event history.
type lichIntroAudio struct {
	run, epoch, start uint64
	next              int
}

type lichIntroCue struct {
	at           float32
	id           cueID
	level, pitch float32
}

var lichIntroCues = [...]lichIntroCue{
	{0, lichWindCue, .78, .64},
	{lichArrivalForm, lichChargeCue, .76, .72},
	{lichArrivalBurst, lichBurstCue, .94, .76},
}

// Sample the buffered visual clock. Skip stale stages on late joins, and
// consume each stage just once even if interpolation steps backwards.
func (a *lichIntroAudio) advance(now float64, k *p.LichState) *lichIntroCue {
	if now < float64(k.IntroStart) || k.IntroEnd <= k.IntroStart {
		return nil
	}
	u := lichFraction(now, k.IntroStart, k.IntroEnd)
	for a.next < len(lichIntroCues) && u >= lichIntroCues[a.next].at {
		cue := &lichIntroCues[a.next]
		a.next++
		if (u-cue.at)*float32(k.IntroEnd-k.IntroStart) <= 2*p.SnapshotEvery && u < 1 {
			return cue
		}
	}
	return nil
}

func (a *gameAudio) updateLichIntro(s p.Snapshot, listener p.PlayerState, right p.Vec2) {
	k := s.Lich
	state := &a.lichIntro
	inactive := k == nil || s.WaitingHost != 0 || s.Defeat || s.Victory
	if inactive || state.run != s.RunID || state.epoch != s.Training.Epoch || state.start != k.IntroStart {
		if state.next > 0 {
			for _, cue := range lichIntroCues {
				if sound, ok := a.sounds[cue.id]; ok {
					rl.StopSound(sound)
				}
			}
		}
		*state = lichIntroAudio{}
		if inactive {
			return
		}
		state.run, state.epoch, state.start = s.RunID, s.Training.Epoch, k.IntroStart
	}
	if state.next == len(lichIntroCues) {
		return
	}
	cue := state.advance(lichNow(s), k)
	if cue == nil {
		return
	}
	for _, e := range s.Enemies {
		if e.ID != k.ID || e.Kind != p.Lich || e.Dead || e.RoomID != listener.RoomID {
			continue
		}
		dir := e.Position.Sub(listener.Position)
		pan := .5 - .24*right.Dot(dir)/(3+dir.Length())
		a.play(cue.id, cue.level*a.combatGain, pan, cue.pitch)
		return
	}
}
