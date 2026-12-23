package simulation

import (
	"sort"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Only the final room transition cures infection. Wave pauses and warnings
// are still combat, even if a future horde has no enemies on the floor.
func (w *World) cureInfections(room p.RoomID) {
	cure := func(h *Player) {
		if h.RoomID == room {
			w.removeCondition(h, p.Infection)
		}
	}
	for _, h := range w.Players {
		cure(h)
	}
	for _, h := range w.saved {
		cure(h)
	}
}

func (w *World) resolveInfections() {
	var due []*Player
	collect := func(h *Player) {
		if end := h.conditions[p.Infection].End; end != 0 && end <= w.Tick {
			due = append(due, h)
		}
	}
	for _, h := range w.Players {
		collect(h)
	}
	for _, h := range w.saved {
		collect(h)
	}
	if len(due) == 0 {
		return
	}
	sort.Slice(due, func(i, j int) bool { return due[i].ID < due[j].ID })
	for _, h := range due {
		w.removeCondition(h, p.Infection)
		room := w.Dungeon.Room(h.RoomID)
		// The effects preview in the training hub has no encounter.
		if h.Dead || room == nil || room.State != dungeon.RoomActive {
			continue
		}
		w.playerDeath(h)
		z := w.spawnEnemy(room, dungeon.Spawn{Kind: p.Zombie, Position: h.Position})
		z.former = h
		z.Aim = h.Position.Add(h.Aim)
		z.AttackCooldown = .5
	}
	w.checkGroupWipe()
}

func (w *World) hasZombie(h *Player) bool {
	for _, e := range w.Enemies {
		if !e.Dead && e.former == h {
			return true
		}
	}
	return false
}
