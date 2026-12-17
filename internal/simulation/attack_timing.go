package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func (w *World) updatePlayerAttack(player *Player, dt float32) {
	if !player.AttackPending {
		return
	}
	player.AttackStateLeft -= dt
	releaseRemaining := player.AttackDuration * .4
	if player.Class != protocol.Guardian {
		releaseRemaining = player.AttackDuration * .5
	}
	if !player.AttackHitDone && player.AttackStateLeft <= releaseRemaining {
		player.AttackHitDone = true
		definition := config.Classes[player.Class]
		if player.Class == protocol.Guardian {
			for _, enemy := range w.Enemies {
				if enemy.Dead {
					continue
				}
				offset := enemy.Position.Sub(player.Position)
				if offset.Length() <= player.AttackRange+enemy.Radius && offset.Normalize().Dot(player.AttackAim) > .25 && w.Dungeon.LineClear(player.Position, enemy.Position) {
					w.damageEnemy(enemy, player.AttackDamage, player.ID)
				}
			}
		} else {
			kind := protocol.Arrow
			if player.Class == protocol.Cleric {
				kind = protocol.Bolt
			}
			aim := player.Aim.Normalize()
			if aim == (protocol.Vec2{}) {
				aim = player.AttackAim
			}
			origin, height := weaponMuzzle(player.Position, aim, player.Class)
			if player.Class == protocol.Ranger && !w.Dungeon.LineClear(player.Position, origin) {
				origin = player.Position
			}
			damage := player.AttackDamage
			if player.Class == protocol.Ranger && player.EmpoweredArrow {
				damage *= config.DashArrowMultiplier
				player.EmpoweredArrow = false
			}
			projectile := w.spawnProjectile(kind, player.ID, false, origin, aim, definition.ProjectileSpeed, damage, .18, 3)
			projectile.Height = height
		}
	}
	if player.AttackStateLeft <= 0 {
		player.AttackPending = false
	}
}
