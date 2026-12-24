package simulation

import (
	"sort"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// A kill before this tick's infection resolution can save a teammate.
// Keep the original application tick and cap remaining time at one full dose.
func (w *World) hordeKill(e *Enemy, source p.EntityID) {
	if w.wave.RoomID != e.RoomID || w.wave.Phase == "" || w.wave.Phase == p.WaveComplete || source == 0 {
		return
	}
	bonus, ok := config.DangerBase(e.Kind)
	if !ok {
		return
	}
	extend := func(h *Player) {
		t := &h.conditions[p.Infection]
		if !h.Dead && h.RoomID == e.RoomID && t.End != 0 && t.End >= w.Tick {
			t.End = min(w.Tick+h.infectionDuration, t.End+uint64(bonus)*p.TickRate)
		}
	}
	for _, h := range w.Players {
		extend(h)
	}
	for _, h := range w.saved {
		extend(h)
	}
}

// Only the final room transition cures infection.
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
