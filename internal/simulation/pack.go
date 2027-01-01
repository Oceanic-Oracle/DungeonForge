package simulation

import (
	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

// At range split around a stationary target. Against a runner the nearer
// warrior pressures from behind, the other cuts across the escape route.
func (w *World) warriorPackDirection(e *Enemy, p *Player) protocol.Vec2 {
	delta := p.Position.Sub(e.Position)
	distance := delta.Length()
	direct := delta.Normalize()
	if distance < 2.35 {
		return direct
	}
	partner := w.formationMate(e, p)
	forward := p.Velocity.Normalize()
	running := p.Velocity.Length() > 1
	goal := p.Position
	if running {
		goal = goal.Add(p.Velocity.Mul(min(.55, (distance-2.35)*.16)))
	}
	if partner != nil {
		mid := e.Position.Add(partner.Position).Mul(.5)
		axis := p.Position.Sub(mid).Normalize()
		if axis == (protocol.Vec2{}) {
			axis = protocol.Vec2{Y: 1}
		}
		lateral := axis.Perp()
		side := float32(1)
		projection := e.Position.Sub(partner.Position).Dot(lateral)
		if projection < 0 || projection == 0 && e.ID < partner.ID {
			side = -1
		}
		spread := min(1, (distance-2.35)/2.5)
		if running {
			other := partner.Position.Distance(p.Position)
			// A spear holds the lane while our swordsman pressures. A
			// ranged support already holds the rear, so cut across instead.
			intercept := partner.Kind != protocol.Spearman && (distance > other || distance == other && e.ID > partner.ID || partner.Kind == protocol.SkeletonArcher || partner.Kind == protocol.SkeletonCleric)
			if intercept {
				goal = goal.Add(forward.Mul(2.2 * spread)).Add(lateral.Mul(side * 1.35 * spread))
			} else {
				goal = p.Position.Add(p.Velocity.Mul(.12 * spread))
			}
		} else {
			goal = goal.Add(lateral.Mul(side * 2.65 * spread))
		}
	}
	// Clamp the intercept to reachable floor when the runner hugs a wall.
	goal = w.Dungeon.Move(p.Position, goal.Sub(p.Position), e.Radius)
	dir := goal.Sub(e.Position).Normalize()
	if dir.Dot(direct) < .15 {
		return direct
	}
	return dir
}

func (w *World) advanceMelee(e *Enemy, dir protocol.Vec2, speed, dt float32) {
	if (e.Kind == protocol.SkeletonArcher || e.Kind == protocol.SkeletonCleric) && !w.Dungeon.LineClear(e.Position, e.Aim) {
		// Looking straight at a concealed target causes a ranged unit to
		// alternate sides after each short step. Prefer a clear firing lane.
		best := float32(-100)
		choice := dir
		for _, a := range []float32{0, .56, -.56, 1, -1, 1.42, -1.42, 1.8, -1.8} {
			heading := combat.Rotate(dir, a)
			at := w.Dungeon.Move(e.Position, heading.Mul(2), e.Radius)
			delta := at.Sub(e.Position)
			score := delta.Dot(heading) + .37*delta.Dot(dir) + .25*e.Velocity.Normalize().Dot(heading)
			if w.Dungeon.LineClear(at, e.Aim) {
				score += 4
			}
			if score > best {
				best, choice = score, heading
			}
		}
		dir = choice
	}
	// Look ahead before committing to a route past a cage or brazier.
	// Keep the existing ranking whenever the selected short step moves.
	// At exact pillar tangency a long Move may slide successfully even
	// though its first tiny step is completely blocked (seed 423's skull).
	// Remember the same directions/scores and try the best executable one
	// only if the selected real step is zero. No new direction or speed.
	type passOption struct {
		heading protocol.Vec2
		score   float32
	}
	var options [6]passOption
	obstructed := w.Dungeon.Move(e.Position, dir.Mul(1.15), e.Radius).Sub(e.Position).Dot(dir) < .85
	if obstructed {
		best := float32(-1)
		choice := dir
		for i, a := range []float32{.55, -.55, 1, -1, 1.48, -1.48} {
			candidate := combat.Rotate(dir, a)
			step := w.Dungeon.Move(e.Position, candidate.Mul(1.5), e.Radius).Sub(e.Position)
			score := step.Length() + step.Dot(dir)*.65
			options[i] = passOption{candidate, score}
			if score > best {
				best = score
				choice = candidate
			}
		}
		dir = choice
	}
	// Keep the original order of float32 operations (vector * speed,
	// then * dt), including for fallback candidates. Reassociating the
	// multiplication changes legal nonzero steps by tiny rounding errors.
	velocity := dir.Mul(speed)
	next := w.moveEnemy(e, velocity.Mul(dt))
	if obstructed && next == e.Position && speed > 0 && dt > 0 {
		best := float32(-1)
		for _, option := range options {
			if option.score <= best || option.heading == dir {
				continue
			}
			candidateVelocity := option.heading.Mul(speed)
			candidate := w.moveEnemy(e, candidateVelocity.Mul(dt))
			if candidate == e.Position {
				continue
			}
			best, velocity, next = option.score, candidateVelocity, candidate
		}
	}
	e.Velocity = velocity
	e.Position = next
}

func (w *World) canLunge(e *Enemy, p *Player) bool {
	if w.Time < e.LungeReadyAt {
		return false
	}
	// Give the player time to react to one attacker at a time.
	for _, ally := range w.Enemies {
		if ally != e && !ally.Dead && ally.RoomID == e.RoomID && ally.TargetID == p.ID && ally.LungeReadyAt > w.Time+config.LungeCooldown-1.5 {
			return false
		}
	}
	return true
}

func (w *World) warriorStrike(e *Enemy, p *Player, dt float32) {
	// Advance along the telegraphed line only. A sidestep or dash can
	// evade the blow, and a slow also reduces the forward step.
	before := e.StateLeft
	e.StateLeft -= dt
	e.Velocity = protocol.Vec2{}
	hit := e.AttackDuration * .4
	lunge := e.State == "lunge"
	if lunge && !e.AttackHitDone {
		hit = config.LungeDuration - config.LungeImpact
		window := config.LungeTravel
		elapsed := max(0, min(before, hit+window)-max(e.StateLeft, hit))
		offset := p.Position.Sub(e.Position)
		step := min(max(0, offset.Dot(e.StrikeDirection)-1.05), elapsed*config.LungeDistance/window)
		if e.SlowUntil > w.Time {
			step *= .5
		}
		if e.RootUntil <= w.Time && step > 0 {
			// A collision must not slide the strike sideways out of the warning.
			next := e.Position.Add(e.StrikeDirection.Mul(step))
			if w.Dungeon.Move(e.Position, next.Sub(e.Position), e.Radius).Distance(next) < .001 {
				e.Position = next
				e.Velocity = e.StrikeDirection.Mul(step / dt)
			}
		}
	}
	e.Aim = e.Position.Add(e.StrikeDirection)
	if !e.AttackHitDone && e.StateLeft <= hit+.00001 {
		e.AttackHitDone = true
		remaining := p.Position.Sub(e.Position)
		reach := remaining.Length()
		inArc := reach < .35 || remaining.Dot(e.StrikeDirection) > .45*reach
		side := remaining.Dot(e.StrikeDirection.Perp())
		inLane := !lunge || (side >= -config.LungeHalfWidth && side <= config.LungeHalfWidth && remaining.Dot(e.StrikeDirection) >= 0)
		if !p.Dead && reach < config.WarriorReach && inArc && inLane && w.spearRayClear(e.Position, p.Position) {
			w.enemyHit(e.ID, p, w.attackDamage(e))
			if e.trait == protocol.BurningTrail && !p.Dead && p.Owner == 0 && p.InvulnerableUntil <= w.Time {
				if p.nextIgnition == 0 {
					p.nextIgnition = w.Tick + protocol.TickRate
				}
				p.ignitedUntil = w.Tick + config.StrikeBurnSeconds*protocol.TickRate
			}
			if e.AttackStuns {
				w.applyCondition(p, protocol.Stun, e.ID, 23)
			}
		}
	}
	if e.StateLeft <= 0 {
		e.AttackPending = false
		e.AttackStuns = false
		e.State = "move"
		if lunge {
			// .40 s of follow-through plus a .30 s planted opening.
			e.State, e.StateLeft = "recover", .30
		}
	}
}

func warriorSpeed(e *Enemy, p *Player) float32 {
	speed := config.Monsters[e.Kind].Speed
	away := p.Position.Sub(e.Position).Normalize()
	if p.Velocity.Dot(away) > 2.5 {
		speed = config.PlayerSpeed * 1.13
	}
	if e.Elite {
		speed *= 1.1
	}
	return speed
}
