package simulation

import "dungeonforge/internal/protocol"

func (w *World) recordDash(id protocol.EntityID, from, to protocol.Vec2) {
	if from.Distance(to) < .1 {
		return
	}
	w.DashEffects = append(w.DashEffects, protocol.DashEffect{EntityID: id, From: from, To: to, StartTick: w.Tick})
}
func (w *World) updateDashEffects() {
	kept := w.DashEffects[:0]
	for _, effect := range w.DashEffects {
		if w.Tick-effect.StartTick <= 12 {
			kept = append(kept, effect)
		}
	}
	w.DashEffects = kept
}
