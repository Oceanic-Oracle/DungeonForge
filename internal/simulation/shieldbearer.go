package simulation

import (
	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"math"
)

func shieldForward(e *Enemy) p.Vec2 { return e.Aim.Sub(e.Position).Normalize() }
func shieldRight(f p.Vec2) p.Vec2   { return p.Vec2{X: f.Y, Y: -f.X} }

func shieldCrossing(e *Enemy, start, end p.Vec2) (float32, bool) {
	if e.Dead || e.State != config.GuardRaised {
		return 0, false
	}
	f := shieldForward(e)
	travel := end.Sub(start)
	dir := travel.Normalize()
	denom := -dir.Dot(f)
	if denom < config.GuardCos {
		return 0, false
	} // parallel/backward shots never enter the board
	face := e.Position.Add(f.Mul(config.GuardFront)).Add(shieldRight(f).Mul(config.GuardOffset))
	entry := start.Sub(face).Dot(f) / denom
	if entry < 0 || entry > travel.Length() {
		return 0, false
	}
	side := start.Add(dir.Mul(entry)).Sub(face).Dot(shieldRight(f))
	return entry, side >= -config.GuardHalfWidth && side <= config.GuardHalfWidth
}
func (w *World) absorbGuard(e *Enemy, dmg float32, from p.Vec2, intercepted bool) float32 {
	if e.Kind != p.Shieldbearer || e.State != config.GuardRaised || dmg <= 0 || shieldForward(e).Dot(from.Normalize()) < config.GuardCos {
		return 0
	}
	stop := dmg * config.GuardAbsorb
	if intercepted {
		stop = dmg
	}
	e.guardWear += dmg
	if e.guardWear >= config.GuardCapacity {
		e.State, e.PhaseTick, e.Velocity = config.GuardBreak, w.Tick, p.Vec2{}
		e.guardOpenUntil, e.guardWasBroken = w.Tick+config.GuardBreakTicks, true
	}
	return stop
}
func rotateGuard(f, goal p.Vec2, limit float32) p.Vec2 {
	if goal == (p.Vec2{}) {
		return f
	}
	if f == (p.Vec2{}) {
		return goal
	}
	angle := float32(math.Atan2(float64(goal.Dot(f.Perp())), float64(goal.Dot(f))))
	return combat.Rotate(f, max(-limit, min(limit, angle))).Normalize()
}
func (w *World) guardWard(e *Enemy) *Enemy {
	var best *Enemy
	near := float32(12)
	for _, ally := range w.Enemies {
		if ally.Dead || ally.RoomID != e.RoomID || (ally.Kind != p.SkeletonArcher && ally.Kind != p.SkeletonCleric) {
			continue
		}
		d := ally.Position.Distance(e.Position)
		if (d < near || d == near && (best == nil || ally.ID < best.ID)) && w.Dungeon.LineClear(e.Position, ally.Position) {
			best, near = ally, d
		}
	}
	return best
}
func (w *World) updateShieldbearer(e *Enemy, hero *Player, dt float32) {
	e.Velocity = p.Vec2{}
	to := hero.Position.Sub(e.Position)
	f := shieldForward(e)
	if w.Tick < e.guardOpenUntil && e.State != config.GuardOpen && e.State != config.GuardBreak {
		e.State, e.PhaseTick = config.GuardOpen, e.guardOpenUntil-config.GuardOpenTicks
		if e.guardWasBroken {
			e.State, e.PhaseTick = config.GuardBreak, e.guardOpenUntil-config.GuardBreakTicks
		}
	}
	age := w.Tick - e.PhaseTick
	switch e.State {
	case config.GuardOpen, config.GuardBreak:
		span := uint64(config.GuardOpenTicks)
		if e.State == config.GuardBreak {
			span = config.GuardBreakTicks
		}
		if age < span {
			return
		}
		e.State, e.PhaseTick, e.guardWear = config.GuardRaised, w.Tick, 0
		age = 0
	case config.GuardBash:
		if age == config.GuardWindTicks+config.GuardDriveTicks-1 {
			face := e.Position.Add(f.Mul(config.GuardBashReach)).Add(shieldRight(f).Mul(config.GuardOffset))
			side := shieldRight(f).Mul(config.GuardHalfWidth)
			for _, h := range w.targets() {
				if !h.Dead && h.RoomID == e.RoomID && combat.SegmentCircle(face.Sub(side), face.Add(side), h.Position, config.PlayerRadius) && w.Dungeon.LineClear(e.Position, h.Position) {
					w.enemyHitAlong(e.ID, h, e.Damage, f)
				}
			}
		}
		if age >= config.GuardWindTicks+config.GuardDriveTicks {
			e.State, e.PhaseTick = config.GuardOpen, w.Tick
			e.guardOpenUntil, e.guardWasBroken = w.Tick+config.GuardOpenTicks, false
		}
		return
	case config.GuardRaised:
	default:
		e.State, e.PhaseTick = config.GuardRaised, w.Tick
		// Only an unsampled new spawn may initially orient straight toward its opponent.
		if e.StrikeDirection == (p.Vec2{}) {
			f = to.Normalize()
		}
		age = 0
	}
	f = rotateGuard(f, to.Normalize(), config.GuardTurn*dt)
	e.Aim = e.Position.Add(f)
	e.StrikeDirection = f
	if age >= config.GuardMaxHold {
		e.State, e.PhaseTick = config.GuardOpen, w.Tick
		e.guardOpenUntil, e.guardWasBroken = w.Tick+config.GuardOpenTicks, false
		return
	}
	if age >= 7 && to.Length() <= 1.46 && to.Normalize().Dot(f) >= .82 && w.Dungeon.LineClear(e.Position, hero.Position) {
		e.State, e.PhaseTick = config.GuardBash, w.Tick
		return
	}
	goal := hero.Position
	if ward := w.guardWard(e); ward != nil {
		lane := hero.Position.Sub(ward.Position)
		goal = ward.Position.Add(lane.Normalize().Mul(min(2.15, lane.Length()*.60)))
	}
	delta := goal.Sub(e.Position)
	if delta.Length() > .16 {
		speed := float32(config.Monsters[e.Kind].Speed)
		if e.SlowUntil > w.Time {
			speed *= .5
		}
		w.advanceMelee(e, delta.Normalize(), min(speed, delta.Length()/dt), dt)
	}
	e.Aim = e.Position.Add(f)
}
