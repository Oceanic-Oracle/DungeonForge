package simulation

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// The first two phases open with a range check or a hook, respectively.
// In the last phase each pair ends in a fan and a punishable kneel.
func (w *World) windKing(target *Player) {
	k := w.king
	origin, dir := k.boss.Position, k.Direction
	action := k.pattern()[k.combo]
	if k.End-k.Start == config.KingIntro && origin.Distance(target.Position) <= config.KingSweepRadius {
		action = p.Sweep
	}
	duration := func(ticks uint64) uint64 { return config.KingWindup(k.Phase, ticks) }
	reach := func(f p.Vec2, d float32) float32 {
		return w.clipSegment(origin, origin.Add(f.Mul(d))).Distance(origin)
	}
	switch action {
	case p.Roar:
		k.set(action, w.Tick, config.KingRoarTicks)
	case p.Hook:
		k.Hooked = target.ID
		k.Length = reach(dir, config.KingHookRange)
		k.set(action, w.Tick, duration(config.KingHookTicks))
	case p.Brace:
		// Use the full body radius. A charge never slides around a corner.
		k.Length = 0
		for i := 1; i <= config.KingRushRange*10; i++ {
			d := float32(i) / 10
			if !w.Dungeon.CanOccupy(origin.Add(dir.Mul(d)), k.boss.Radius) {
				break
			}
			k.Length = d
		}
		k.set(action, w.Tick, duration(config.KingBraceTicks))
	case p.Sweep:
		k.set(action, w.Tick, duration(config.KingSweepTicks))
	case p.Shockwave:
		k.Length = reach(dir, 40)
		k.Flanks = nil
		for _, sign := range []float32{-1, 1} {
			f := dir.Mul(float32(math.Cos(config.KingFlankAngle))).Add(dir.Perp().Mul(sign * float32(math.Sin(config.KingFlankAngle))))
			k.Flanks = append(k.Flanks, p.KingWave{Origin: origin, Direction: f, Length: reach(f, 40)})
		}
		k.set(action, w.Tick, duration(config.KingWaveTicks))
	}
}

var kingPatterns = [3][][]p.KingAction{
	{{p.Shockwave}, {p.Hook, p.Sweep}, {p.Roar, p.Brace}},
	{{p.Hook, p.Sweep}, {p.Roar, p.Brace}, {p.Shockwave}},
	{{p.Roar, p.Brace, p.Shockwave}, {p.Hook, p.Sweep, p.Shockwave}},
}

func (k *kingFight) pattern() []p.KingAction {
	cycle := kingPatterns[k.Phase-1]
	return cycle[k.sequence%len(cycle)]
}

func (w *World) kingRecovery(miss bool) {
	k := w.king
	k.combo++
	if !miss && k.combo < len(k.pattern()) {
		k.set(p.Recover, w.Tick, config.KingComboGap)
		return
	}
	k.combo = 0
	// A close-range opening sweep precedes the first fan.
	if !(k.Phase == 1 && k.sequence == 0 && k.Action == p.Sweep) {
		k.sequence++
	}
	switch {
	case k.Phase == 3:
		k.set(p.Exposed, w.Tick, config.KingExposed)
	case miss:
		k.set(p.Recover, w.Tick, config.KingMiss)
	default:
		k.set(p.Recover, w.Tick, config.KingRecovery)
	}
}

func (w *World) chainedHero() *Player {
	k := w.king
	h := w.Players[k.Hooked]
	if h == nil {
		h = w.Ghosts[k.Hooked]
	}
	if h == nil || h.Dead || h.RoomID != k.boss.RoomID || h.InvulnerableUntil > w.Time || w.immune(h) || w.incapacitated(h) || !w.Dungeon.LineClear(k.boss.Position, h.Position) {
		return nil
	}
	return h
}

func (w *World) commitKing() {
	k := w.king
	switch k.Action {
	case p.Roar:
		for _, h := range w.sortedPlayers() {
			if h.RoomID == k.boss.RoomID && h.InvulnerableUntil <= w.Time {
				w.applyCondition(h, p.Stun, k.ID, config.KingStun)
			}
		}
		w.kingRecovery(false)
	case p.Hook:
		if h := w.chainedHero(); h != nil {
			delta := h.Position.Sub(k.boss.Position)
			along, side := delta.Dot(k.Direction), delta.Dot(k.Direction.Perp())
			if along >= 0 && along <= k.Length && side >= -config.KingHookHalf && side <= config.KingHookHalf {
				k.set(p.Pull, w.Tick, config.KingPullTicks)
				return
			}
		}
		w.kingRecovery(true)
	case p.Brace:
		k.set(p.Shoulder, w.Tick, uint64(math.Ceil(float64(k.Length/config.KingRushStep))))
	}
}

func (w *World) moveKingAttack() {
	k := w.king
	e := k.boss
	if k.Action == p.Pull {
		h := w.chainedHero()
		if h == nil {
			w.kingRecovery(true)
			return
		}
		delta := e.Position.Sub(h.Position)
		step := min(float32(config.KingPullStep), max(0, delta.Length()-config.KingStopRange))
		if step > 0 {
			move := delta.Normalize().Mul(step)
			next := w.Dungeon.Move(h.Position, move, config.PlayerRadius)
			if next.Distance(h.Position.Add(move)) > .001 {
				w.kingRecovery(true)
				return
			}
			h.Position = next
		}
		if step < config.KingPullStep || w.Tick >= k.End {
			w.kingRecovery(false)
		}
		return
	}
	step := min(float32(config.KingRushStep), k.Length)
	next := e.Position.Add(k.Direction.Mul(step))
	if !w.Dungeon.CanOccupy(next, e.Radius) {
		w.kingRecovery(true)
		return
	}
	e.Position = next
	e.Aim = next.Add(k.Direction)
	e.Velocity = k.Direction.Mul(step / config.FixedDelta)
	k.Length -= step
	hit := false
	for _, h := range w.targets() {
		if h.Dead || h.InvulnerableUntil > w.Time || h.Position.Distance(next) > config.KingRushHalf || !w.Dungeon.LineClear(next, h.Position) {
			continue
		}
		w.damagePlayerAlong(h, config.KingRushDamage, k.Direction)
		hit = true
	}
	if hit || k.Length <= 0 || w.Tick >= k.End {
		w.kingRecovery(!hit)
	}
}
