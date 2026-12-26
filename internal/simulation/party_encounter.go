package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// LockExpeditionParty captures actual registered players when the host starts.
// A hero who left the lobby before launch is not a dungeon participant; a
// hero who disconnects or dies during the expedition still has their slot.
func (w *World) LockExpeditionParty() {
	if w.Dungeon.IsMaze() && w.expeditionParty == 0 && len(w.Players) > 0 {
		w.expeditionParty = min(p.MaxParty, len(w.Players))
	}
}

func (w *World) expeditionSize() int {
	if w.Dungeon.IsMaze() {
		if w.expeditionParty != 0 {
			return w.expeditionParty
		}
		return max(1, min(p.MaxParty, len(w.Players))) // pre-launch threshold preview
	}
	// The linear generator and practice fixtures keep their original rule.
	size := 0
	for _, h := range w.Players {
		if !h.Dead {
			size++
		}
	}
	return max(1, min(p.MaxParty, size))
}

// Usually the authored formation is already clear. In co-op a player can
// stand on a reserved wing slot on entry. Only move affected actors and keep
// the number, role and original side of the reinforcement whenever possible.
func (w *World) clearPartySpawn(room *dungeon.Room, s dungeon.Spawn) dungeon.Spawn {
	radius := config.Monsters[s.Kind].Radius
	clear := func(pos p.Vec2) bool {
		for _, h := range w.Players {
			if !h.Dead && pos.Distance(h.Position) < 2+radius {
				return false
			}
		}
		for _, e := range w.Enemies {
			if !e.Dead && e.RoomID == room.ID && pos.Distance(e.Position) < .35+radius+e.Radius {
				return false
			}
		}
		return true
	}
	if clear(s.Position) {
		return s
	}
	center := room.Bounds.Center()
	best := float32(1e9)
	bestPos := s.Position
	for y := -6; y <= 6; y += 2 {
		for x := -6; x <= 6; x += 2 {
			q := center.Add(p.Vec2{X: float32(x), Y: float32(y)})
			d := q.Distance(s.Position)
			if d < best && clear(q) && w.Dungeon.CanOccupy(q, radius) {
				best, bestPos = d, q
			}
		}
	}
	s.Position = bestPos
	return s
}
