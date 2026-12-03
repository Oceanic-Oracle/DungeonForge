package simulation

import (
	"dungeonforge/internal/config"
)

func (w *World) updatePlayerMelee(player *Player, dt float32) {
	if !player.AttackPending {
		return
	}
	player.AttackStateLeft -= dt
	if !player.AttackHitDone && player.AttackStateLeft <= player.AttackDuration*.4 {
		player.AttackHitDone = true
		definition := config.Classes[player.Class]
		for _, enemy := range w.Enemies {
			if enemy.Dead {
				continue
			}
			offset := enemy.Position.Sub(player.Position)
			if offset.Length() <= definition.AttackRange+enemy.Radius && offset.Normalize().Dot(player.AttackAim) > .25 && w.Dungeon.LineClear(player.Position, enemy.Position) {
				w.damageEnemy(enemy, player.AttackDamage, player.ID)
			}
		}
	}
	if player.AttackStateLeft <= 0 {
		player.AttackPending = false
	}
}
