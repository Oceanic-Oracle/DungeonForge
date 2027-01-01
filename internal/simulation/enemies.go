package simulation

import (
	"dungeonforge/internal/ai"
	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"sort"
)

func (e *Enemy) groundStep() bool {
	if e.AttackPending || e.ImpactTick != 0 || e.State == "leap" || e.State == "pounce" || e.State == "dive" {
		return false
	}
	if e.Kind == protocol.PossessedKnight && e.State == config.KnightRiposte {
		return false
	} // the committed drive is not a walking step
	if e.Kind == protocol.Spearman {
		_, strike := config.SpearTiming(e.State)
		return strike == 0
	}
	return true
}

func (w *World) updateEnemies(dt float32) {
	// Stable priority for simultaneous swarm attack requests.
	enemies := make([]*Enemy, 0, len(w.Enemies))
	for _, e := range w.Enemies {
		enemies = append(enemies, e)
	}
	sort.Slice(enemies, func(i, j int) bool { return enemies[i].ID < enemies[j].ID })
	for _, e := range enemies {
		if e.Dead || e.anchored() {
			continue
		}
		room := w.Dungeon.Room(e.RoomID)
		if room == nil || room.State != dungeon.RoomActive {
			continue
		}
		if e.State == protocol.Emerging {
			if w.Tick < e.PhaseTick+config.HordeRise {
				continue
			}
			e.State = ""
		}
		if e.gargoyleSleeping {
			w.stirGargoyle(e)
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
			if e.trait == protocol.ThunderMark {
				e.cancelMark()
			}
			e.StateLeft -= dt
			e.Velocity = protocol.Vec2{}
			if e.StateLeft <= 0 {
				e.State = ""
			}
			continue
		}
		if e.ImpactTick != 0 {
			continue
		}
		target := w.selectTarget(e)
		if e.Kind == protocol.CaveSpider {
			w.updateCaveSpider(e, target, dt)
			continue
		}
		if target == nil && e.Kind != protocol.PossessedKnight {
			e.Velocity = protocol.Vec2{}
			continue
		}
		old := e.Position
		stepping := e.groundStep()
		switch e.Kind {
		case protocol.Gargoyle:
			w.updateGargoyle(e, target, dt)
		case protocol.BoneGolem:
			w.updateGolem(e, target, dt)
		case protocol.Necromancer:
			w.updateNecromancer(e, target, dt)
		case protocol.Mimic:
			w.updateMimic(e, target, dt)
		case protocol.Spirit:
			w.updateSpirit(e, target, dt)
		case protocol.Ghoul, protocol.Zombie:
			w.updateUndead(e, target, dt)
		case protocol.SkeletonArcher:
			w.updateArcher(e, target, dt)
		case protocol.SkeletonCleric:
			w.updateCleric(e, target, dt)
		case protocol.BoneRat, protocol.ExplodingSkull:
			w.updateSwarm(e, target, dt)
		case protocol.Shieldbearer:
			w.updateShieldbearer(e, target, dt)
		case protocol.PossessedKnight:
			w.updateKnight(e, target, dt)
		case protocol.Spearman:
			w.updateSpear(e, target, dt)
		case protocol.SkeletonWarrior:
			w.updateWarrior(e, target, dt)
		}
		// Floor penalties apply to ordinary steps only. Do not prolong windups,
		// shorten leaps or change the displacement of crowd control.
		if stepping && e.Position != old && room.ID != w.curse.Room && e.groundStep() {
			multiplier := float32(1)
			switch room.GroundAt(old) {
			case dungeon.Catacombs:
				multiplier = .60
			case dungeon.Cistern:
				multiplier = .70
			}
			if multiplier < 1 {
				e.Position = old.Add(e.Position.Sub(old).Mul(multiplier))
				e.Velocity = e.Velocity.Mul(multiplier)
			}
		}
		if e.RootUntil > w.Time {
			e.Position = old
			e.Velocity = protocol.Vec2{}
		} else if e.trait == protocol.BurningTrail {
			e.leaveTrail(old, w.Tick)
		}
		if e.Kind == protocol.Shieldbearer && e.StrikeDirection != (protocol.Vec2{}) {
			e.Aim = e.Position.Add(e.StrikeDirection) // terrain/root adjusted the actual step
		}
	}
}

func (w *World) selectTarget(e *Enemy) *Player {
	// An active Morgrave encounter owns one arena. Apply that bound at
	// every selection path, including a cached target, taunt, and decoys.
	eligible := func(h *Player) bool {
		return h != nil && !h.Dead && ((e.Kind != protocol.BoneGolem && e.Kind != protocol.Gargoyle && e.Kind != protocol.CaveSpider && e.Kind != protocol.PossessedKnight && e.Kind != protocol.Shieldbearer && e.Kind != protocol.Morgrave && e.Kind != protocol.Lich && e.Kind != protocol.Mimic && e.Kind != protocol.Necromancer && !w.lichOwns(e)) || h.RoomID == e.RoomID)
	}
	if e.TauntUntil > w.Time {
		if p := w.Players[e.Taunter]; eligible(p) {
			e.TargetID = p.ID
			return p
		}
	}
	// A visible decoy beats cached targets and threat, but not War shout.
	var lure *Player
	closest := float32(config.DecoyRange)
	for _, g := range w.Ghosts {
		if !g.Decoy || !eligible(g) || g.Expires <= w.Time {
			continue
		}
		d := e.Position.Distance(g.Position)
		if d <= closest && (d < closest || lure == nil || g.ID < lure.ID) && w.Dungeon.LineClear(e.Position, g.Position) {
			lure, closest = g, d
		}
	}
	if lure != nil {
		e.TargetID = lure.ID
		e.TargetCooldown = 0
		return lure
	}
	current := w.Players[e.TargetID]
	if current == nil {
		current = w.Ghosts[e.TargetID]
	}
	if e.TargetCooldown > 0 && eligible(current) && !current.Decoy {
		return current
	}
	e.TargetCooldown = .55
	var selected *Player
	best := float32(-1000000)
	for _, p := range w.targets() {
		if !eligible(p) || p.Decoy {
			continue
		}
		distance := e.Position.Distance(p.Position)
		visible := w.Dungeon.LineClear(e.Position, p.Position)
		score := e.Threat[p.ID]*.08 - distance + (1-p.Resources.HP/p.Resources.MaxHP)*4
		score += w.formationTargetScore(e, p)
		if e.Kind == protocol.Ghoul && p.Owner == 0 {
			score += (1 - p.Resources.HP/p.Resources.MaxHP) * 20
		}
		if visible {
			score += 8
		} else {
			score -= 30
		}
		if score > best || score == best && selected != nil && p.ID < selected.ID {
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
	if e.AttackPending {
		w.warriorStrike(e, target, dt)
		return
	}
	if e.State == "recover" && e.StateLeft > 0 {
		e.StateLeft -= dt
		e.Velocity = protocol.Vec2{}
		e.Aim = e.Position.Add(e.StrikeDirection)
		return
	}
	speed := warriorSpeed(e, target)
	if e.SlowUntil > w.Time {
		speed *= .5
	}
	distance := e.Position.Distance(target.Position)
	e.Aim = target.Position
	predicted := target.Position
	lunge := false
	strongBusy := false
	if e.AttackCooldown <= 0 && distance < 4.65 {
		strongBusy = w.meleeLaneBusy(e, target)
		if !strongBusy && distance >= 1.65 && w.canLunge(e, target) {
			predicted = w.lanePoint(target, .53)
			// A longer drive is only worth telegraphing if a runner
			// is crossing a reachable lane. Never extend weapon reach.
			lunge = distance < 2.15 || crossing(e, target) && e.Position.Distance(predicted) <= config.LungeDistance+config.WarriorReach-.48
			lunge = lunge && w.spearRayClear(e.Position, predicted)
		}
	}
	if (distance < 1.75 || lunge) && e.AttackCooldown <= 0 && w.spearRayClear(e.Position, target.Position) {
		e.AttackPending = true
		e.PhaseTick = w.Tick
		e.StrikeDirection = target.Position.Sub(e.Position).Normalize()
		if e.StrikeDirection == (protocol.Vec2{}) {
			e.StrikeDirection = protocol.Vec2{Y: 1}
		}
		e.TargetCooldown = config.LungeDuration + .05
		e.AttackHitDone = false
		e.AttackStuns = !lunge && !strongBusy && e.StunCooldown <= 0
		e.State = "attack"
		e.StateLeft = .65
		if lunge {
			// Predict once. Never turn the warning to follow a dodge.
			lane := predicted.Sub(e.Position)
			if lane.Dot(e.StrikeDirection) > .3 {
				e.StrikeDirection = lane.Normalize()
			}
			e.Aim = e.Position.Add(e.StrikeDirection)
			e.State = "lunge"
			e.LungeReadyAt = w.Time + config.LungeCooldown
			e.StateLeft = config.LungeDuration
		} else if e.AttackStuns {
			e.StunCooldown = 7
			e.State = "stun_attack"
			e.StateLeft = .85
		}
		e.AttackDuration = e.StateLeft
		e.AttackCooldown = 1.5
		e.Velocity = protocol.Vec2{}
		return
	}
	if distance < 1.22 {
		e.State = "move"
		e.Velocity = protocol.Vec2{}
		return
	}
	direction := w.warriorPackDirection(e, target)
	e.State = "move"
	w.advanceMelee(e, direction, speed, dt)
}

func (w *World) updateArcher(e *Enemy, target *Player, dt float32) {
	if e.trait == protocol.ThunderMark && len(e.areas) > 0 && !e.areas[0].Locked {
		e.Aim = e.areas[0].Position
		e.State = "shoot"
		e.Velocity = protocol.Vec2{}
		return
	}
	observation := ai.Observation{TargetID: target.ID, HasTarget: true, Visible: w.Dungeon.LineClear(e.Position, target.Position), Distance: e.Position.Distance(target.Position), SelfPosition: e.Position, TargetPosition: target.Position, TargetVelocity: target.Velocity, ActiveTraps: w.archerTrapCount(e.ID)}
	prior := e.Brain.State()
	decision := e.Brain.Step(dt, observation)
	e.State = string(decision.State)
	e.Aim = decision.Aim
	if decision.Retreat && e.RootUntil <= w.Time {
		w.archerRetreat(e, target)
	}
	if decision.State == ai.Retreat {
		e.Aim = target.Position
	}
	if decision.State == ai.PlaceTrap {
		if prior != ai.PlaceTrap {
			e.PhaseTick = w.Tick
			point, ok := w.archerTrapLanding(e, target)
			if !ok {
				e.Brain.Interrupt()
				e.State = "move"
				e.Velocity = protocol.Vec2{}
				return
			}
			e.SwarmPoint = point
		}
		e.Aim = e.SwarmPoint
	}
	if decision.PlaceTrap && w.safeHostileTrap(e, e.SwarmPoint) {
		id := w.newID()
		w.Traps[id] = &Trap{ID: id, OwnerID: e.ID, Position: e.SwarmPoint, Hostile: true, ArmTime: config.ArcherTrapArming, Life: 20}
	}
	// Residual scorch marks are harmless and need not delay another net.
	stormPending := e.trait == protocol.ThunderMark && len(e.areas) > 0 && w.Tick < e.areas[0].Until+config.StormDuration
	if decision.ThrowNet && !stormPending {
		// Right-hand socket at the forward swing of the Throw clip.
		origin, _ := offsetWeaponMuzzle(e.Position, e.Aim.Sub(e.Position), -.26, .76, config.NetReleaseHeight)
		if w.Dungeon.LineClear(e.Position, origin) {
			w.throwNet(e.ID, origin, e.Aim)
		}
	}
	if decision.Fire {
		direction := e.Aim.Sub(e.Position).Normalize()
		origin, height := archerWeaponMuzzle(e.Position, direction)
		if !w.Dungeon.LineClear(e.Position, origin) {
			origin = e.Position
		}
		direction = combat.Rotate(e.Aim.Sub(origin).Normalize(), (w.rng.Float32()-.5)*.032)
		if decision.Mode == ai.AimFan {
			for _, angle := range []float32{-.14, 0, .14} {
				projectile := w.spawnProjectile(protocol.Arrow, e.ID, true, origin, combat.Rotate(direction, angle), config.ArcherArrowSpeed, w.attackDamage(e), .18, 3)
				projectile.Height = height
			}
		} else {
			projectile := w.spawnProjectile(protocol.Arrow, e.ID, true, origin, direction, config.ArcherArrowSpeed, w.attackDamage(e), .18, 3)
			projectile.Height = height
		}
	}
	speed := config.Monsters[e.Kind].Speed
	if e.Elite {
		speed *= 1.05
	}
	if e.SlowUntil > w.Time {
		speed *= .5
	}
	if decision.State != ai.Retreat && decision.State != ai.PlaceTrap && decision.State != ai.ThrowNet && decision.State != ai.RecoverNet && decision.State != ai.Settle {
		if escape, ok := w.archerEscape(e, target, decision.Move); ok {
			decision.Move = escape
			speed *= 1.24
		} else if decision.State == ai.Shoot {
			speed *= .65
		}
		if dodge := w.evadeDirection(e, dt); dodge != (protocol.Vec2{}) {
			e.EscapeUntil = 0
			decision.Move = dodge
			speed *= 1.3
			if decision.State != ai.Shoot {
				e.State = "dodge"
			}
		}
	}
	if !observation.Visible && w.Dungeon.IsMaze() && (decision.State == ai.KeepDistance || decision.State == ai.Move) && e.State != "dodge" {
		w.advanceMelee(e, target.Position.Sub(e.Position).Normalize(), speed, dt)
		return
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
