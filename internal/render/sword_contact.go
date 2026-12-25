package render

import (
	"math"
	"slices"

	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
)

// Slow the windup, accelerate through contact, then settle back into guard.
func swordTempo(t float32) float32 {
	t = max(0, min(1, t))
	if t < .6 {
		return t * (.55 + .75*t)
	}
	u := (t - .6) / .4
	return .6 + .4*u*(1.45-.45*u)
}

const (
	swordNormalPause = .040
	swordThirdPause  = .050
	swordHeavyPause  = .080
	swordKillPause   = .090
)

type swordSwing struct {
	room                   protocol.RoomID
	since                  uint64
	start                  int64
	step                   uint8
	shown, stopped, resume float32
	trail                  fireHistory
}

func swordPause(hit protocol.HitEffect) float32 {
	switch {
	case hit.Sword.Kill:
		return swordKillPause
	case hit.Heavy:
		return swordHeavyPause
	case hit.Sword.Step == 3:
		return swordThirdPause
	default:
		return swordNormalPause
	}
}

// Prepare one visual copy for both shadow and colour passes. A hit can
// survive a room change in the server's damage-number history.
func (f *skillFrame) prepareSwords(s protocol.Snapshot) protocol.Snapshot {
	if prev := f.snapshot; prev.RunID != s.RunID || prev.Training.Epoch != s.Training.Epoch || s.Tick < prev.Tick {
		clear(f.swords)
	}
	copied := false
	_, kingRoom, kingArena := view.KingArena(s)
	for i, h := range s.Players {
		if h.Class != protocol.Guardian {
			continue
		}
		if f.swords == nil {
			f.swords = make(map[protocol.EntityID]*swordSwing)
		}
		clock := s
		buffered := kingArena && h.RoomID == kingRoom && s.SwarmTick > 0
		if buffered {
			clock = morgraveClock(s)
		}
		sw := f.swords[h.ID]
		if sw == nil {
			sw = &swordSwing{room: h.RoomID}
			f.swords[h.ID] = sw
		} else if sw.room != h.RoomID {
			*sw = swordSwing{room: h.RoomID, since: clock.Tick}
			f.embers = fireHistory{}
		}
		if !h.AttackPending || h.Dead || h.AttackDuration <= 0 {
			sw.step, sw.trail.count = 0, 0
			continue
		}
		if !copied {
			s.Players = slices.Clone(s.Players)
			copied = true
		}
		if buffered {
			s.Players[i] = sw.poseBuffered(clock, h)
		} else {
			s.Players[i] = sw.pose(s, h)
		}
	}
	// Most frames need no copy. Keep non-sword feedback untouched.
	stale := func(hit protocol.HitEffect) bool {
		if hit.Sword == nil {
			return false
		}
		sw := f.swords[hit.Sword.Owner]
		return sw != nil && hit.Tick < sw.since
	}
	if slices.ContainsFunc(s.Hits, stale) {
		s.Hits = slices.DeleteFunc(slices.Clone(s.Hits), stale)
	}
	return s
}

// A late confirmation can stop the blade where it is, never rewind it.
// Spend the remaining recovery time catching up to the original end tick.
func (sw *swordSwing) pose(s protocol.Snapshot, h protocol.PlayerState) protocol.PlayerState {
	base := h.AttackDuration - h.AttackStateLeft
	start := int64(s.Tick) - int64(math.Round(float64(base*protocol.TickRate)))
	if start != sw.start || sw.step != h.SwordStep {
		*sw = swordSwing{room: sw.room, since: sw.since, start: start, step: h.SwordStep}
	}
	elapsed := min(h.AttackDuration, base+s.FrameOffset)
	contact := h.AttackDuration * .6
	// Between packets the client extrapolates up to one snapshot ahead.
	// Approach the contact pose through that last interval so a normal
	// confirmation at 15 Hz catches the blade on the aim line at any FPS.
	const interval = float32(protocol.SnapshotEvery) / protocol.TickRate
	if base < contact-.000001 && base+interval > contact {
		elapsed = base + (contact-base)*min(1, s.FrameOffset/interval)
	}
	if sw.resume == 0 && base >= contact-.000001 {
		var pause float32
		for _, hit := range s.Hits {
			c := hit.Sword
			if c == nil || c.Owner != h.ID || c.Step != h.SwordStep || hit.Tick > s.Tick || hit.Tick < sw.since || int64(hit.Tick) < start {
				continue
			}
			pause = max(pause, swordPause(hit))
		}
		// Leave at least one tick to recover. Very old effects must
		// not interrupt the return to guard.
		if pause > 0 && h.AttackDuration-elapsed >= pause+1.0/protocol.TickRate {
			sw.stopped = max(contact, sw.shown)
			sw.resume = elapsed + pause
		}
	}
	if sw.resume > 0 {
		u := max(0, elapsed-sw.resume) / (h.AttackDuration - sw.resume)
		elapsed = sw.stopped + u*(h.AttackDuration-sw.stopped)
	}
	sw.shown = max(sw.shown, elapsed)
	h.AttackStateLeft = max(0, h.AttackDuration-sw.shown)
	return h
}

// Morgrave uses the buffered position/state clock, so its opponent's
// sword must not extrapolate nearly two packets ahead of the visible body.
// Reach the central keyframe on the actual integer server contact tick,
// then pause there only for a confirmed hit. A miss never gains a pause.
func (sw *swordSwing) poseBuffered(s protocol.Snapshot, h protocol.PlayerState) protocol.PlayerState {
	base := h.AttackDuration - h.AttackStateLeft
	start := int64(s.Tick) - int64(math.Round(float64(base*protocol.TickRate)))
	if start != sw.start || sw.step != h.SwordStep {
		*sw = swordSwing{room: sw.room, since: sw.since, start: start, step: h.SwordStep}
	}
	elapsed := min(h.AttackDuration, base+s.FrameOffset)
	centre := h.AttackDuration * .6
	ticks := int64(math.Ceil(float64(centre*protocol.TickRate) - .0001))
	contact := float32(ticks) / protocol.TickRate
	var pause float32
	if elapsed >= contact-.000001 {
		for _, hit := range s.Hits {
			c := hit.Sword
			if c != nil && c.Owner == h.ID && c.Step == h.SwordStep && int64(hit.Tick) == start+ticks && hit.Tick >= sw.since && hit.Tick <= s.Tick {
				pause = max(pause, swordPause(hit))
			}
		}
		if h.AttackDuration-contact < pause+1./protocol.TickRate {
			pause = 0
		}
	}
	shown := centre
	if elapsed < contact {
		shown = centre * max(float32(0), elapsed) / max(.0001, contact)
	} else {
		u := max(float32(0), min(float32(1), (elapsed-contact-pause)/max(.0001, h.AttackDuration-contact-pause)))
		shown = centre + (h.AttackDuration-centre)*u
	}
	// A late packet never rewinds the already seen blade.
	sw.shown = max(sw.shown, shown)
	h.AttackStateLeft = max(0, h.AttackDuration-sw.shown)
	return h
}

// At the centre of swordArc the blade travels along local +X and down,
// reverses on II, then sweeps horizontally along +X on III.
func swordTangent(c *protocol.SwordContact) point3 {
	right := c.Direction.Normalize().Perp().Mul(-1)
	switch c.Step {
	case 2:
		return worldPosition(right.Mul(-1), .55)
	case 3:
		return worldPosition(right, 0)
	default:
		return worldPosition(right, -.55)
	}
}
