package simulation

import (
	"dungeonforge/internal/combat"
	c "dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// This state is advanced by clock, never by polling an incoming attack.
// Choosing guard is independent of queued input; the facing is planted.
func (w *World) updateKnight(e *Enemy, h *Player, dt float32) {
	e.Velocity = p.Vec2{}
	age := int(w.Tick - e.PhaseTick)
	dir := e.StrikeDirection
	start := func(state string, d p.Vec2) {
		e.State = state
		e.PhaseTick = w.Tick
		e.StrikeDirection = d
		e.Aim = e.Position.Add(d)
		clear(e.knightHits)
	}
	switch e.State {
	case c.KnightGuard:
		e.Aim = e.Position.Add(dir)
		if age >= c.KnightParryEnd {
			start(c.KnightMiss, dir)
		}
		return
	case c.KnightOpen, c.KnightMiss:
		if age < 9 && e.RootUntil <= w.Time {
			w.spearStep(e, dir.Mul(-.95*dt), dt)
		}
		e.Aim = e.Position.Add(dir)
		if age < c.KnightOpenTicks {
			return
		}
	case c.KnightFirst, c.KnightSecond, c.KnightRiposte:
		wind, active, end := c.KnightTiming(e.State)
		old := e.Position
		if e.State == c.KnightRiposte && age > wind && age <= wind+active && e.RootUntil <= w.Time {
			w.spearStep(e, dir.Mul(.18), dt)
		}
		e.Aim = e.Position.Add(dir)
		if age > wind && age <= wind+active {
			w.knightCut(e, old, age)
		}
		if age >= end {
			next := c.KnightOpen
			if e.State == c.KnightFirst {
				next = c.KnightSecond
			}
			start(next, dir)
		}
		return
	}
	if h == nil {
		return
	}
	off := h.Position.Sub(e.Position)
	toward := off.Normalize()
	if toward == (p.Vec2{}) {
		toward = p.Vec2{Y: 1}
	}
	e.Aim = e.Position.Add(toward)
	visible := w.Dungeon.LineClear(e.Position, h.Position)
	if off.Length() < 4.25 && visible && w.Tick >= e.knightNextGuard {
		e.knightNextGuard = w.Tick + c.KnightGuardCooldown
		start(c.KnightGuard, toward)
		return
	}
	if off.Length() < 2.12 && visible {
		start(c.KnightFirst, toward)
		return
	}
	speed := c.Monsters[e.Kind].Speed
	if e.SlowUntil > w.Time {
		speed *= .5
	}
	e.State = c.KnightAdvance
	w.spearNavigate(e, toward, toward, speed*dt, dt)
	e.Aim = e.Position.Add(toward)
}
func (w *World) knightCut(e *Enemy, old p.Vec2, age int) {
	if e.knightHits == nil {
		e.knightHits = make(map[*Player]bool)
	}
	for _, h := range w.targets() {
		if h.RoomID != e.RoomID || h.Dead || e.knightHits[h] || !w.Dungeon.LineClear(e.Position, h.Position) {
			continue
		}
		// Sweep the exact sharpened segment, not a circle or a ray through the wielder.
		// Three subdivisions keep the outer bevel within .02m even in the middle of a fast cut.
		for i := 0; i <= 3; i++ {
			f := float32(i) / 3
			pos := old.Add(e.Position.Sub(old).Mul(f))
			blade := c.KnightSword(e.State, float32(age-1)+f)
			a, b := blade.Ground(pos, e.StrikeDirection, c.KnightBladeBase), blade.Ground(pos, e.StrikeDirection, c.KnightBladeTip)
			if !combat.SegmentCircle(a, b, h.Position, .48+.065) {
				continue
			}
			e.knightHits[h] = true
			damage := e.Damage
			if e.State == c.KnightSecond {
				damage *= .85
			}
			w.enemyHitAlong(e.ID, h, damage, h.Position.Sub(pos))
			if e.Dead {
				return
			} // a real Guardian ward may kill its attacker synchronously
			break
		}
	}
}

// towardsSource is the reverse trajectory at this contact, not the current
// position of an archer who may already have rolled behind the target.
// No reflection, proc or immediate damage call: a Guardian counter cannot recurse.
func (w *World) knightParry(e *Enemy, towardsSource p.Vec2, damage float32) bool {
	if damage <= 0 || !e.knightWindow(w.Tick) {
		return false
	}
	d := towardsSource.Normalize()
	if d.Dot(e.StrikeDirection) < .60 {
		return false
	}
	e.State = c.KnightRiposte
	e.PhaseTick = w.Tick
	e.StrikeDirection = d
	e.Aim = e.Position.Add(d)
	clear(e.knightHits)
	w.recordHit(e.ID, e.Position, 0, damage, p.Vec2{})
	return true
}

// A short, fixed half-open interval, including hits resolved before this tick's AI update.
func (e *Enemy) knightWindow(tick uint64) bool {
	return e.Kind == p.PossessedKnight && !e.Dead && e.State == c.KnightGuard && tick >= e.PhaseTick+c.KnightParryStart && tick < e.PhaseTick+c.KnightParryEnd
}
