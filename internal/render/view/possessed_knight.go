package view

import (
	c "dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// A buffered client must not raise the guard, lunge or play the new death pose
// before its authoritative PhaseTick. Position is a separate, sampled channel.
func sampleKnight(old p.EnemyState, e *p.EnemyState, alpha float32, start, end uint64) {
	latest := *e
	now := float64(start) + float64(alpha)*float64(end-start)
	cut := latest.PhaseTick >= start && latest.PhaseTick <= end && old.PhaseTick != latest.PhaseTick
	if cut && now < float64(latest.PhaseTick) {
		*e = old
	}
	face := e.Aim.Sub(e.Position)
	weight := alpha
	if latest.Dead && !old.Dead && latest.PhaseTick > start && latest.PhaseTick <= end {
		weight = min(1, float32(now-float64(start))/float32(latest.PhaseTick-start))
	}
	pos := lerp(old.Position, latest.Position, weight)
	if latest.State == c.KnightRiposte && old.State == latest.State && old.PhaseTick == latest.PhaseTick {
		// Use the blade's body advance only when both received endpoints agree,
		// never extrapolate past a wall, root or displacement from other actors.
		disp := func(t float64) float32 {
			wind, n, _ := c.KnightTiming(c.KnightRiposte)
			return .18 * max(0, min(float32(n), float32(t-float64(latest.PhaseTick))-float32(wind)))
		}
		dir := face.Normalize()
		base := disp(float64(start))
		if old.Position.Add(dir.Mul(disp(float64(end))-base)).Distance(latest.Position) < .001 {
			pos = old.Position.Add(dir.Mul(disp(now) - base))
		}
	} else if latest.State == c.KnightAdvance && old.State == latest.State && !cut {
		face = lerp(old.Aim.Sub(old.Position), face, alpha).Normalize()
	}
	e.Position = pos
	e.Aim = pos.Add(face)
}
