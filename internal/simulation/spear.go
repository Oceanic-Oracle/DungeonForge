package simulation

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func (w *World) updateSpear(e *Enemy, h *Player, dt float32) {
	e.Velocity = p.Vec2{}
	wind, n := config.SpearTiming(e.State)
	age := int(w.Tick - e.PhaseTick)
	if n > 0 {
		if age < wind+n {
			if e.State == "spear_lunge" && age >= wind && e.RootUntil <= w.Time {
				e.Position = w.moveEnemy(e, e.StrikeDirection.Mul(1.2/float32(n)))
			}
			e.Aim = e.Position.Add(e.StrikeDirection)
			return
		}
		e.State = "recover"
		e.AttackCooldown = 1.35
		e.spearHit = nil
	}
	delta := h.Position.Sub(e.Position)
	dir, d := delta.Normalize(), delta.Length()
	if e.AttackCooldown > .9 {
		return
	}
	e.Aim = h.Position
	var mate *Enemy
	for _, m := range w.Enemies {
		if m != e && !m.Dead && m.Kind == p.Spearman && m.RoomID == e.RoomID && (mate == nil || m.ID < mate.ID) {
			mate = m
		}
	}
	busy := false
	move := dir
	if d < 2.6 {
		move = p.Vec2{}
	}
	if mate != nil {
		_, active := config.SpearTiming(mate.State)
		busy = active > 0 || mate.AttackCooldown > 1.15
		gap := e.Position.Sub(mate.Position)
		if busy && d < 4 {
			move = p.Vec2{}
		}
		if gap.Length() < 2.1 {
			move = gap.Normalize()
			if gap.Length() == 0 {
				move = dir.Perp()
				if e.ID < mate.ID {
					move = move.Mul(-1)
				}
			}
		}
	}
	if !busy && e.AttackCooldown <= 0 && d <= 3.7 && w.Dungeon.LineClear(e.Position, h.Position) {
		switch {
		case d < 1.5:
			e.State = "sweep"
		case h.Velocity.Dot(dir) < -1 && d+h.Velocity.Dot(dir)*5*dt >= 2:
			e.State = "brace"
		case d <= 2.5:
			e.State = "thrust"
		default:
			e.State = "spear_lunge"
		}
		e.PhaseTick = w.Tick
		e.StrikeDirection = dir
		e.spearHit = make(map[*Player]bool)
		return
	}
	speed := float32(config.Monsters[e.Kind].Speed)
	if e.SlowUntil > w.Time {
		speed *= .5
	}
	e.Velocity = move.Mul(speed)
	e.Position = w.moveEnemy(e, e.Velocity.Mul(dt))
}
func (w *World) resolveSpears() {
	for _, e := range w.Enemies {
		if e.Kind != p.Spearman || e.Dead || e.spearHit == nil {
			continue
		}
		wind, n := config.SpearTiming(e.State)
		age := int(w.Tick - e.PhaseTick)
		if n > 0 {
			e.Aim = e.Position.Add(e.StrikeDirection)
		}
		if n == 0 || age < wind || age >= wind+n {
			continue
		}
		tip := config.SpearTip(e.State, e.StrikeDirection, float32(age))
		axis := tip.Normalize()
		for _, h := range w.targets() {
			if h.Dead || e.spearHit[h] {
				continue
			}
			delta := h.Position.Sub(e.Position)
			along := delta.Dot(axis)
			if along <= 0 || along > tip.Length()+.001 || absSpear(delta.Dot(axis.Perp())) > config.SpearWidth || !w.Dungeon.LineClear(e.Position, h.Position) {
				continue
			}
			if e.State == "brace" && (along < 2 || h.Velocity.Dot(axis) >= 0) {
				continue
			}
			// Consume a dodged crossing too, even if immunity expires on the next tick.
			e.spearHit[h] = true
			if h.InvulnerableUntil <= w.Time {
				w.enemyHit(e.ID, h, e.Damage)
			}
		}
	}
}
func absSpear(x float32) float32 { return max(x, -x) }
