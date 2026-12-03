package simulation

import (
	"dungeonforge/internal/protocol"
	"sort"
)

func (w *World) resolveEnemyCollisions() {
	enemies := make([]*Enemy, 0, len(w.Enemies))
	for _, enemy := range w.Enemies {
		if !enemy.Dead {
			enemies = append(enemies, enemy)
		}
	}
	sort.Slice(enemies, func(i, j int) bool { return enemies[i].ID < enemies[j].ID })
	for pass := 0; pass < 2; pass++ {
		for i := 0; i < len(enemies); i++ {
			for j := i + 1; j < len(enemies); j++ {
				first, second := enemies[i], enemies[j]
				offset := second.Position.Sub(first.Position)
				distance := offset.Length()
				minimum := first.Radius + second.Radius
				if distance >= minimum {
					continue
				}
				direction := offset.Normalize()
				if direction == (protocol.Vec2{}) {
					direction = protocol.Vec2{X: 1}
				}
				correction := (minimum-distance)/2 + .002
				first.Position = w.Dungeon.Move(first.Position, direction.Mul(-correction), first.Radius)
				second.Position = w.Dungeon.Move(second.Position, direction.Mul(correction), second.Radius)
			}
		}
	}
}
