package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Use the same attack clock as the blade pose. The runes reach full
// brightness as the weapon leaves the windup, before the edge can hit.
func kingRuneCharge(k *protocol.KingState, age float32) float32 {
	switch k.Action {
	case protocol.Sweep:
		return easeKing(age / config.KingSweepLoadTicks)
	case protocol.KingHew:
		return easeKing(age / (kingHewLoad * config.KingHewTicks))
	case protocol.Recover:
		if k.LastAction == protocol.Sweep || k.LastAction == protocol.KingHew {
			return 1 - easeKing(age/7)
		}
	}
	return 0
}

// Cold fire breaks through the pauldrons when the blade enters the
// floor. It subsides with the body during the exposed window.
func kingSoulFire(k *protocol.KingState, p royalPose, age float32) float32 {
	if k.Phase != 2 {
		return 0
	}
	if k.Action == protocol.Roar {
		return easeKing((age - kingRoarPlant*config.KingRoarTicks) / (.34 * config.KingRoarTicks))
	}
	return (1 - p.tired) * (1 + .26*p.cry)
}

func kingFlameFrame(anchor point3, side, tick, fire, sprint float32) rl.Matrix {
	wave := kingSin(tick*.43 + side*1.7)
	height := fire * (.91 + .09*wave + .05*kingSin(tick*.77+side))
	// Bend backwards in a sprint, leaving the forward sight line clear.
	scale := rl.MatrixScale(side*fire, height, fire)
	tilt := rl.MatrixRotateX(-.18 - .83*sprint + .09*wave)
	return rl.MatrixMultiply(rl.MatrixMultiply(scale, tilt), rl.MatrixTranslate(anchor.X, anchor.Y, anchor.Z))
}
