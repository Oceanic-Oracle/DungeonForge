package simulation

import (
	"dungeonforge/internal/protocol"
	"math"
)

func (w *World) archerRetreat(enemy *Enemy, target *Player) protocol.Vec2 {
	old := enemy.Position
	away := old.Sub(target.Position).Normalize()
	if away == (protocol.Vec2{}) {
		away = protocol.Vec2{Y: 1}
	}
	tangent := away.Perp()
	directions := []protocol.Vec2{tangent, tangent.Mul(-1), tangent.Add(away.Mul(.3)).Normalize(), tangent.Mul(-1).Add(away.Mul(.3)).Normalize(), away}
	best := old
	bestScore := float32(-10000)
	for index, direction := range directions {
		candidate := w.Dungeon.Move(old, direction.Mul(5), enemy.Radius)
		moved := candidate.Distance(old)
		if moved < 1 {
			continue
		}
		score := w.openSpaceScore(candidate, enemy.Radius)*2 + moved*.4 + candidate.Distance(target.Position)*.25
		if index < 2 {
			score += 1
		}
		if score > bestScore {
			best = candidate
			bestScore = score
		}
	}
	enemy.Position = best
	w.recordDash(enemy.ID, old, best)
	return best.Sub(old).Normalize()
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
