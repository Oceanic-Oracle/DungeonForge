package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func (w *World) updateCleric(cleric *Enemy, target *Player, dt float32) {
	ward := false
	if w.lich != nil {
		_, ward = w.lich.wardClerics[cleric]
	}
	healRange, healAmount, healCooldown, healTime := float32(12), float32(32), float32(5), float32(.8)
	if ward {
		healRange, healAmount, healCooldown, healTime = config.LichWardHealRange, config.LichWardHealAmount, config.LichWardHealCooldown, float32(config.LichWardHealTicks)/protocol.TickRate
	}
	if cleric.State == "heal" {
		if !ward && cleric.healStartHP-cleric.HP >= 10 {
			cleric.interrupt(w.Tick)
			return
		}
		ally := w.Enemies[cleric.HealTargetID]
		cleric.StateLeft -= dt
		cleric.Velocity = protocol.Vec2{}
		if ally == nil || ally.Dead || ward && (w.lich.Phase != 2 || ally != w.lich.boss) {
			cleric.State = "move"
			cleric.HealTargetID = 0
			cleric.HealCooldown = .5
			return
		}
		cleric.Aim = ally.Position
		if (!ward && cleric.StateLeft <= 0) || (ward && w.Tick >= cleric.PhaseTick+config.LichWardHealTicks) {
			if ally.Position.Distance(cleric.Position) <= healRange && w.Dungeon.LineClear(cleric.Position, ally.Position) && (!ward || cleric.HealCharges > 0 && ally.HP < ally.MaxHP) {
				ally.HP = min32(ally.MaxHP, ally.HP+healAmount)
				cleric.HealCharges--
			}
			cleric.HealCooldown = healCooldown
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
			cleric.StateLeft = healTime
			cleric.healStartHP = cleric.HP
			cleric.PhaseTick = w.Tick
			// A correctly timed interrupt must buy real time, not an instant retry.
			cleric.HealCooldown = healTime + healCooldown
			if ward {
				w.lich.wardClerics[cleric] = 0
			}
			cleric.HealTargetID = ally.ID
			cleric.Aim = ally.Position
			cleric.Velocity = protocol.Vec2{}
			return
		}
		// If a distant teleport carries the Lich beyond healing range,
		// the ward priest tries to rejoin instead of healing through walls.
		if ward && w.lich.Phase == 2 && !w.lich.boss.Dead && w.lich.boss.HP < w.lich.boss.MaxHP && w.lich.boss.Position.Distance(cleric.Position) > healRange-1 {
			cleric.Aim = w.lich.boss.Position
			dir := cleric.Aim.Sub(cleric.Position).Normalize()
			speed := config.Monsters[protocol.SkeletonCleric].Speed
			if cleric.SlowUntil > w.Time {
				speed *= .5
			}
			cleric.State = "move"
			cleric.Position = w.Dungeon.Move(cleric.Position, dir.Mul(speed*dt), cleric.Radius)
			cleric.Velocity = dir.Mul(speed)
			return
		}
	}
	distance := cleric.Position.Distance(target.Position)
	cleric.Aim = target.Position
	visible := w.Dungeon.LineClear(cleric.Position, target.Position)
	if distance < 14 && cleric.AttackCooldown <= 0 && visible {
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
	if !visible && w.Dungeon.IsMaze() {
		w.advanceMelee(cleric, target.Position.Sub(cleric.Position).Normalize(), speed, dt)
		return
	}
	cleric.Position = w.Dungeon.Move(cleric.Position, direction.Mul(speed*dt), cleric.Radius)
	cleric.Velocity = direction.Mul(speed)
}

func (w *World) clericHealTarget(cleric *Enemy) *Enemy {
	if w.lich != nil {
		if _, ward := w.lich.wardClerics[cleric]; ward {
			boss := w.lich.boss
			if w.lich.Phase == 2 && !boss.Dead && boss.HP < boss.MaxHP && boss.Position.Distance(cleric.Position) <= config.LichWardHealRange && w.Dungeon.LineClear(cleric.Position, boss.Position) {
				return boss
			}
			return nil
		}
	}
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
