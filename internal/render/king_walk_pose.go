package render

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

// A full left/right cycle covers 2.15 world metres. Advance this by
// actual displacement, not wall time. While the boot is down its
// backwards travel relative to the body exactly cancels forward motion.
const kingWalkCycle = 2.15
const kingWalkDuty = .58

func kingWalkLimb(step float32) (z, lift, pitch float32, planted bool) {
	cycle := step / (2 * math.Pi)
	u := cycle - float32(math.Floor(float64(cycle)))
	const span = kingWalkCycle * kingWalkDuty / morgraveScale
	if u <= kingWalkDuty {
		return span*.5 - u*kingWalkCycle/morgraveScale, 0, 0, true
	}
	v := (u - kingWalkDuty) / (1 - kingWalkDuty)
	// Lift and swing forwards with a modest toe roll. Both pitch and
	// lift return to zero before the new sole touches the ground.
	return span * (easeKing(v) - .5), .31 * kingSin(math.Pi*v), .19 * kingSin(2*math.Pi*v), false
}

// The foot socket is shared by the rendered boot and the pelvis-height
// constraint. A wider step must not secretly stretch the shin or thigh.
func kingWalkFoot(p royalPose, side, phase, weight float32, balanced bool) (point3, float32) {
	z, lift, roll, _ := kingWalkLimb(phase)
	offset := side * (.19 + .38*p.knee + .38*p.stride)
	// The idle pose deliberately staggers its boots. Keeping that
	// same offset at full walking weight makes one heel land farther
	// ahead on every second step, and the long-stride hip dips unevenly.
	// Blend it out during approach, not the actual stationary attacks.
	if balanced {
		offset *= 1 - weight
	}
	return v3(side*(.245+.21*p.stride), .011+lift*weight, offset+z*weight), roll * weight
}

// Lower the centre of mass slightly as the long stride opens at heel
// strike, then rise over the planted leg. This keeps both legs within
// their real two-link length without shortening their locked ground
// contacts. A soft minimum avoids a hard hip-height kink between feet.
func kingWalkPelvis(p royalPose, step, weight float32, hip point3, balanced bool) point3 {
	if weight <= 0 {
		return hip
	}
	const reach float32 = 1.90
	limits := [2]float32{}
	for i, side := range []float32{-1, 1} {
		phase := step
		if side < 0 {
			phase += math.Pi
		}
		foot, _ := kingWalkFoot(p, side, phase, weight, balanced)
		dx, dz := foot.X-(side*.22+hip.X), foot.Z-hip.Z
		limits[i] = foot.Y + float32(math.Sqrt(float64(max(float32(0), reach*reach-dx*dx-dz*dz))))
	}
	softMin := func(a, b float32) float32 {
		const soft float32 = .035
		h := max(float32(0), soft-float32(math.Abs(float64(a-b)))) / soft
		return min(a, b) - .25*soft*h*h
	}
	// Combine the foot limits symmetrically before the hip-height
	// limit. Sequentially folding the left first biases alternate dips.
	hip.Y = softMin(hip.Y, softMin(limits[0], limits[1]))
	return hip
}

// Two-link planted-leg bend: the shin and thigh keep their approximate
// anatomical lengths. Pole points ahead instead of sending the knee
// backwards while the weighted foot trails the pelvis.
func kingWalkKnee(hip, foot point3) point3 {
	line := rl.Vector3Subtract(foot, hip)
	d := max(float32(.001), rl.Vector3Length(line))
	axis := rl.Vector3Scale(line, 1/d)
	pole := v3(0, 0, 1)
	bend := rl.Vector3Normalize(rl.Vector3Subtract(pole, rl.Vector3Scale(axis, rl.Vector3DotProduct(pole, axis))))
	thigh, shin := float32(.96), float32(.96)
	if d >= thigh+shin {
		thigh = d * .502
		shin = thigh
	}
	along := (d*d + thigh*thigh - shin*shin) / (2 * d)
	r := float32(math.Sqrt(float64(max(float32(0), thigh*thigh-along*along))))
	return rl.Vector3Add(hip, rl.Vector3Add(rl.Vector3Scale(axis, along), rl.Vector3Scale(bend, r)))
}

// Pivot the sword around the dragging point. The wrist follows the
// stride without bouncing the tip above or below the floor.
func kingWalkSway(p royalPose, step, weight float32) royalPose {
	w := weight * p.drag
	sway := .075 * kingCos(step) * w
	p.twist += sway
	p.lean += .055 * w
	anchor := p.along(kingBlade)
	turn := rl.MatrixMultiply(rl.MatrixRotateX(.022*kingCos(2*step)*w), rl.MatrixRotateY(-.38*sway))
	p = armKing(p, rl.Vector3Transform(p.axis, turn), rl.Vector3Transform(p.edge, turn))
	p.grip = rl.Vector3Subtract(anchor, rl.Vector3Scale(p.axis, kingBlade))
	return p
}
