package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

const kingRoarPickupTicks = 24

// Hold the physical sword in the floor while both fists spread and the
// chest/back sustain the scream. Pulse the armor from a continuous,
// small breath-like movement: never shake the entire character/root.
func kingCryHold(age, duration float32) royalPose {
	p := plantedKing()
	envelope := easeKing(age/4) * easeKing((duration-age)/6)
	if envelope <= 0 {
		return p
	}
	pulse := .5 + .5*kingSin(age*2*math.Pi/18)
	p.cry = envelope * (.55 + .45*pulse)
	p.lean -= .14 * p.cry
	p.knee += .023 * p.cry
	p.twist += .025 * kingSin(age*2*math.Pi/24) * envelope
	return p
}
func kingRoarRecovery(age, duration float32) royalPose {
	if age >= duration {
		return kingCarry(1, 0)
	}
	// On the authoritative encounter duration this is exactly KingStun
	// ticks of active cry, followed by 24 ticks to grasp/lift/recover.
	hold := min(float32(config.KingStun), max(float32(0), duration-kingRoarPickupTicks))
	if age <= hold {
		return kingCryHold(age, hold)
	}
	u := max(float32(0), min(float32(1), (age-hold)/max(float32(1), duration-hold)))
	plant := plantedKing()
	closed := plant
	closed.spread = 0
	closed.lean = .32
	if u < .35 {
		return blendKing(plant, closed, u/.35)
	}
	lift := closed
	lift.grip.Y += .48
	if u < .54 {
		return blendKing(closed, lift, (u-.35)/.19)
	}
	return blendKing(lift, kingCarry(1, 0), (u-.54)/.46)
}

func kingHeadFrame(p royalPose, torso rl.Matrix) rl.Matrix {
	return rl.MatrixMultiply(rl.MatrixRotateX(-.37*p.knee+.68*p.beast+.46*p.spread-.22*p.tired+.15*p.cry),
		rl.MatrixMultiply(modelTransform(v3(0, 1.54, .06), v3(.69, .88, .75), -p.twist*.48), torso))
}

// Exact model-space helmet mouth socket from the same frozen-body pose
// as drawKing. The roar FX can project this for its radial wave core.
func kingRoarMouthModel(s protocol.Snapshot) point3 {
	s = morgraveClock(s)
	if s.King == nil {
		return point3{}
	}
	p := kingPose(s)
	pelvis := v3(0, 1.73-.78*p.beast-1.11*p.knee-.18*p.stride, .13*p.beast+.16*p.stride)
	torso := rl.MatrixMultiply(rl.MatrixRotateX(-p.lean), modelTransform(pelvis, v3(1, 1, 1), p.twist))
	return rl.Vector3Transform(v3(0, -.17, .30), kingHeadFrame(p, torso))
}
