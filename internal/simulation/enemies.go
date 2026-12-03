package simulation

import (
	"dungeonforge/internal/ai"
	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

func (w *World) updateEnemies(dt float32) {
	for _, e := range w.Enemies {
		if e.Dead {
			continue
		}
		room := w.Dungeon.Room(e.RoomID)
		if room == nil || room.State != dungeon.RoomActive {
			continue
		}
		if e.AttackCooldown > 0 {
			e.AttackCooldown -= dt
		}
		if e.DodgeCooldown > 0 {
			e.DodgeCooldown -= dt
		}
		if e.StunCooldown > 0 {
			e.StunCooldown -= dt
		}
		if e.HealCooldown > 0 {
			e.HealCooldown -= dt
		}
		e.TargetCooldown -= dt
		if e.State == "stunned" {
			e.StateLeft -= dt
			e.Velocity = protocol.Vec2{}
			if e.StateLeft <= 0 {
				e.State = ""
			}
			continue
		}
		target := w.selectTarget(e)
		if target == nil {
			e.Velocity = protocol.Vec2{}
			continue
		}
		switch e.Kind {
		case protocol.SkeletonArcher:
			w.updateArcher(e, target, dt)
		case protocol.SkeletonCleric:
			w.updateCleric(e, target, dt)
		default:
			w.updateWarrior(e, target, dt)
		}
	}
}

func (w *World) selectTarget(e *Enemy) *Player {
	current := w.Players[e.TargetID]
	if e.TargetCooldown > 0 && current != nil && !current.Dead {
		return current
	}
	e.TargetCooldown = .55
	var selected *Player
	best := float32(-1000000)
	for _, p := range w.Players {
		if p.Dead {
			continue
		}
		distance := e.Position.Distance(p.Position)
		visible := w.Dungeon.LineClear(e.Position, p.Position)
		score := e.Threat[p.ID]*.08 - distance + (1-p.Resources.HP/p.Resources.MaxHP)*4
		if visible {
			score += 8
		} else {
			score -= 30
		}
		if score > best {
			best = score
			selected = p
		}
	}
	if selected != nil {
		e.TargetID = selected.ID
	}
	return selected
}

func (w *World) updateWarrior(e *Enemy, target *Player, dt float32) {
	speed := config.Monsters[e.Kind].Speed
	if e.Elite {
		speed *= 1.15
	}
	if e.SlowUntil > w.Time {
		speed *= .45
	}
	if e.AttackPending {
		if !e.AttackStuns {
			e.State = "attack"
		}
		e.StateLeft -= dt
		e.Velocity = protocol.Vec2{}
		if !e.AttackHitDone && e.StateLeft <= e.AttackDuration*.4 {
			e.AttackHitDone = true
			if !target.Dead && e.Position.Distance(target.Position) < 2.2 && w.Dungeon.LineClear(e.Position, target.Position) {
				w.damagePlayer(target, e.Damage)
				if e.AttackStuns {
					w.applyStunToPlayer(target, .75)
				}
			}
		}
		if e.StateLeft <= 0 {
			e.AttackPending = false
			e.AttackStuns = false
			e.State = "move"
		}
		return
	}
	distance := e.Position.Distance(target.Position)
	e.Aim = target.Position
	if distance < 1.75 && e.AttackCooldown <= 0 && w.Dungeon.LineClear(e.Position, target.Position) {
		e.AttackPending = true
		e.AttackHitDone = false
		e.AttackStuns = e.StunCooldown <= 0
		e.State = "attack"
		e.StateLeft = .65
		if e.AttackStuns {
			e.StunCooldown = 7
			e.State = "stun_attack"
			e.StateLeft = .85
		}
		e.AttackDuration = e.StateLeft
		e.AttackCooldown = 1.5
		e.Velocity = protocol.Vec2{}
		return
	}
	direction := w.warriorPackDirection(e, target)
	e.State = "move"
	e.Velocity = direction.Mul(speed)
	e.Position = w.Dungeon.Move(e.Position, e.Velocity.Mul(dt), e.Radius)
}

func (w *World) updateArcher(e *Enemy, target *Player, dt float32) {
	observation := ai.Observation{TargetID: target.ID, HasTarget: true, Visible: w.Dungeon.LineClear(e.Position, target.Position), Distance: e.Position.Distance(target.Position), SelfPosition: e.Position, TargetPosition: target.Position, TargetVelocity: target.Velocity, ActiveTraps: w.archerTrapCount(e.ID)}
	decision := e.Brain.Step(dt, observation)
	e.State = string(decision.State)
	e.Aim = decision.Aim
	if decision.Retreat {
		w.archerRetreat(e, target)
	}
	if decision.State == ai.PlaceTrap {
		e.Aim = e.Position
	}
	if decision.PlaceTrap {
		id := w.newID()
		w.Traps[id] = &Trap{ID: id, OwnerID: e.ID, Position: e.Position, Hostile: true, ArmTime: .8, Life: 20}
	}
	if decision.ThrowNet {
		direction := e.Aim.Sub(e.Position).Normalize()
		origin, height := weaponMuzzle(e.Position, direction, protocol.Ranger)
		projectile := w.spawnProjectile(protocol.Net, e.ID, true, origin, direction, 12, 0, .25, 2)
		projectile.Height = height
	}
	if decision.Fire {
		direction := e.Aim.Sub(e.Position).Normalize()
		errorAngle := (w.rng.Float32() - .5) * .11
		direction = combat.Rotate(direction, errorAngle)
		origin, height := weaponMuzzle(e.Position, direction, protocol.Ranger)
		if decision.Mode == ai.AimFan {
			for _, angle := range []float32{-.14, 0, .14} {
				projectile := w.spawnProjectile(protocol.Arrow, e.ID, true, origin, combat.Rotate(direction, angle), 15, e.Damage, .18, 3)
				projectile.Height = height
			}
		} else {
			projectile := w.spawnProjectile(protocol.Arrow, e.ID, true, origin, direction, 15, e.Damage, .18, 3)
			projectile.Height = height
		}
	}
	speed := config.Monsters[e.Kind].Speed
	if e.Elite {
		speed *= 1.05
	}
	if e.SlowUntil > w.Time {
		speed *= .45
	}
	if decision.State == ai.Shoot {
		speed *= .65
	}
	if decision.State != ai.Retreat && decision.State != ai.PlaceTrap && decision.State != ai.ThrowNet {
		if dodge := w.evadeDirection(e, dt); dodge != (protocol.Vec2{}) {
			decision.Move = dodge
			speed *= 1.3
			if decision.State != ai.Shoot {
				e.State = "dodge"
			}
		}
	}
	e.Velocity = decision.Move.Mul(speed)
	e.Position = w.Dungeon.Move(e.Position, e.Velocity.Mul(dt), e.Radius)
}

func (w *World) archerTrapCount(id protocol.EntityID) int {
	count := 0
	for _, t := range w.Traps {
		if t.Hostile && t.OwnerID == id {
			count++
		}
	}
	return count
}
