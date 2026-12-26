package simulation

import (
	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"math"
)

func (w *World) updatePlayerAttack(player *Player, dt float32) {
	if !player.AttackPending || player.Dead {
		return
	}
	if player.Class == protocol.Guardian && !player.AttackHitDone {
		w.swordFootwork(player, dt)
	}
	player.AttackStateLeft -= dt
	releaseRemaining := player.AttackDuration * .4
	if player.Class != protocol.Guardian {
		releaseRemaining = player.AttackDuration * .5
	}
	if player.Class == protocol.Guardian {
		releaseRemaining += .000001 // Allow for rounding at exact tick boundaries.
	}
	if !player.AttackHitDone && player.AttackStateLeft <= releaseRemaining {
		player.AttackHitDone = true
		damage := player.AttackDamage
		if player.Upgrades.Basic("Common") {
			damage *= config.BasicDamage
		}
		if player.Class == protocol.Guardian {
			w.swing(player, damage)
		} else {
			w.releaseShot(player, damage)
		}
	}
	if player.AttackStateLeft <= 0 {
		player.AttackPending = false
	}
}

func (w *World) releaseShot(p *Player, damage float32) {
	aim := p.Aim.Normalize()
	if aim == (protocol.Vec2{}) {
		aim = p.AttackAim
	}
	origin, height := weaponMuzzle(p.Position, aim, p.Class)
	if !w.Dungeon.LineClear(p.Position, origin) {
		origin = p.Position
	}
	speed := config.Classes[p.Class].ProjectileSpeed
	shoot := func(kind protocol.ProjectileKind, dir protocol.Vec2, dmg float32) *Projectile {
		shot := w.spawnProjectile(kind, p.ID, false, origin, dir, speed, dmg, .18, 3)
		shot.Height = height
		return shot
	}
	primary := func(kind protocol.ProjectileKind, dmg float32) *Projectile {
		shot := shoot(kind, aim, dmg)
		shot.directBasic = true
		shot.tip = p.bonus(protocol.HunterTip)
		shot.feather, shot.fang = p.bonus(protocol.Feather), p.bonus(protocol.Fang)
		return shot
	}
	if p.Class == protocol.Cleric {
		primary(protocol.Bolt, damage).BasicBolt = true
		return
	}
	if p.Upgrades.Basic("Rare") {
		speed *= config.ArrowSpeed
	}
	mainDamage := damage
	if p.EmpoweredArrow {
		mainDamage *= config.DashArrowMultiplier
		p.EmpoweredArrow = false
	}
	primary(protocol.Arrow, mainDamage).Pierce = p.Upgrades.Basic("Epic")
	if p.Upgrades.Basic("Legendary") && advance(&p.BasicProgress.Legendary, config.FanEvery) {
		const angle = config.FanDegrees * math.Pi / 180
		for _, a := range []float32{-angle, angle} {
			shoot(protocol.Arrow, combat.Rotate(aim, a), damage*config.FanDamage)
		}
	}
}
