package simulation

import (
	"fmt"

	"dungeonforge/internal/classes"
	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func (w *World) ApplyAction(id protocol.EntityID, action protocol.Action) error {
	p, ok := w.Players[id]
	if !ok {
		return fmt.Errorf("unknown player")
	}
	if action.Sequence <= p.LastActionSequence {
		return fmt.Errorf("stale action")
	}
	p.LastActionSequence = action.Sequence
	if action.Kind != protocol.ActionUpgrade && p.Dead {
		return fmt.Errorf("dead players cannot act")
	}
	if action.Kind != protocol.ActionUpgrade && p.StunnedUntil > w.Time {
		return fmt.Errorf("you are stunned")
	}
	var err error
	switch action.Kind {
	case protocol.ActionAttack:
		err = w.attack(p)
	case protocol.ActionDash:
		err = w.dash(p)
	case protocol.ActionAbility:
		err = w.useAbility(p, action.Slot)
	case protocol.ActionFountain:
		err = w.ActivateFountain(id)
	case protocol.ActionUpgrade:
		err = w.ChooseUpgrade(id, action.Choice)
	default:
		err = fmt.Errorf("unknown action %q", action.Kind)
	}
	if err != nil {
		w.reject(id, err)
	}
	return err
}

func (w *World) attack(p *Player) error {
	if p.AttackCooldown > 0 {
		return fmt.Errorf("basic attack is on cooldown")
	}
	definition := config.Classes[p.Class]
	direction := p.Aim.Normalize()
	if direction == (protocol.Vec2{}) {
		direction = protocol.Vec2{Y: 1}
	}
	damage := definition.AttackDamage
	if p.DamageBuffUntil > w.Time {
		damage *= 1.2
	}
	p.AttackCooldown = definition.AttackCooldown
	if p.Class == protocol.Guardian {
		p.AttackPending = true
		p.AttackHitDone = false
		p.AttackDuration = .6
		p.AttackStateLeft = .6
		p.AttackDamage = damage
		p.AttackAim = direction
		return nil
	}
	kind := protocol.Arrow
	if p.Class == protocol.Cleric {
		kind = protocol.Bolt
	}
	origin, height := weaponMuzzle(p.Position, direction, p.Class)
	projectile := w.spawnProjectile(kind, p.ID, false, origin, direction, definition.ProjectileSpeed, damage, .18, 3)
	projectile.Height = height
	return nil
}

func (w *World) dash(p *Player) error {
	if p.DashCooldown > 0 {
		return fmt.Errorf("dash is on cooldown")
	}
	if p.SlowUntil > w.Time || p.RootedUntil > w.Time || p.StunnedUntil > w.Time {
		return fmt.Errorf("cannot dash while slowed, rooted or stunned")
	}
	if p.Resources.Mana < config.DashManaCost {
		return fmt.Errorf("not enough mana for dash")
	}
	direction := p.Input.Move.Normalize()
	if direction == (protocol.Vec2{}) {
		direction = p.Aim.Normalize()
	}
	if direction == (protocol.Vec2{}) {
		direction = protocol.Vec2{Y: 1}
	}
	oldPosition := p.Position
	p.Position = w.Dungeon.Move(p.Position, direction.Mul(config.DashDistance), config.PlayerRadius)
	w.recordDash(p.ID, oldPosition, p.Position)
	p.RoomID = w.Dungeon.FindRoom(p.Position)
	p.Resources.Mana -= config.DashManaCost
	p.DashCooldown = config.DashCooldown
	p.InvulnerableUntil = w.Time + config.DashInvulnerability
	return nil
}

func (w *World) useAbility(p *Player, slot protocol.AbilitySlot) error {
	ability, err := classes.Ability(p.Class, slot)
	if err != nil {
		return err
	}
	if slot == protocol.SlotR && !p.RUnlocked {
		return fmt.Errorf("R is locked; choose the third fountain upgrade")
	}
	if p.Cooldowns[slot] > 0 {
		return fmt.Errorf("%s is on cooldown", slot)
	}
	if p.Resources.Mana < ability.Mana {
		return fmt.Errorf("not enough mana")
	}
	if p.Resources.Ordinary < ability.Ordinary {
		return fmt.Errorf("not enough ordinary cells")
	}
	if p.Resources.Heavy < ability.Heavy {
		return fmt.Errorf("not enough heavy cells")
	}
	if p.Class == protocol.Cleric && slot == protocol.SlotQ {
		if w.healTarget(p) == nil {
			return fmt.Errorf("no injured ally in range")
		}
	}
	p.Resources.Mana -= ability.Mana
	p.Resources.Ordinary -= ability.Ordinary
	p.Resources.Heavy -= ability.Heavy
	p.Cooldowns[slot] = ability.Cooldown
	power := float32(1 + .25*float32(p.RPower))
	switch p.Class {
	case protocol.Guardian:
		w.guardianAbility(p, slot, power)
	case protocol.Ranger:
		w.rangerAbility(p, slot, power)
	case protocol.Cleric:
		w.clericAbility(p, slot, power)
	}
	return nil
}

func (w *World) guardianAbility(p *Player, slot protocol.AbilitySlot, power float32) {
	direction := p.Aim.Normalize()
	_ = direction
	switch slot {
	case protocol.SlotQ:
		for _, ally := range w.Players {
			if !ally.Dead && ally.Position.Distance(p.Position) <= 4 {
				ally.ShieldUntil = w.Time + 4*power
			}
		}
	case protocol.SlotE:
		for _, e := range w.Enemies {
			if !e.Dead && e.Position.Distance(p.Position) <= 5 && w.Dungeon.LineClear(p.Position, e.Position) {
				e.State = "stunned"
				e.StateLeft = 1.3
				e.Velocity = protocol.Vec2{}
				e.Threat[p.ID] += 500
			}
		}
	case protocol.SlotR:
		for _, ally := range w.Players {
			if !ally.Dead && ally.Position.Distance(p.Position) <= 7 {
				ally.ShieldUntil = w.Time + 6*power
			}
		}
	}
}

func (w *World) rangerAbility(p *Player, slot protocol.AbilitySlot, power float32) {
	direction := p.Aim.Normalize()
	if direction == (protocol.Vec2{}) {
		direction = protocol.Vec2{Y: 1}
	}
	origin, height := weaponMuzzle(p.Position, direction, protocol.Ranger)
	switch slot {
	case protocol.SlotQ:
		projectile := w.spawnProjectile(protocol.PowerArrow, p.ID, false, origin, direction, 22, 55*power, .24, 3)
		projectile.Height = height
	case protocol.SlotE:
		w.Traps[w.newID()] = &Trap{ID: w.nextID, OwnerID: p.ID, Position: p.Position, Hostile: false, ArmTime: .7, Life: 25}
	case protocol.SlotR:
		for i := -3; i <= 3; i++ {
			projectile := w.spawnProjectile(protocol.Arrow, p.ID, false, origin, combat.Rotate(direction, float32(i)*.12), 20, 20*power, .18, 3)
			projectile.Height = height
		}
	}
}

func (w *World) clericAbility(p *Player, slot protocol.AbilitySlot, power float32) {
	switch slot {
	case protocol.SlotQ:
		target := w.healTarget(p)
		if target != nil {
			target.Resources.HP = min32(target.Resources.MaxHP, target.Resources.HP+45)
		}
	case protocol.SlotE:
		for _, ally := range w.Players {
			if !ally.Dead && ally.Position.Distance(p.Position) <= 6 {
				ally.SlowUntil = 0
				ally.RootedUntil = 0
				ally.StunnedUntil = 0
				ally.ControlImmuneUntil = w.Time + 2
				ally.DamageBuffUntil = w.Time + 4
			}
		}
	case protocol.SlotR:
		for _, ally := range w.Players {
			if !ally.Dead && ally.Position.Distance(p.Position) <= 7 {
				ally.ShieldUntil = w.Time + 5*power
				ally.SlowUntil = 0
				ally.RootedUntil = 0
				ally.StunnedUntil = 0
				ally.ControlImmuneUntil = w.Time + 2
			}
		}
	}
}

func (w *World) healTarget(p *Player) *Player {
	var target *Player
	for _, ally := range w.Players {
		if ally.Dead || ally.Resources.HP >= ally.Resources.MaxHP || ally.Position.Distance(p.Position) > 9 {
			continue
		}
		if target == nil || ally.Resources.HP/ally.Resources.MaxHP < target.Resources.HP/target.Resources.MaxHP {
			target = ally
		}
	}
	return target
}
