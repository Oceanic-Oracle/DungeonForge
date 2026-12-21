package simulation

import (
	"dungeonforge/internal/config"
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
				if first.immovable() || second.immovable() {
					correction *= 2
				}
				if !first.immovable() {
					first.Position = w.Dungeon.Move(first.Position, direction.Mul(-correction), first.Radius)
				}
				if !second.immovable() {
					second.Position = w.Dungeon.Move(second.Position, direction.Mul(correction), second.Radius)
				}
			}
		}
	}

	var targets []*Player
	for _, e := range enemies {
		if e.Kind != protocol.BoneRat || e.RootUntil > w.Time || e.State == "spring" || e.State == "pounce" {
			continue
		}
		if targets == nil {
			targets = w.targets()
		}
		for _, p := range targets {
			if p.Dead {
				continue
			}
			d := e.Position.Sub(p.Position)
			overlap := config.PlayerRadius + e.Radius - d.Length()
			if overlap <= 0 {
				continue
			}
			dir := d.Normalize()
			if dir == (protocol.Vec2{}) {
				dir.X = 1
			}
			best := e.Position
			for _, axis := range []protocol.Vec2{dir, dir.Perp(), dir.Perp().Mul(-1)} {
				next := w.Dungeon.Move(e.Position, axis.Mul(min(overlap, .21)), e.Radius)
				if next.Distance(p.Position) > best.Distance(p.Position) {
					best = next
				}
			}
			e.Aim = e.Aim.Add(best.Sub(e.Position))
			e.Position = best
		}
	}
}
