package simulation

import "dungeonforge/internal/protocol"

func (w *World) recordHit(target protocol.EntityID, position protocol.Vec2, damage, absorbed float32, incoming protocol.Vec2) {
	if damage <= 0 && absorbed <= 0 {
		return
	}
	enemy := w.Enemies[target]
	low := enemy != nil && enemy.Kind == protocol.BoneRat
	w.HitEffects = append(w.HitEffects, protocol.HitEffect{
		ID: w.newID(), TargetID: target, Position: position, Tick: w.Tick, Low: low,
		Damage: damage, Heavy: damage >= 30, Absorbed: absorbed, Incoming: incoming.Normalize(),
	})
}
func (w *World) updateHitEffects() {
	kept := w.HitEffects[:0]
	for _, effect := range w.HitEffects {
		if w.Tick-effect.Tick <= 18 {
			kept = append(kept, effect)
		}
	}
	w.HitEffects = kept
}
