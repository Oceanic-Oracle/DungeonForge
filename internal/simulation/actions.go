package simulation

import (
	"fmt"

	"dungeonforge/internal/classes"
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func (w *World) ApplyAction(id protocol.EntityID, action protocol.Action) error {
	p, ok := w.Players[id]
	if !ok {
		return fmt.Errorf("unknown player")
	}
	if w.practice != nil && action.Epoch != w.practice.Epoch {
		return fmt.Errorf("stale training action")
	}
	if action.Sequence <= p.LastActionSequence {
		return fmt.Errorf("stale action")
	}
	p.LastActionSequence = action.Sequence
	if action.Kind == protocol.ActionTraining {
		return w.trainingAction(p, action)
	}
	// Rearranging bindings does not cast a skill or change its cooldown.
	if action.Kind == protocol.ActionSwapSkills {
		from, to := action.Slot, action.TargetSlot
		if !validSlot(from) || !validSlot(to) || from == to || p.Skills[from] == "" {
			return fmt.Errorf("invalid skill swap")
		}
		p.Skills[from], p.Skills[to] = p.Skills[to], p.Skills[from]
		if p.Skills[from] == "" {
			delete(p.Skills, from)
		}
		return nil
	}
	var err error
	if w.Defeat || w.Victory || p.Dead {
		err = fmt.Errorf("dead players cannot act")
	} else if p.conditions.Active(protocol.Fear, w.Tick) {
		err = fmt.Errorf("you are afraid")
	} else if p.StunnedUntil > w.Time {
		err = fmt.Errorf("you are stunned")
	}
	if err != nil {
		if action.Kind == protocol.ActionClaim || action.Kind == protocol.ActionEquip || action.Kind == protocol.ActionImproveRelic || action.Kind == protocol.ActionDismantleRelic {
			w.reject(id, err)
		}
		return err
	}
	switch action.Kind {
	case protocol.ActionOpenCrypt:
		if !w.canOpenCrypt(p) {
			return fmt.Errorf("crypt gate unavailable")
		}
		w.Dungeon.UnlockCrypt()
	case protocol.ActionPortal:
		err = w.usePortal(p, action.Choice)
	case protocol.ActionInspect:
		err = w.awakenMimic(p, false)
	case protocol.ActionAwaken:
		err = w.awaken(p, action.Awakening)
	case protocol.ActionClaim:
		err = w.claim(p, action)
	case protocol.ActionDismantleRelic:
		err = w.dismantleRelic(p, action)
	case protocol.ActionImproveRelic:
		if w.inCombat() || action.RelicRevision != p.Relics.Revision || !improveRelic(&p.Relics, action.Relic, config.RelicUpgradeCost) {
			err = fmt.Errorf("invalid relic upgrade")
		} else {
			p.Relics.LastTick = w.Tick
		}
	case protocol.ActionEquip:
		err = w.equip(p, action)
	case protocol.ActionAttack:
		err = w.attack(p)
	case protocol.ActionDash:
		err = w.dash(p)
	case protocol.ActionAbility:
		err = w.cast(p, action)
	case protocol.ActionFountain:
		err = w.ActivateFountain(id)
	case protocol.ActionDeal:
		err = w.chooseDeal(p, action)
	case protocol.ActionUpgrade:
		err = w.ChooseUpgrade(id, action)
	default:
		err = fmt.Errorf("unknown action %q", action.Kind)
	}
	if err != nil {
		w.reject(id, err)
	} else {
		w.markCombatAction(p, action.Kind)
	}
	return err
}

func (w *World) attack(p *Player) error {
	if w.incapacitated(p) {
		return fmt.Errorf("cannot attack")
	}
	if p.AttackCooldown > 0 {
		return fmt.Errorf("basic attack is on cooldown")
	}
	definition := config.Classes[p.Class]
	if w.campaignProgression && w.expeditionSize() == 1 {
		definition = config.SoloClass(p.Class)
	}
	direction := p.Aim.Normalize()
	if p.Class == protocol.Guardian && p.Input.Sequence > 0 && p.InputAge <= config.InputTimeout && p.Input.Aim != (protocol.Vec2{}) {
		direction = p.Input.Aim.Normalize()
	}
	if direction == (protocol.Vec2{}) {
		direction = protocol.Vec2{Y: 1}
	}
	damage := definition.AttackDamage
	p.AttackRange = definition.AttackRange
	if p.AvatarUntil > w.Time {
		p.AttackRange *= 1 + config.AvatarReachBonus
		damage *= 1.5
	}
	p.AttackCooldown = definition.AttackCooldown
	p.AttackPending = true
	p.AttackHitDone = false
	p.AttackDuration = definition.AttackCooldown
	if p.Class == protocol.Guardian {
		if w.Tick > p.swordDeadline {
			p.swordStep = 0
		}
		p.swordStep = p.swordStep%3 + 1
		step := config.SwordChain[p.swordStep-1]
		p.swordDeadline = w.Tick + step.Ticks + 6*protocol.TickRate/5
		p.AttackDuration = float32(step.Ticks) / protocol.TickRate
		p.AttackCooldown = p.AttackDuration
		damage *= step.Damage / definition.AttackDamage
	}
	p.AttackStateLeft = p.AttackDuration
	p.AttackDamage = damage
	p.AttackAim = direction
	p.credit(protocol.BasicAttack, protocol.SkillStats{Casts: 1})
	if w.lure != nil && w.lure.Room == p.RoomID {
		_ = w.awakenMimic(p, true)
	}
	return nil
}

func (w *World) dash(p *Player) error {
	if p.DashCooldown > 0 {
		return fmt.Errorf("dash is on cooldown")
	}
	cleanse := p.Upgrades.Dash("Legendary") && (p.Class == protocol.Guardian || p.Class == protocol.Cleric)
	if w.incapacitated(p) || (!cleanse && (p.SlowUntil > w.Time || p.RootedUntil > w.Time)) {
		return fmt.Errorf("cannot dash while slowed, rooted or stunned")
	}
	mana, cd := config.DashStats(p.Class, p.Upgrades)
	if p.Resources.Mana < mana {
		return fmt.Errorf("not enough mana for dash")
	}
	direction := p.Input.Move.Normalize()
	if direction == (protocol.Vec2{}) {
		direction = p.Aim.Normalize()
	}
	if direction == (protocol.Vec2{}) {
		direction = protocol.Vec2{Y: 1}
	}
	distance := config.DashDistance
	threat := w.retreatThreat(p, direction)
	if threat != nil {
		distance += config.RangerWithdrawExtra
	}
	path := w.dashPathDistance(p.Position, direction, distance)
	if len(path) < 2 {
		return fmt.Errorf("dash blocked")
	}
	if cleanse {
		w.cleanseMovement(p)
	}
	w.applyDash(p, path)
	w.passiveDash(p)
	p.Position = path[len(path)-1]
	w.collectCryptKeyAlong(p, path)
	w.DashEffects = append(w.DashEffects, protocol.DashEffect{EntityID: p.ID, From: path[0], To: p.Position, Bends: path[1 : len(path)-1], StartTick: w.Tick, Teleport: cleanse && p.Class == protocol.Cleric})
	p.RoomID = w.Dungeon.FindRoom(p.Position)
	p.Resources.Mana -= mana
	// A blocked or heavily deflected escape does not earn the refund.
	if threat != nil && p.Position.Sub(path[0]).Dot(direction) > config.DashDistance && p.Position.Distance(threat.Position) > path[0].Distance(threat.Position) {
		refund := config.RangerWithdrawRefund
		if w.campaignProgression && w.expeditionSize() == 1 && w.wave.Phase == protocol.WaveActive {
			refund = config.SoloHordeWithdrawRefund
		}
		p.Resources.Mana = min(p.Resources.MaxMana, p.Resources.Mana+refund)
	}
	if w.participants[p] && p.bonus(protocol.WindSpurs) > 0 {
		p.spursUntil = w.Time + config.SpursDuration
	}
	p.credit(protocol.Dash, protocol.SkillStats{Casts: 1})
	p.DashCooldown = cd * (1 - p.bonus(protocol.Sundial))
	p.InvulnerableUntil = w.Time + config.DashInvulnerability
	return nil
}

func (w *World) useAbility(p *Player, slot protocol.AbilitySlot) error {
	return w.cast(p, protocol.Action{Slot: slot})
}

func (w *World) cast(p *Player, a protocol.Action) error {
	skill := p.Skills[a.Slot]
	if !validSlot(a.Slot) || skill == "" {
		return fmt.Errorf("empty slot")
	}
	ability, err := classes.Ability(p.Class, skill)
	if err != nil {
		return err
	}
	if p.Dead || w.incapacitated(p) || p.conditions.Active(protocol.Silence, w.Tick) || w.Defeat || w.Victory {
		return fmt.Errorf("cannot cast")
	}
	if p.Cooldowns[skill] > 0 {
		return fmt.Errorf("%s is on cooldown", a.Slot)
	}
	ability = config.SkillStats(skill, ability, p.Upgrades)
	if p.Resources.Mana < ability.Mana {
		return fmt.Errorf("not enough mana")
	}
	if p.Resources.Ordinary < ability.Ordinary {
		return fmt.Errorf("not enough ordinary cells")
	}
	if p.Resources.Heavy < ability.Heavy {
		return fmt.Errorf("not enough heavy cells")
	}
	dir := p.Aim.Normalize()
	point := p.Position
	if a.HasAim {
		if !finite(a.AimPoint) || a.AimPoint.Distance(p.Position) > 1000 {
			return fmt.Errorf("invalid aim")
		}
		point = a.AimPoint
		dir = point.Sub(p.Position).Normalize()
	}
	if dir == (protocol.Vec2{}) {
		dir = protocol.Vec2{Y: 1}
	}
	if spec, ok := expandedSkills[skill]; ok && spec.validate != nil {
		if err := spec.validate(w, p, dir, point, ability); err != nil {
			return err
		}
	}
	if skill == protocol.Rain || skill == protocol.Sanctuary {
		if point.Distance(p.Position) > config.Classes[p.Class].AttackRange || !w.Dungeon.LineClear(p.Position, point) {
			return fmt.Errorf("target out of reach")
		}
	}
	if skill == protocol.Heal {
		target, second := w.healTargets(p, ability.Radius)
		if target == nil {
			return fmt.Errorf("no injured ally in range")
		}
		restored := w.healSpell(p, target, ability.Healing)
		if ability.Cleanse {
			w.cleanse(target)
		}
		if ability.Legendary && second != nil {
			restored = max(restored, w.healSpell(p, second, ability.Healing/2))
			w.applySkillStats(p, skill, dir, second.Position, ability)
		}
		if restored >= 1 && w.passive(p, config.Blessing) > 0 {
			p.passive.until = w.Time + config.BlessingWindow
		}
		point = target.Position
	}
	p.Resources.Mana -= ability.Mana
	p.Resources.Ordinary -= ability.Ordinary
	p.Resources.Heavy -= ability.Heavy
	p.credit(skill, protocol.SkillStats{Casts: 1})
	p.Cooldowns[skill] = ability.Cooldown
	w.applySkillStats(p, skill, dir, point, ability)
	return nil
}

func (w *World) healTargets(p *Player, radius float32) (*Player, *Player) {
	var target, second *Player
	// Players are sorted by ID, so equal fractions retain their order.
	before := func(a, b *Player) bool {
		return b == nil || a.Resources.HP*b.Resources.MaxHP < b.Resources.HP*a.Resources.MaxHP
	}
	for _, ally := range w.sortedPlayers() {
		if ally.Dead || ally.Resources.HP >= ally.Resources.MaxHP || ally.Position.Distance(p.Position) > radius {
			continue
		}
		if before(ally, target) {
			second, target = target, ally
		} else if before(ally, second) {
			second = ally
		}
	}
	return target, second
}
