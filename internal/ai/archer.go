package ai

import (
	"math/rand"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

type State string

const (
	SelectTarget State = "select_target"
	KeepDistance State = "keep_distance"
	Move         State = "move"
	Shoot        State = "shoot"
	Retreat      State = "retreat"
	PlaceTrap    State = "place_trap"
	ThrowNet     State = "throw_net"
	RecoverNet   State = "recover_net"
	Settle       State = "settle"
	Dead         State = "dead"
)

type AimMode string

const (
	AimDirect     AimMode = "direct"
	AimPredictive AimMode = "predictive"
	AimFlank      AimMode = "flank"
	AimFan        AimMode = "fan"
)

type Observation struct {
	TargetID                     protocol.EntityID
	HasTarget, Visible           bool
	Distance                     float32
	SelfPosition, TargetPosition protocol.Vec2
	TargetVelocity               protocol.Vec2
	ActiveTraps                  int
}

type Decision struct {
	State              State
	TargetID           protocol.EntityID
	Move, Aim          protocol.Vec2
	Fire               bool
	Mode               AimMode
	Retreat, PlaceTrap bool
	ThrowNet           bool
}

type ArcherBrain struct {
	rng             *rand.Rand
	state           State
	stateLeft       float32
	shootCooldown   float32
	retreatCooldown float32
	trapCooldown    float32
	netCooldown     float32
	fanCooldown     float32
	strafe          float32
	mode            AimMode
	aim             protocol.Vec2
}

func NewArcherBrain(seed int64) *ArcherBrain {
	b := &ArcherBrain{rng: rand.New(rand.NewSource(seed)), state: SelectTarget, shootCooldown: .8, trapCooldown: 3, netCooldown: 5, strafe: 1}
	if b.rng.Intn(2) == 0 {
		b.strafe = -1
	}
	return b
}

func (b *ArcherBrain) Kill()              { b.state = Dead }
func (b *ArcherBrain) State() State       { return b.state }
func (b *ArcherBrain) Aim() protocol.Vec2 { return b.aim }

func tickCooldown(value *float32, dt float32) {
	if *value > 0 {
		*value -= dt
		if *value < 0 {
			*value = 0
		}
	}
}

func (b *ArcherBrain) Step(dt float32, observation Observation) Decision {
	decision := Decision{State: b.state, TargetID: observation.TargetID, Aim: b.aim}
	if b.state == Dead {
		return decision
	}
	for _, cooldown := range []*float32{&b.shootCooldown, &b.retreatCooldown, &b.trapCooldown, &b.netCooldown, &b.fanCooldown} {
		tickCooldown(cooldown, dt)
	}
	if !observation.HasTarget {
		b.state = SelectTarget
		decision.State = b.state
		return decision
	}
	if b.state == SelectTarget {
		b.state = KeepDistance
	}
	decision.Move = b.distanceMovement(observation)
	switch b.state {
	case Shoot:
		// Commit to the last observed trajectory before release, leaving
		// time for a late change of direction to beat the prediction.
		if b.stateLeft > .10 && observation.Visible {
			if b.mode == AimDirect && observation.TargetVelocity.Length() >= .15 {
				b.mode = AimPredictive
			}
			b.aim = b.calculateAim(observation, b.mode)
		}
		decision.Aim = b.aim
		b.stateLeft -= dt
		if b.stateLeft <= 0 {
			decision.Fire = true
			decision.Mode = b.mode
			b.state, b.stateLeft = Settle, .36
			decision.Move = protocol.Vec2{}
			b.shootCooldown = 1.05
			b.strafe = -b.strafe
		}
	case Retreat:
		b.stateLeft -= dt
		if b.stateLeft <= 0 {
			b.state = KeepDistance
		}
	case PlaceTrap:
		decision.Move = protocol.Vec2{}
		b.stateLeft -= dt
		if b.stateLeft <= 0 {
			decision.PlaceTrap = true
			b.state, b.stateLeft = Settle, .40
		}
	case ThrowNet:
		decision.Move = protocol.Vec2{}
		if b.stateLeft > .15 && observation.Visible {
			b.aim = intercept(observation, b.stateLeft, config.NetSpeed, .76, .55)
		}
		decision.Aim = b.aim
		b.stateLeft -= dt
		if b.stateLeft <= .00001 {
			decision.ThrowNet = true
			b.state = RecoverNet
			b.stateLeft = config.NetRecovery
		}
	case RecoverNet, Settle:
		decision.Move = protocol.Vec2{}
		decision.Aim = b.aim
		b.stateLeft -= dt
		if b.stateLeft <= .00001 {
			b.state = KeepDistance
		}
	default:
		b.aim = observation.TargetPosition
		decision.Aim = b.aim
		decision = b.chooseAction(observation, decision)
	}
	decision.State = b.state
	decision.TargetID = observation.TargetID
	if decision.Aim == (protocol.Vec2{}) {
		decision.Aim = observation.TargetPosition
	}
	return decision
}

func (b *ArcherBrain) chooseAction(observation Observation, decision Decision) Decision {
	switch {
	case observation.Distance < 3.8 && b.retreatCooldown == 0:
		b.state = Retreat
		b.stateLeft = .25
		b.retreatCooldown = 5
		decision.Retreat = true
		decision.Move = protocol.Vec2{}
		decision.Aim = observation.SelfPosition.Add(observation.SelfPosition.Sub(observation.TargetPosition).Normalize().Mul(5))
	case b.netCooldown == 0 && observation.Visible && observation.Distance < 12 && observation.Distance > 3:
		b.state = ThrowNet
		b.stateLeft = config.NetWindup
		b.netCooldown = 12
		b.aim = intercept(observation, b.stateLeft, config.NetSpeed, .76, .55)
		decision.Move = protocol.Vec2{}
		decision.Aim = b.aim
	case b.trapCooldown == 0 && observation.ActiveTraps < 2 && observation.Visible && observation.Distance > 4 && observation.Distance <= 12:
		b.state = PlaceTrap
		b.stateLeft = config.ArcherTrapWindup
		b.trapCooldown = 10
		b.aim = observation.TargetPosition
		decision.Move = protocol.Vec2{}
		decision.Aim = b.aim
	case b.shootCooldown == 0 && observation.Visible:
		b.state = Shoot
		b.stateLeft = .45
		b.mode = b.chooseAimMode()
		if observation.TargetVelocity.Length() < .15 && b.mode != AimFan {
			b.mode = AimDirect
		}
		b.aim = b.calculateAim(observation, b.mode)
		decision.Aim = b.aim
	}
	return decision
}

func (b *ArcherBrain) distanceMovement(observation Observation) protocol.Vec2 {
	direction := observation.TargetPosition.Sub(observation.SelfPosition).Normalize()
	switch {
	case observation.Distance > 9:
		return direction
	case observation.Distance < 6:
		return direction.Mul(-1)
	default:
		return direction.Perp().Mul(b.strafe * .65)
	}
}

func (b *ArcherBrain) chooseAimMode() AimMode {
	roll := b.rng.Float32()
	if roll < .04 {
		return AimFlank
	}
	if b.fanCooldown == 0 && roll < .28 {
		b.fanCooldown = 7
		return AimFan
	}
	return AimPredictive
}

func (b *ArcherBrain) calculateAim(o Observation, mode AimMode) protocol.Vec2 {
	switch mode {
	case AimDirect:
		return o.TargetPosition
	case AimFlank:
		return o.TargetPosition.Add(o.TargetVelocity.Normalize().Mul(1.1))
	default:
		return intercept(o, b.stateLeft, config.ArcherArrowSpeed, .94, 0)
	}
}

// Iterate flight time because the target moves during both windup and flight.
func intercept(o Observation, delay, speed, forward, minTime float32) protocol.Vec2 {
	release := o.TargetPosition.Add(o.TargetVelocity.Mul(delay))
	aim := release
	for i := 0; i < 5; i++ {
		flight := max(minTime, (o.SelfPosition.Distance(aim)-forward)/speed)
		aim = release.Add(o.TargetVelocity.Mul(min(flight, 1.5)))
	}
	return aim
}

// Interrupt cancels a windup without refreshing any cooldown.
func (b *ArcherBrain) Interrupt() { b.state = SelectTarget; b.stateLeft = 0 }
