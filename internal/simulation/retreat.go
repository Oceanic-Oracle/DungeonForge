package simulation

import (
	"dungeonforge/internal/protocol"
	"math"
)

func (w *World) archerRetreat(enemy *Enemy, target *Player) protocol.Vec2 {
	old := enemy.Position
	best := w.escapeRoute(enemy, target)
	enemy.EscapeUntil = 0
	if best != old {
		enemy.Position = best
		w.recordDash(enemy.ID, old, best)
	}
	return best.Sub(old).Normalize()
}

// Sample walkable lines, including routes back towards the arena. Never
// select a point across an obstacle just because its endpoint is clear.
func (w *World) escapeRoute(e *Enemy, p *Player) protocol.Vec2 {
	best := e.Position
	bestScore := float32(-1000)
	away := e.Position.Sub(p.Position).Normalize()
	if away == (protocol.Vec2{}) {
		away = protocol.Vec2{Y: 1}
	}
	for i := 0; i < 20; i++ {
		sn, cs := math.Sincos(float64(i) * math.Pi / 10)
		dir := away.Mul(float32(cs)).Add(away.Perp().Mul(float32(sn)))
		end := e.Position
		for j := 1; j <= 20; j++ {
			next := e.Position.Add(dir.Mul(.25 * float32(j)))
			if !w.Dungeon.CanOccupy(next, e.Radius) {
				break
			}
			end = next
		}
		length := end.Distance(e.Position)
		if length < .75 {
			continue
		}
		near := e.Position.Add(dir.Mul(min(length, max(0, p.Position.Sub(e.Position).Dot(dir)))))
		score := length + end.Distance(p.Position)*.65 + w.openSpaceScore(end, e.Radius)*.32
		if near.Distance(p.Position) < 1.15 && dir.Dot(away) < 0 {
			score -= 10
		}
		for _, a := range w.Enemies {
			if a != e && !a.Dead && end.Distance(a.Position) < 1.4 {
				score -= 3
			}
		}
		if score > bestScore {
			best = end
			bestScore = score
		}
	}
	return best
}

func (w *World) archerEscape(e *Enemy, p *Player, wanted protocol.Vec2) (protocol.Vec2, bool) {
	if e.EscapeUntil > w.Time && e.EscapeGoal.Distance(e.Position) > .3 {
		return e.EscapeGoal.Sub(e.Position).Normalize(), true
	}
	if e.NextEscapeCheck <= w.Time {
		e.NextEscapeCheck = w.Time + .2
		ahead := e.Position.Add(wanted.Normalize().Mul(1.65))
		if !w.Dungeon.CanOccupy(ahead, e.Radius) || (p.Position.Distance(e.Position) < 6 && w.openSpaceScore(e.Position, e.Radius) < 18) {
			goal := w.escapeRoute(e, p)
			if goal != e.Position {
				e.EscapeGoal = goal
				e.EscapeUntil = w.Time + .95
				return goal.Sub(e.Position).Normalize(), true
			}
		}
	}
	return wanted, false
}

func (w *World) openSpaceScore(position protocol.Vec2, radius float32) float32 {
	score := float32(0)
	for i := 0; i < 8; i++ {
		angle := float64(i) * math.Pi / 4
		direction := protocol.Vec2{X: float32(math.Cos(angle)), Y: float32(math.Sin(angle))}
		for _, distance := range []float32{.4, .8, 1.2} {
			if w.Dungeon.CanOccupy(position.Add(direction.Mul(distance)), radius) {
				score += 1
			}
		}
	}
	return score
}
