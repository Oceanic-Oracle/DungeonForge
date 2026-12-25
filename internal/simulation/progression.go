package simulation

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Progression evidence belongs to the actual persistent player object,
// never the temporary transport ID or the public generic Victory flag.
// A legitimate combat ability, dash or attack counts (including support
// classes), but mere joining, standing still, or rejected commands don't.
func (w *World) markCombatAction(h *Player, kind p.ActionKind) {
	if h == nil || h.Dead || h.Owner != 0 || h.Decoy || w.practice != nil || w.seed == p.TrainingSeed || !w.Dungeon.IsMaze() || w.Victory || w.Defeat || !w.participants[h] {
		return
	}
	room := w.Dungeon.Room(h.RoomID)
	if room == nil || room.State != dungeon.RoomActive {
		return
	}
	switch kind {
	case p.ActionAttack, p.ActionDash, p.ActionAbility:
		if w.runPlayed == nil {
			w.runPlayed = make(map[*Player]bool)
		}
		w.runPlayed[h] = true
	}
}

// A dead co-op hero who actually participated can earn completion with
// their party. A disconnected hero can recover their stamp by reconnecting
// if they played and were among the final encounter's participants; someone
// who left long before the final cannot join a finished world to gain it.
func (w *World) completeClassParticipants(room *dungeon.Room, finalParticipants map[*Player]bool) {
	if room == nil || room.Role != dungeon.RoleFinal || !w.Victory || w.Defeat || w.practice != nil || w.seed == p.TrainingSeed || !w.Dungeon.IsMaze() {
		return
	}
	if w.completedClasses == nil {
		w.completedClasses = make(map[*Player]bool)
	}
	award := func(h *Player, connected bool) {
		if h == nil || !w.runPlayed[h] || w.completedClasses[h] || h.Owner != 0 || h.Decoy {
			return
		}
		if _, err := p.ParseClass(string(h.Class)); err != nil {
			return
		}
		w.completedClasses[h] = true
		if connected {
			w.emit(p.Event{Kind: p.EventClassCompleted, RoomID: room.ID, PlayerID: h.ID, TargetID: h.ID, CompletedClass: h.Class})
		}
	}
	for _, h := range w.sortedPlayers() {
		award(h, true)
	}
	for _, h := range w.saved {
		if finalParticipants[h] {
			award(h, false)
		}
	}
}

// Only the current connection for the same player object can retrieve this
// evidence. Rejoining adopts the saved pointer; a new name/class does not.
func (w *World) CompletedClass(id p.EntityID) p.ClassID {
	if w.Victory && !w.Defeat {
		if h := w.Players[id]; h != nil && w.completedClasses[h] {
			return h.Class
		}
	}
	return ""
}

// HasClassCompletion lets the server preserve a just-finished private maze
// for the ordinary reconnect grace period, even if its last player loses
// their connection before receiving the reliable completion message.
func (w *World) HasClassCompletion() bool {
	return w.Victory && !w.Defeat && len(w.completedClasses) != 0
}
