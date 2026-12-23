package render

import (
	"math"
	"slices"

	"dungeonforge/internal/protocol"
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
	for i, h := range s.Players {
		if h.Class != protocol.Guardian {
			continue
		}
		if f.swords == nil {
			f.swords = make(map[protocol.EntityID]*swordSwing)
		}
		sw := f.swords[h.ID]
		if sw == nil {
			sw = &swordSwing{room: h.RoomID}
			f.swords[h.ID] = sw
		} else if sw.room != h.RoomID {
			*sw = swordSwing{room: h.RoomID, since: s.Tick}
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
		s.Players[i] = sw.pose(s, h)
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
