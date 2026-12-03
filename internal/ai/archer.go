package ai

import (
	"math/rand"

	"dungeonforge/internal/combat"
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
		decision.Aim = b.aim
		b.stateLeft -= dt
		if b.stateLeft <= 0 {
			decision.Fire = true
			decision.Mode = b.mode
			b.state = KeepDistance
			b.shootCooldown = 1.3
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
			b.state = KeepDistance
		}
	case ThrowNet:
		decision.Move = protocol.Vec2{}
		decision.Aim = b.aim
		b.stateLeft -= dt
		if b.stateLeft <= 0 {
			decision.ThrowNet = true
			b.state = KeepDistance
		}
	default:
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
		b.retreatCooldown = 7
		decision.Retreat = true
		decision.Move = protocol.Vec2{}
		decision.Aim = observation.SelfPosition.Add(observation.SelfPosition.Sub(observation.TargetPosition).Normalize().Mul(5))
	case b.netCooldown == 0 && observation.Visible && observation.Distance < 12:
		b.state = ThrowNet
		b.stateLeft = .9
		b.netCooldown = 12
		b.aim = combat.LeadingShot(observation.SelfPosition, observation.TargetPosition, observation.TargetVelocity, 12)
		decision.Move = protocol.Vec2{}
		decision.Aim = b.aim
	case b.trapCooldown == 0 && observation.ActiveTraps < 2:
		b.state = PlaceTrap
		b.stateLeft = .75
		b.trapCooldown = 10
		b.aim = observation.TargetPosition
		decision.Move = protocol.Vec2{}
		decision.Aim = b.aim
	case b.shootCooldown == 0 && observation.Visible:
		b.state = Shoot
		b.stateLeft = .45
		b.mode = b.chooseAimMode()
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
	if roll < .08 && b.fanCooldown == 0 {
		b.fanCooldown = 7
		return AimFan
	}
	if roll < .40 {
		return AimDirect
	}
	if roll < .80 {
		return AimPredictive
	}
	return AimFlank
}

func (b *ArcherBrain) calculateAim(observation Observation, mode AimMode) protocol.Vec2 {
	switch mode {
	case AimPredictive, AimFan:
		return combat.LeadingShot(observation.SelfPosition, observation.TargetPosition, observation.TargetVelocity, 15)
	case AimFlank:
		velocity := observation.TargetVelocity.Normalize()
		if velocity == (protocol.Vec2{}) {
			velocity = observation.TargetPosition.Sub(observation.SelfPosition).Normalize().Perp()
		}
		side := float32(2.2)
		if b.rng.Intn(2) == 0 {
			side = -side
		}
		return observation.TargetPosition.Add(velocity.Mul(-1.8)).Add(velocity.Perp().Mul(side))
	default:
		return observation.TargetPosition
	}
}
