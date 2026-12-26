package simulation

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Place a visible, delayed snare along the current route. Never seal a
// doorway, spawn one under a stationary player, or scatter it through walls.
func (w *World) archerTrapLanding(e *Enemy, h *Player) (p.Vec2, bool) {
	lead := h.Velocity.Mul(config.ArcherTrapWindup + config.ArcherTrapArming)
	if lead.Length() < 1.6 {
		lead = h.Position.Sub(e.Position).Normalize().Perp().Mul(2)
		if uint64(e.ID)%2 == 1 {
			lead = lead.Mul(-1)
		}
	}
	if lead.Length() > 8.2 {
		lead = lead.Normalize().Mul(8.2)
	}
	for _, offset := range []p.Vec2{lead, lead.Mul(.72), lead.Perp().Mul(.72), lead.Perp().Mul(-.72)} {
		point := h.Position.Add(offset)
		if point.Distance(h.Position) > 1.1 && w.safeHostileTrap(e, point) {
			return point, true
		}
	}
	return p.Vec2{}, false
}
func (w *World) safeHostileTrap(e *Enemy, point p.Vec2) bool {
	room := w.Dungeon.Room(e.RoomID)
	if room == nil || !room.Bounds.Contains(point) || !w.Dungeon.CanOccupy(point, .66) || !w.Dungeon.LineClear(e.Position, point) || e.Position.Distance(point) < 1.5 {
		return false
	}
	for _, door := range w.Dungeon.RoomDoors(room) {
		if door.Near(point) || door.Near(point.Add(door.Inward.Mul(.8))) || door.Near(point.Sub(door.Inward.Mul(.8))) {
			return false
		}
	}
	for _, trap := range w.Traps {
		if trap.Hostile && trap.Position.Distance(point) < 2 {
			return false
		}
	}
	return true
}
