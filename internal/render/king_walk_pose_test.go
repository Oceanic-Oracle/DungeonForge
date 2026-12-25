package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"testing"
)

func TestKingWalkHasPlantedFeetAtActualSpeed(t *testing.T) {
	for _, fps := range []float64{30, 60, 120, 144} {
		for _, speed := range []float64{config.KingSpeed, config.KingSpeed * config.KingSlowFactor} {
			var prev [2]float32
			var plantedPrev [2]bool
			checked := 0
			for i := 0; i < int(fps*4); i++ {
				dist := float64(i) / fps * speed
				step := float32(dist / kingWalkCycle * 2 * math.Pi)
				support := 0
				for leg := 0; leg < 2; leg++ {
					phase := step + float32(leg)*math.Pi
					z, lift, pitch, planted := kingWalkLimb(phase)
					if planted {
						support++
						if lift != 0 || pitch != 0 {
							t.Fatal("planted boot leaves floor", fps, i, leg)
						}
						if plantedPrev[leg] {
							worldDelta := float64(z-prev[leg])*float64(morgraveScale) + speed/fps
							if math.Abs(worldDelta) > .00003 {
								t.Fatal("grounded foot skates", fps, speed, i, leg, worldDelta)
							}
							checked++
						}
					} else if lift+1e-5 < .54*float32(math.Abs(float64(kingSin(pitch)))) {
						t.Fatal("ankle roll penetrates floor", fps, i, leg, lift, pitch)
					}
					prev[leg], plantedPrev[leg] = z, planted
				}
				if support == 0 {
					t.Fatal("both feet in air during walking", fps, i)
				}
			}
			if checked < int(fps) {
				t.Fatal("did not test enough stance contacts", fps, speed, checked)
			}
		}
	}
}
func TestKingWalkNaturalKneeAndShoulderCarry(t *testing.T) {
	base := kingCarry(0, 0)
	for step := float32(0); step < 2*math.Pi; step += .025 {
		pelvis := kingWalkPelvis(base, step, 1, v3(.065*kingSin(step), 1.73-.035*kingCos(2*step), 0), true)
		for _, side := range []float32{-1, 1} {
			phase := step
			if side < 0 {
				phase += math.Pi
			}
			foot, _ := kingWalkFoot(base, side, phase, 1, true)
			hip := v3(side*.22+pelvis.X, pelvis.Y, pelvis.Z)
			knee := kingWalkKnee(hip, foot)
			if rl.Vector3Distance(hip, foot) > 1.9001 {
				t.Fatal("long stride stretches leg", step, side, hip, foot)
			}
			for _, d := range []float32{rl.Vector3Distance(hip, knee), rl.Vector3Distance(knee, foot)} {
				if d < .9598 || d > .9602 {
					t.Fatal("unnatural leg reach", step, side, d)
				}
			}
		}
		p := kingWalkSway(base, step, 1)
		if p.socket != 1 || p.free != 1 || rl.Vector3Distance(p.along(.68), base.along(.68)) > .00001 || p.axis.Z > -.90 {
			t.Fatal("walking lost the one-hand shoulder grip", step, p)
		}
	}
}
func TestKingWalkUsesActualDisplacementAndDoesNotAdvanceInShadowPass(t *testing.T) {
	g := PrimitiveGeometry{}
	e := protocol.EnemyState{ID: 99, Kind: protocol.Morgrave, Position: protocol.Vec2{}, Velocity: protocol.Vec2{Y: config.KingSpeed}, Aim: protocol.Vec2{Y: 1}}
	g.swarmFacing(e, 100)
	var pose swarmPose
	for frame := 1; frame <= 30; frame++ {
		e.Position.Y = float32(frame) * config.KingSpeed / 60
		e.Aim = e.Position.Add(protocol.Vec2{Y: 1})
		pose = g.swarmFacing(e, 100+float64(frame)/2)
		if again := g.swarmFacing(e, 100+float64(frame)/2); again != pose {
			t.Fatal("shadow pass advanced walking gait", again, pose)
		}
	}
	if math.Abs(pose.gait-float64(e.Position.Y)*5) > .00001 || pose.walk != 1 {
		t.Fatal("wrong distance phase or envelope", pose)
	}
	e.Velocity = protocol.Vec2{}
	old := pose.gait
	for frame := 1; frame <= 8; frame++ {
		pose = g.swarmFacing(e, 115+float64(frame)/2)
	}
	if pose.walk != 0 || pose.gait != old {
		t.Fatal("feet continue to run after stopping", pose, old)
	}
}

func TestKingWalkWiderCycleReducesCadenceWithoutChangingSpeed(t *testing.T) {
	previous := 2 * config.KingSpeed / 1.72
	current := 2 * config.KingSpeed / kingWalkCycle
	if current > previous*.81 || current < previous*.79 || kingWalkCycle < 2.10 || kingWalkCycle > 2.20 {
		t.Fatalf("unexpected long-step cadence %.3f, previous %.3f", current, previous)
	}
}

func TestKingWalkMirrorsEveryOtherFootfall(t *testing.T) {
	p := kingCarry(0, 0)
	hip := func(step float32) point3 {
		return kingWalkPelvis(p, step, 1, v3(.065*kingSin(step), 1.73-.035*kingCos(2*step), 0), true)
	}
	for step := float32(0); step < 2*math.Pi; step += .025 {
		a, b := hip(step), hip(step+math.Pi)
		if math.Abs(float64(a.Y-b.Y)) > .00001 || math.Abs(float64(a.X+b.X)) > .00001 {
			t.Fatal("alternate heel strikes dip asymmetrically", step, a, b)
		}
		for _, side := range []float32{-1, 1} {
			phase := step
			if side < 0 {
				phase += math.Pi
			}
			aFoot, aPitch := kingWalkFoot(p, side, phase, 1, true)
			otherPhase := step + math.Pi
			if side > 0 {
				otherPhase += math.Pi
			}
			bFoot, bPitch := kingWalkFoot(p, -side, otherPhase, 1, true)
			if rl.Vector3Distance(aFoot, v3(-bFoot.X, bFoot.Y, bFoot.Z)) > .00002 || math.Abs(float64(aPitch-bPitch)) > .00001 {
				t.Fatal("asymmetric stride", step, side, aFoot, bFoot, aPitch, bPitch)
			}
			aKnee := kingWalkKnee(v3(side*.22+a.X, a.Y, a.Z), aFoot)
			bKnee := kingWalkKnee(v3(-side*.22+b.X, b.Y, b.Z), bFoot)
			if rl.Vector3Distance(aKnee, v3(-bKnee.X, bKnee.Y, bKnee.Z)) > .00003 {
				t.Fatal("asymmetric knee flex", step, aKnee, bKnee)
			}
		}
	}
	// Idle/strike silhouettes retain their intentional offset.
	a, _ := kingWalkFoot(p, -1, 0, 0, true)
	b, _ := kingWalkFoot(p, 1, 0, 0, true)
	if a.Z != -0.19 || b.Z != .19 {
		t.Fatal("idle guard stance changed")
	}
}
