package view

import p "dungeonforge/internal/protocol"

// PlayerStunPresentation projects stamped player/ghost stun status onto the
// very same buffered clock as world-space poses and effects. The legacy
// deadline is rewritten only in a copy used for Renderer.Draw: the latest
// packet, raw Conditions, local input guards and server timers stay intact.
func (i *Interpolator) PlayerStunPresentation(s p.Snapshot) p.Snapshot {
	if s.SwarmTick <= 0 {
		return s
	}
	var before p.Snapshot
	if i != nil && i.ready && i.latest.Tick == s.Tick && i.latest.RunID == s.RunID && i.latest.Training.Epoch == s.Training.Epoch {
		before = i.previous
	}
	drawNow := float32(s.Tick)/p.TickRate + s.FrameOffset
	timerOf := func(h p.PlayerState) p.ConditionTimer {
		if h.Conditions == nil {
			return p.ConditionTimer{}
		}
		t := h.Conditions[p.Stun]
		if t.End <= t.Start {
			return p.ConditionTimer{}
		}
		return t
	}
	adjust := func(current, old []p.PlayerState) []p.PlayerState {
		result := current
		cloned := false
		for j, h := range current {
			latest := timerOf(h)
			timer := latest
			// A not-yet-visible application must not anticipate a stun.
			// A late packet can also report its removal; use a previous
			// known deadline only until that latest confirmed clear (or
			// its own expiry, whichever occurred first).
			if latest.End == 0 || s.SwarmTick < float64(latest.Start) {
				for _, prev := range old {
					if prev.ID != h.ID {
						continue
					}
					candidate := timerOf(prev)
					if candidate.End == 0 {
						break
					}
					candidate.End = min(candidate.End, s.Tick)
					if latest.End > 0 {
						candidate.End = min(candidate.End, latest.Start)
					}
					if candidate.End > candidate.Start {
						timer = candidate
					}
					break
				}
			}
			if timer.End == 0 {
				// Backwards compatibility: snapshots without stamped timers
				// retain the ordinary legacy absolute deadline.
				continue
			}
			visible := float32(0)
			if float64(timer.Start) <= s.SwarmTick && s.SwarmTick < float64(timer.End) {
				visible = drawNow + float32(float64(timer.End)-s.SwarmTick)/p.TickRate
			}
			if visible == h.StunnedUntil {
				continue
			}
			if !cloned {
				result = append([]p.PlayerState(nil), current...)
				cloned = true
			}
			result[j].StunnedUntil = visible
		}
		return result
	}
	s.Players = adjust(s.Players, before.Players)
	s.Ghosts = adjust(s.Ghosts, before.Ghosts)
	return s
}
