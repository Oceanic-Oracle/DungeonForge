package view

import (
	"dungeonforge/internal/protocol"
	"math"
)

// KingArena identifies only Morgrave's own room. No other encounter is
// placed on the king's buffered attack-presentation clock.
func KingArena(s protocol.Snapshot) (protocol.EntityID, protocol.RoomID, bool) {
	for _, e := range s.Enemies {
		if e.Kind == protocol.Morgrave && (s.King == nil || s.King.ID == e.ID) {
			return e.ID, e.RoomID, true
		}
	}
	return 0, "", false
}

type kingGuardianSwing struct {
	player     protocol.PlayerState
	start, end uint64
	valid      bool
}

func guardianSwingWindow(h protocol.PlayerState, tick uint64) kingGuardianSwing {
	if h.Class != protocol.Guardian || !h.AttackPending || h.Dead || h.AttackDuration <= 0 {
		return kingGuardianSwing{}
	}
	elapsed := uint64(max(0, math.Round(float64((h.AttackDuration-h.AttackStateLeft)*protocol.TickRate))))
	start := tick - min(tick, elapsed)
	duration := uint64(max(1, math.Round(float64(h.AttackDuration*protocol.TickRate))))
	return kingGuardianSwing{player: h, start: start, end: start + duration, valid: true}
}
func swingAt(old, latest protocol.PlayerState, oldTick, latestTick, tick uint64) kingGuardianSwing {
	a, b := guardianSwingWindow(old, oldTick), guardianSwingWindow(latest, latestTick)
	if b.valid && tick >= b.start && tick < b.end {
		return b
	}
	if a.valid {
		if b.valid && b.start > a.start {
			a.end = min(a.end, b.start)
		}
		if !b.valid && latestTick < a.end {
			a.end = min(a.end, latestTick)
		}
		if !b.valid && latest.Conditions != nil {
			for _, kind := range []protocol.Condition{protocol.Stun, protocol.Fear} {
				timer := latest.Conditions[kind]
				if timer.End > 0 && timer.Start >= a.start {
					a.end = min(a.end, timer.Start)
				}
			}
		}
		if tick >= a.start && tick < a.end {
			return a
		}
	}
	return kingGuardianSwing{}
}

// Only Renderer.Draw calls this. Keep latest authoritative input state;
// reconstruct the attack pose and confirmed damage against Morgrave on
// the same buffered clock as both moving bodies.
func (i *Interpolator) KingWeaponPresentation(s protocol.Snapshot) protocol.Snapshot {
	if i == nil || !i.ready || s.SwarmTick <= 0 || i.latest.Tick != s.Tick || i.latest.RunID != s.RunID || i.latest.Training.Epoch != s.Training.Epoch {
		return s
	}
	id, room, ok := KingArena(s)
	if !ok {
		return s
	}
	cursor := uint64(s.SwarmTick)
	players := s.Players
	cloned := false
	for j, p := range s.Players {
		if p.Class != protocol.Guardian || p.RoomID != room {
			continue
		}
		var old, latest protocol.PlayerState
		for _, h := range i.previous.Players {
			if h.ID == p.ID {
				old = h
				break
			}
		}
		for _, h := range i.latest.Players {
			if h.ID == p.ID {
				latest = h
				break
			}
		}
		if latest.ID == 0 {
			continue
		}
		window := swingAt(old, latest, i.previous.Tick, i.latest.Tick, cursor)
		if !cloned {
			cloned = true
			players = append([]protocol.PlayerState(nil), players...)
		}
		v := &players[j]
		v.AttackPending = window.valid
		if window.valid {
			v.SwordStep = window.player.SwordStep
			v.AttackDuration = window.player.AttackDuration
			v.AttackStateLeft = max(float32(0), v.AttackDuration-float32(cursor-window.start)/protocol.TickRate)
			v.Aim = window.player.Aim // server-locked aim, never mix adjacent swings
		} else {
			v.AttackStateLeft = 0
		}
	}
	s.Players = players
	// Enemy HP and the corresponding confirmed hit effects use the same
	// rendered tick. Do not replay an old boss hit as a new event.
	var hiddenDamage float32
	var hiddenContact float64
	hidden := false
	for _, h := range s.Hits {
		if h.TargetID == id && float64(h.Tick)-float64(max(0, min(1, h.BossLead))) > s.SwarmTick {
			hidden = true
			hiddenDamage += h.Damage
			hiddenContact = max(hiddenContact, float64(h.Tick)-float64(max(0, min(1, h.BossLead))))
		}
	}
	if hidden {
		visible := make([]protocol.HitEffect, 0, len(s.Hits))
		for _, h := range s.Hits {
			if h.TargetID != id || float64(h.Tick)-float64(max(0, min(1, h.BossLead))) <= s.SwarmTick {
				visible = append(visible, h)
			}
		}
		s.Hits = visible
		s.Enemies = append([]protocol.EnemyState(nil), s.Enemies...)
		for j := range s.Enemies {
			e := &s.Enemies[j]
			if e.ID != id {
				continue
			}
			e.HP = min(e.MaxHP, e.HP+hiddenDamage)
			// A killing blow can clear KingState on the latest packet.
			// Retain the old living actor only until that displayed hit.
			if e.Dead && e.HP > 0 && s.King == nil && i.previous.King != nil && i.previous.King.ID == id {
				copy := *i.previous.King
				s.King = &copy
				s.Victory = i.previous.Victory
				e.Dead = false
				for _, prev := range i.previous.Enemies {
					if prev.ID == id {
						u := float32(1)
						if hiddenContact > float64(i.previous.Tick) {
							u = float32(max(0, min(1, (s.SwarmTick-float64(i.previous.Tick))/(hiddenContact-float64(i.previous.Tick)))))
						}
						e.Position = lerp(prev.Position, e.Position, u)
						break
					}
				}
			}
			break
		}
	}
	return s
}
