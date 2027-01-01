package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

// The encounter clock is independent of ordinary enemy attack and stun timers.
type kingFight struct {
	protocol.KingState
	boss        *Enemy
	blows       int
	bashes      int
	lastBash    int
	bashChoices int
	cuts        int
	struck      map[*Player]bool   // one contact per hero per leg, even after reconnect
	hitUntil    map[*Player]uint64 // protects a hero standing near a reversal
	runStep     float32            // fixed for this leg, including low-health speed changes
	stepBudget  float32            // forward steps can close only the locked initial gap

}

func (e *Enemy) anchored() bool {
	switch e.Kind {
	case protocol.Morgrave, protocol.SummonAltar, protocol.Lich, protocol.LichCrystal, protocol.LichPrison, protocol.LichAnchor:
		return true
	}
	return false
}
func (e *Enemy) immovable() bool {
	return e.gargoyleSleeping || e.Kind == protocol.Gargoyle && e.ImpactTick != 0 || e.spiderFixed() || e.anchored() || e.fusing() || e.Kind == protocol.BoneRat && e.ImpactTick != 0
}

func (k *kingFight) snapshot() *protocol.KingState {
	s := k.KingState
	if s.LeapImpact != nil {
		i := *s.LeapImpact
		s.LeapImpact = &i
	}
	if s.Interrupted != nil {
		i := *s.Interrupted
		s.Interrupted = &i
	}
	if s.Fracture != nil {
		f := *s.Fracture
		s.Fracture = &f
	}
	s.Flanks = append([]protocol.KingWave(nil), k.Flanks...)
	s.Spawns = append([]protocol.Vec2(nil), k.Spawns...)
	if s.Wave != nil {
		v := *s.Wave
		s.Wave = &v
	}
	return &s
}
func (k *kingFight) set(action protocol.KingAction, tick, duration uint64) {
	k.Interrupted = nil
	switch action {
	case protocol.Roar:
		k.Interrupted = &protocol.KingInterrupted{Action: k.Action, LastAction: k.LastAction, Start: k.Start, End: k.End, Contact: k.Contact, SwingSide: k.SwingSide}
		k.LastAction, k.Contact = "", 0
	case protocol.Recover, protocol.Exposed:
		k.LastAction, k.Contact = k.Action, tick
	case protocol.Approach, protocol.Sweep, protocol.KingHew, protocol.KingBash:
		// Keep the previous blade follow-through while a new cue blends in.
	case protocol.Pounce:
		if k.Action == protocol.Exposed {
			k.LastAction, k.Contact = protocol.Exposed, tick
		} else if k.Action == protocol.Recover && k.LastAction == protocol.KingLeap {
			k.LastAction, k.Contact = protocol.KingLeap, tick
		} else {
			k.LastAction, k.Contact = "", 0
		}
	default:
		k.LastAction, k.Contact = "", 0
	}
	if action == protocol.Sweep {
		k.struck = make(map[*Player]bool)
	}
	k.Action, k.Start, k.End = action, tick, tick+duration
	if action != protocol.Pull && action != protocol.Hook {
		k.Hooked = 0
	}
	k.boss.Velocity = protocol.Vec2{}
}

func (w *World) startKing(room *dungeon.Room, e *Enemy) {
	n := 0
	center := room.Bounds.Center()
	away := protocol.Vec2{}
	for _, p := range w.sortedPlayers() {
		if !p.Dead {
			n++
			away = away.Add(center.Sub(p.Position))
		}
	}
	e.MaxHP = config.KingHP + float32(max(0, n-1))*(config.KingHP*config.KingExtra)
	if w.campaignProgression {
		e.MaxHP = float32(config.MazeKingHP + max(0, n-1)*config.MazeKingPerAlly)
	}
	e.HP = e.MaxHP
	// Prefer the far side of the central clear space, even with a lateral entrance.
	best := float32(-1)
	for i := -2; i <= 2; i++ {
		for j := -2; j <= 2; j++ {
			pos := center.Add(protocol.Vec2{X: float32(i), Y: float32(j)})
			if !w.Dungeon.CanOccupy(pos, e.Radius) {
				continue
			}
			gap := float32(100)
			for _, p := range w.Players {
				if !p.Dead {
					gap = min(gap, pos.Distance(p.Position))
				}
			}
			score := gap + .2*pos.Sub(center).Dot(away.Normalize())
			if score > best {
				best, e.Position = score, pos
			}
		}
	}
	w.king = &kingFight{boss: e, KingState: protocol.KingState{ID: e.ID, Phase: 1, Direction: away.Mul(-1).Normalize()}}
	w.king.set(protocol.Approach, w.Tick, config.KingIntro)
}

func (w *World) finishKing() {
	w.king.boss.PhaseTick = w.Tick
	w.king.boss.Aim = w.king.boss.Position.Add(w.king.Direction)
	for id, e := range w.Enemies {
		if e != w.king.boss || !e.Dead {
			delete(w.Enemies, id)
		}
	}
	clear(w.Traps)
	clear(w.Projectiles)
	w.Areas = nil
	w.king = nil
}

// A threshold crossed on a contact tick cancels the pending hit. The
// transformation is monotone: no second roar after healing or reconnect.
func (w *World) kingPhase() {
	k := w.king
	if k.Phase != 1 || k.boss.HP > config.KingSecond*k.boss.MaxHP {
		return
	}
	k.Phase, k.PhaseStart, k.Length = 2, w.Tick, 0
	k.set(protocol.Roar, w.Tick, config.KingRoarTicks)
}

func kingSector(delta, dir protocol.Vec2) bool {
	d := delta.Length()
	return d <= config.KingSweepRadius && delta.Dot(dir)+.00001 >= d*config.KingSweepCos
}

// Receiver of authoritative ticks after friendly combat, not on the render clock.
func (w *World) resolveKing(starts map[*Player]protocol.Vec2) {
	k := w.king
	if k == nil || k.boss.Dead {
		return
	}
	w.kingPhase()
	if k.Fracture != nil && w.Tick-k.Fracture.Contact >= config.KingFractureTicks {
		k.Fracture = nil
	}
	if k.LeapImpact != nil && w.Tick-k.LeapImpact.Contact >= config.KingLeapImpactTicks {
		k.LeapImpact = nil
	}
	switch k.Action {
	case protocol.Approach:
		w.kingApproach()
	case protocol.Pounce:
		w.kingPounce(starts)
	case protocol.KingLeap:
		w.kingLeap()
	case protocol.KingBash:
		w.kingWindupStep()
		if w.Tick >= k.End {
			w.kingBashContact()
			k.set(protocol.Recover, w.Tick, config.KingBashRecovery)
		}
	case protocol.Sweep:
		w.kingWindupStep()
		w.kingSweepContact(starts, float32(w.Tick-k.Start))
		if w.Tick >= k.End {
			recover := uint64(config.KingRecovery)
			if k.blows%3 == 2 {
				recover = config.KingComboRecovery
			}
			k.set(protocol.Recover, w.Tick, recover)
		}
	default:
		if k.Action == protocol.Recover && k.LastAction == protocol.Sweep {
			w.kingSweepContact(starts, float32(w.Tick-k.Contact+config.KingSweepTicks))
		}
		if w.Tick < k.End {
			return
		}
		switch k.Action {
		case protocol.KingHew:
			k.Fracture = &protocol.KingFracture{Origin: k.boss.Position, Direction: k.Direction, Contact: w.Tick}
			w.kingSwordContact()
			k.set(protocol.Recover, w.Tick, config.KingHewRecovery)
		case protocol.Roar:
			for _, h := range w.sortedPlayers() {
				if h.RoomID == k.boss.RoomID && h.InvulnerableUntil <= w.Time {
					w.applyCondition(h, protocol.Stun, k.ID, config.KingStun)
				}
			}
			k.set(protocol.Recover, w.Tick, config.KingRoarRecover)
		case protocol.Exposed:
			// Publish a fresh lane, retaining a distinct restart seam.
			w.kingApproach()
		case protocol.Recover:
			if k.Phase == 2 && k.LastAction == protocol.KingLeap {
				// Preserve the landing/restart seam on exactly this next lane.
				w.kingApproach()
				return
			}
			k.set(protocol.Approach, w.Tick, config.KingAdvance)
			if k.Phase == 2 {
				w.kingApproach()
			}
		}
	}
}
