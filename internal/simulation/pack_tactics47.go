package simulation

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// No random roll or reservation table: nearby combatants see the same local
// formation. Ranged support counts as pressure but never needs to rush in.
func fieldFighter(kind p.EnemyKind) bool {
	switch kind {
	case p.SkeletonWarrior, p.Spearman, p.Zombie, p.Ghoul, p.SkeletonArcher, p.SkeletonCleric:
		return true
	}
	return false
}

func (w *World) formationMate(e *Enemy, h *Player) *Enemy {
	var best *Enemy
	gap := float32(9)
	for _, m := range w.Enemies {
		if m == e || m.Dead || m.RoomID != e.RoomID || m.TargetID != h.ID || !fieldFighter(m.Kind) {
			continue
		}
		d := m.Position.Distance(e.Position)
		if d < gap || d == gap && (best == nil || m.ID < best.ID) {
			best, gap = m, d
		}
	}
	return best
}

// Forecast where a moving body can actually go; a projection inside a cage
// or through a sealed door is never used as an attack point.
func (w *World) lanePoint(h *Player, seconds float32) p.Vec2 {
	return w.Dungeon.Move(h.Position, h.Velocity.Mul(seconds), config.PlayerRadius)
}

func crossing(e *Enemy, h *Player) bool {
	v := h.Velocity
	line := h.Position.Sub(e.Position).Normalize()
	return absSpear(v.Dot(line.Perp())) > 2.45
}

// Coordinate dangerous windups on this hero only. An enemy busy with a
// partner across the room or winding up on a second hero does not reserve
// this lane. No penalty for basic non-stunning sword attacks.
func (w *World) meleeLaneBusy(e *Enemy, h *Player) bool {
	for _, a := range w.Enemies {
		if a == e || a.Dead || a.RoomID != e.RoomID || a.Position.Distance(e.Position) > 8 {
			continue
		}
		switch a.Kind {
		case p.Spearman:
			if e.Kind == p.Spearman { // spearPartner also handles the hand-off after recovery.
				continue
			}
			_, n := config.SpearTiming(a.State)
			same := a.spearTarget == h || a.spearTarget == nil && a.TargetID == h.ID
			if same && (n > 0 || a.State == "recover" && w.Tick-a.spearRecoverTick < config.SpearPairGap) {
				return true
			}
		case p.SkeletonWarrior:
			if a.TargetID == h.ID && a.AttackPending && (a.AttackStuns || a.State == "lunge") {
				return true
			}
		case p.Ghoul, p.Spirit:
			if a.TargetID == h.ID && (a.State == "scream" || a.State == "bite_ready" || a.State == "leap") && a.ImpactTick > w.Tick {
				return true
			}
		}
	}
	return false
}

// A slight positioning preference in a real party, not a taunt or a mob
// lottery. Threat, proximity, visibility, decoys and class skills still win.
func (w *World) formationTargetScore(e *Enemy, h *Player) float32 {
	if len(w.Players) < 2 || !fieldFighter(e.Kind) || w.lichOwns(e) || h.Owner != 0 || h.RoomID != e.RoomID {
		return 0
	}
	assigned := 0
	for _, m := range w.Enemies {
		if m != e && !m.Dead && m.TargetID == h.ID && m.RoomID == e.RoomID && fieldFighter(m.Kind) && m.Position.Distance(e.Position) < 9 {
			assigned++
		}
	}
	score := -2.8 * float32(min(assigned, 2))
	if e.Kind == p.Ghoul {
		gap := float32(9)
		hasOther := false
		for _, other := range w.Players {
			if other != h && !other.Dead && other.RoomID == e.RoomID {
				hasOther = true
				gap = min(gap, other.Position.Distance(h.Position))
			}
		}
		if hasOther {
			score += min(4, max(0, gap-4)*.9)
		}
	}
	return score
}
