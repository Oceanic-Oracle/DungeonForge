package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func (w *World) updateCleric(cleric *Enemy, target *Player, dt float32) {
	if cleric.State == "heal" {
		ally := w.Enemies[cleric.HealTargetID]
		cleric.StateLeft -= dt
		cleric.Velocity = protocol.Vec2{}
		if ally == nil || ally.Dead {
			cleric.State = "move"
			cleric.HealTargetID = 0
			cleric.HealCooldown = .5
			return
		}
		cleric.Aim = ally.Position
		if cleric.StateLeft <= 0 {
			if ally.Position.Distance(cleric.Position) <= 12 && w.Dungeon.LineClear(cleric.Position, ally.Position) {
				ally.HP = min32(ally.MaxHP, ally.HP+32)
				cleric.HealCharges--
			}
			cleric.HealCooldown = 5
			cleric.HealTargetID = 0
			cleric.State = "move"
		}
		return
	}
	if cleric.State == "shoot" {
		cleric.StateLeft -= dt
		cleric.Velocity = protocol.Vec2{}
		if !cleric.AttackHitDone && cleric.StateLeft <= cleric.AttackDuration*.5 {
			cleric.AttackHitDone = true
			direction := cleric.Aim.Sub(cleric.Position).Normalize()
			origin, height := mageWeaponMuzzle(cleric.Position, direction)
			projectile := w.spawnProjectile(protocol.Bolt, cleric.ID, true, origin, direction, 12, w.attackDamage(cleric), .2, 3)
			projectile.Height = height
		}
		if cleric.StateLeft <= 0 {
			cleric.State = "move"
			cleric.AttackPending = false
		}
		return
	}
	if cleric.HealCooldown <= 0 && cleric.HealCharges > 0 {
		if ally := w.clericHealTarget(cleric); ally != nil {
			cleric.State = "heal"
			cleric.StateLeft = .8
			cleric.HealTargetID = ally.ID
			cleric.Aim = ally.Position
			cleric.Velocity = protocol.Vec2{}
			return
		}
	}
	distance := cleric.Position.Distance(target.Position)
	cleric.Aim = target.Position
	if distance < 14 && cleric.AttackCooldown <= 0 && w.Dungeon.LineClear(cleric.Position, target.Position) {
		cleric.State = "shoot"
		cleric.StateLeft = .65
		cleric.AttackDuration = .65
		cleric.AttackPending = true
		cleric.AttackHitDone = false
		cleric.AttackCooldown = 2.1
		cleric.Velocity = protocol.Vec2{}
		return
	}
	direction := protocol.Vec2{}
	if distance < 6 {
		direction = cleric.Position.Sub(target.Position).Normalize()
	} else if distance > 9 {
		direction = target.Position.Sub(cleric.Position).Normalize()
	} else {
		direction = target.Position.Sub(cleric.Position).Normalize().Perp().Mul(.6)
	}
	speed := config.Monsters[protocol.SkeletonCleric].Speed
	if cleric.Elite {
		speed *= 1.05
	}
	if cleric.SlowUntil > w.Time {
		speed *= .5
	}
	cleric.State = "move"
	cleric.Position = w.Dungeon.Move(cleric.Position, direction.Mul(speed*dt), cleric.Radius)
	cleric.Velocity = direction.Mul(speed)
}

func (w *World) clericHealTarget(cleric *Enemy) *Enemy {
	var selected *Enemy
	best := float32(.8)
	for _, ally := range w.Enemies {
		if ally.Dead || ally.RoomID != cleric.RoomID || ally.HP >= ally.MaxHP || ally.Position.Distance(cleric.Position) > 12 || !w.Dungeon.LineClear(cleric.Position, ally.Position) {
			continue
		}
		ratio := ally.HP / ally.MaxHP
		if ratio < best || ratio == best && selected != nil && ally.ID < selected.ID {
			selected = ally
			best = ratio
		}
	}
	return selected
}
