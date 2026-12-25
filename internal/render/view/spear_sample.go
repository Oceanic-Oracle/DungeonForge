package view

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"math"
)

func spearWindActive(state string) bool { _, n := config.SpearTiming(state); return n > 0 }

// A spearman's cue and tip belong to the same previous-to-latest buffered
// clock. Preserve the old stance until the exact attack start; the new
// locked direction cannot leak backwards into its preceding footstep.
func sampleSpearman(old p.EnemyState, e *p.EnemyState, alpha float32, start, end uint64) {
	latest := *e
	now := float64(start) + float64(alpha)*float64(end-start)
	oldAttack, newAttack := spearWindActive(old.State), spearWindActive(latest.State)
	positionEnd := float64(end)
	if latest.Dead && !old.Dead && latest.PhaseTick >= start && latest.PhaseTick <= end {
		positionEnd = float64(latest.PhaseTick)
		if now < positionEnd {
			e.State, e.PhaseTick, e.Dead, e.HP = old.State, old.PhaseTick, false, old.HP
		}
	}
	begin := float64(start)
	finish := positionEnd
	from, to := old.Position, latest.Position
	v0, v1 := old.Velocity, latest.Velocity
	if !oldAttack && newAttack && latest.PhaseTick >= start && latest.PhaseTick <= end {
		at := float64(latest.PhaseTick)
		if now < at {
			e.State, e.PhaseTick = old.State, old.PhaseTick
		}
		// With ordinary packet cadence the first windup packet has
		// zero committed advance. Settle the prior walking step at
		// Start and remain planted for the whole drawn-back cue.
		if config.SpearAdvance(latest.State, float32(float64(end)-at)) == 0 {
			finish = at
			v1 = p.Vec2{}
		}
	}
	if oldAttack && (!newAttack || latest.PhaseTick != old.PhaseTick) && latest.State == "recover" {
		wind, n := config.SpearTiming(old.State)
		stop := float64(old.PhaseTick) + float64(wind+n)
		if now < stop {
			e.State, e.PhaseTick = old.State, old.PhaseTick
		}
		// The close sweep stays planted until its recovery backstep.
		// A missed packet spanning that seam must not slide backwards
		// while its still-active blade is being rendered.
		if old.State == "sweep" && latest.Position.Distance(old.Position) > .0001 {
			begin = max(begin, stop+float64(config.SpearRecoveryLock))
			v0 = p.Vec2{}
		}
	}
	// Use the shared committed advance only when both actual server
	// endpoints agree. If rooted, clipped against a wall or otherwise
	// deflected, never predict the original intended position.
	state, phase := old.State, old.PhaseTick
	if newAttack && (!oldAttack || latest.PhaseTick == old.PhaseTick) {
		state, phase = latest.State, latest.PhaseTick
	}
	dir := old.Aim.Sub(old.Position).Normalize()
	if state == latest.State && phase == latest.PhaseTick {
		dir = latest.Aim.Sub(latest.Position).Normalize()
	}
	analytic := false
	if (state == "spear_lunge" || state == "thrust") && dir.Length() > .001 {
		a0, a1 := float32(float64(start)-float64(phase)), float32(positionEnd-float64(phase))
		x0, x1 := config.SpearAdvance(state, a0), config.SpearAdvance(state, a1)
		if from.Add(dir.Mul(x1-x0)).Distance(to) < .003 {
			at := float32(min(now, positionEnd) - float64(phase))
			x := config.SpearAdvance(state, at)
			e.Position = from.Add(dir.Mul(x - x0))
			const sample float32 = .002
			speed := (config.SpearAdvance(state, at+sample) - config.SpearAdvance(state, at-sample)) / (2 * sample) * p.TickRate
			e.Velocity = dir.Mul(max(0, speed))
			analytic = true
		}
	}
	if !analytic {
		f := float32(1)
		if finish > begin {
			f = float32(max(0, min(1, (now-begin)/(finish-begin))))
		} else if now < finish {
			f = 0
		}
		e.Position = lerp(from, to, f)
		e.Velocity = lerp(v0, v1, f)
		if now >= finish && (!newAttack || finish < float64(end)) {
			e.Velocity = v1
		}
	}
	if latest.Dead && !old.Dead && now >= positionEnd {
		e.Position, e.Velocity = latest.Position, p.Vec2{}
	}
	// Locked impact directions are never interpolated independently of
	// the attack clock. Moving/settling stances turn by shortest arc.
	fromDir, toDir := old.Aim.Sub(old.Position).Normalize(), latest.Aim.Sub(latest.Position).Normalize()
	if fromDir.Length() < .001 {
		fromDir = toDir
	}
	if toDir.Length() < .001 {
		toDir = fromDir
	}
	if spearWindActive(e.State) {
		locked := fromDir
		if newAttack && e.PhaseTick == latest.PhaseTick {
			locked = toDir
		}
		e.Aim = e.Position.Add(locked)
		return
	}
	if fromDir.Length() < .001 && toDir.Length() < .001 {
		return
	}
	turnStart, turnEnd := float64(start), float64(end)
	if newAttack && float64(latest.PhaseTick) < turnEnd {
		turnEnd = float64(latest.PhaseTick)
	}
	f := float64(alpha)
	if turnEnd > turnStart {
		f = max(0, min(1, (now-turnStart)/(turnEnd-turnStart)))
	}
	angle := math.Atan2(float64(fromDir.X), float64(fromDir.Y))
	angle += f * math.Remainder(math.Atan2(float64(toDir.X), float64(toDir.Y))-angle, 2*math.Pi)
	e.Aim = e.Position.Add(p.Vec2{X: float32(math.Sin(angle)), Y: float32(math.Cos(angle))})
}
