package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
)

func (w *World) portalActive(id int) bool {
	return id > 0 && id < len(w.portalReady) && w.portalReady[id] != 0 && w.Tick >= w.portalReady[id]
}

func (w *World) portalAt(h *Player) int {
	if h.Dead || h.RoomID == "" || w.Victory || w.Defeat || w.incapacitated(h) || h.RootedUntil > w.Time {
		return 0
	}
	r := w.Dungeon.Room(h.RoomID)
	if r == nil || r.Role != d.RoleRest || !w.portalActive(r.Portal) || !r.Visited || r.State != d.RoomCleared || h.Position.Distance(w.Dungeon.PortalWall(r)) > config.InteractionRange || w.inCombat() || w.waitingForReward() {
		return 0
	}
	return r.Portal
}

// The first room visit starts the timer for the party. No client command
// can skip it, restart it or select an undiscovered destination.
func (w *World) usePortal(h *Player, choice int) error {
	from := w.portalAt(h)
	if from == 0 || choice == from || !w.portalActive(choice) {
		return fmt.Errorf("inactive portal")
	}
	var q *d.Room
	for _, r := range w.Dungeon.AllRooms() {
		if r.Portal == choice && r.Visited && r.State == d.RoomCleared && r.Role == d.RoleRest {
			q = r
			break
		}
	}
	if q == nil {
		return fmt.Errorf("portal unavailable")
	}
	h.portalTick = max(1, w.Tick)
	h.RoomID, h.Position, h.Velocity = q.ID, w.Dungeon.PortalPosition(q), p.Vec2{}
	h.Input.Move = p.Vec2{}
	h.AttackPending = false
	return nil
}
