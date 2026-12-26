package render

import "dungeonforge/internal/protocol"

// A heavy sword blow is read from the actor himself, not a lane painted on
// the floor. Use the same replicated start tick for its windup, contact and
// follow-through in both renderers, including the first late snapshot.
func warriorSwingProgress(e protocol.EnemyState, tick float64) (float32, bool) {
	if e.Kind != protocol.SkeletonWarrior || e.Dead || e.PhaseTick == 0 {
		return 0, false
	}
	switch e.State {
	case "lunge", "stun_attack", "attack":
		return max(0, min(1, float32(tick-float64(e.PhaseTick))/(protocol.TickRate*enemyActionDuration(e)))), true
	}
	return 0, false
}
