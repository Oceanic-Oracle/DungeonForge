package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

type ossuaryPose struct {
	torso, hips, head, jaw rl.Matrix
	arms, legs             [2]ghoulChain
}

func golemPose(e p.EnemyState, tick float64, gait float64, weight float32, ground ...[2]point3) ossuaryPose {
	var pose ossuaryPose
	age := max(0, float32(tick-float64(e.PhaseTick)))
	endState := e.State == config.GolemSlam+"_end" || e.State == config.GolemSweep+"_end"
	release := float32(1)
	if endState {
		release = 1 - animStep(age/config.GolemRecover)
	}
	sweep := e.State == config.GolemSweep || e.State == config.GolemSweep+"_end"
	slam := e.State == config.GolemSlam || e.State == config.GolemSlam+"_end"
	fall := float32(0)
	if e.Dead {
		fall = animStep(age / 15)
		sweep, slam = false, false
	}
	wind, cut := float32(0), float32(0)
	if sweep {
		t := age
		if endState {
			t = config.GolemSweepTicks
		}
		wind = animStep(t / (config.GolemSweepTicks - config.GolemSweepContactTicks))
		cut = max(0, min(1, (t-(config.GolemSweepTicks-config.GolemSweepContactTicks))/config.GolemSweepContactTicks))
	} else if slam {
		t := age
		if endState {
			t = config.GolemSlamTicks
		}
		wind = animStep(t / (config.GolemSlamTicks - 7))
		cut = animStep((t - (config.GolemSlamTicks - 7)) / 7)
	}
	sway := animSin(float32(gait)) * weight
	weight *= 1 - fall
	breath := animSin(float32(math.Mod(tick, 600))*.040+float32(e.ID%5)) * float32(.023)
	hip := v3(.078*sway, 1.26-.044*abs32(sway)+breath, -.11)
	tilt, twist := float32(.13), float32(.075*sway)
	if sweep {
		twist += (.40*wind - 1.42*cut) * release
		tilt += .13 * wind * release
	}
	if slam {
		hip.Y += (.09*wind - .48*cut) * release
		tilt += (-.22*wind + .89*cut) * release
	}
	hip.Y -= .87 * fall
	hip.Z -= .11 * fall
	tilt += 1.02 * fall
	pose.hips = jointAt(hip, -.095*sway-.15*fall, .13*fall)
	pose.torso = ghoulJoint(hip, twist, tilt, .036*sway+.29*fall)
	head := jointPoint(pose.torso, 0, 1.10, .165)
	pose.head = ghoulJoint(head, .49*twist, -.03+.25*tilt, .055*sway+.38*fall)
	pose.jaw = rl.MatrixMultiply(jointAt(v3(0, -.074, .020), 0, .085+.22*wind*release+.32*fall), pose.head)
	for i, k := range []float32{-1, 1} {
		phase := float32(gait) + float32(i)*math.Pi
		foot := v3(.354*k, .115+.133*max(0, animSin(phase))*weight, -.03+.07*k+.27*animSin(phase-.9)*weight)
		if len(ground) > 0 {
			foot = rl.Vector3Lerp(foot, ground[0][i], weight)
		}
		foot = rl.Vector3Lerp(foot, v3(.42*k, .13, -.61+.17*k), fall)
		leg := ghoulIK(jointPoint(pose.hips, .295*k, -.05, -.015), foot, v3(.37*k, .03, 1), .638, .65)
		leg.tip = jointAt(leg.end, .12*k, .08+.17*max(0, animSin(phase))*weight+.26*fall)
		pose.legs[i] = leg
		shoulder := jointPoint(pose.torso, .633*k, .696, .013)
		rest := v3(.795*k, .56+.075*animSin(phase)*weight, .33-.24*sway*k)
		goal := rest
		if sweep {
			if i == 1 {
				h := config.GolemFist(cut)
				open := v3(h.X, 1.08+.07*animSin(math.Pi*cut), h.Y)
				goal = rl.Vector3Lerp(rest, open, wind*release)
			} else {
				goal = rl.Vector3Lerp(rest, v3(-.72, 1.34, .40-.55*cut), wind*release)
			}
		}
		if slam {
			h := config.GolemSlamFist(k)
			brace := v3(.52*k, 2.95, -.30)
			hit := v3(h.X, .23, h.Y)
			goal = rl.Vector3Lerp(rest, rl.Vector3Lerp(brace, hit, cut), wind*release)
		}
		goal = rl.Vector3Lerp(goal, v3(.84*k, .19, .91-.41*k), fall)
		arm := ghoulIK(shoulder, goal, v3(.89*k, -.18, -.34), .99, 1.14)
		arm.tip = ghoulJoint(arm.end, .09*k-.64*cut*release*boolAmount(sweep), .36-.79*cut*release+.3*fall, .12*k)
		pose.arms[i] = arm
	}
	return pose
}

func boolAmount(b bool) float32 {
	if b {
		return 1
	}
	return 0
}
func drawBoneGolem(g *PrimitiveGeometry, e p.EnemyState, tick float64, s *StylizedScene) {
	face := g.swarmFacing(e, tick)
	w := g.walkFor(e.ID)
	w.sample(e.ID, tick, e.Position, e.Velocity, face.yaw, .354, 2.29, .17)
	pose := golemPose(e, tick, w.cycle*2*math.Pi, w.weight, [2]point3{w.local(0, e.Position, face.yaw, .115), w.local(1, e.Position, face.yaw, .115)})
	root := jointAt(worldPosition(e.Position, hordeLift(e, tick)), face.yaw, 0)
	rig := rigFor(g, s, &g.golem, carveBoneGolem, root)
	defer rig.finish()
	if s != nil {
		s.contact(worldPosition(e.Position, 0), .66, .72, face.yaw, 155)
	}
	rig.draw(goHips, pose.hips, .016)
	rig.draw(goRibs, pose.torso, .026)
	rig.draw(goHead, pose.head, .038)
	rig.draw(goJaw, pose.jaw, .024)
	if !e.Dead && !rig.shadow {
		rig.draw(goEyes, pose.head, .87)
		rig.draw(goHeart, pose.torso, .62)
	}
	if e.GolemBreaks&1 == 0 {
		rig.draw(goMantle, pose.torso, .024)
	}
	if e.GolemBreaks&2 == 0 {
		rig.draw(goCasket, pose.torso, .018)
	}
	for i := range 2 {
		pose.arms[i].draw(rig, goHumerus, goForearm, goHandLeft+i, .018)
		pose.legs[i].draw(rig, goThigh, goShin, goBoot, .015)
	}
	if e.Dead || motion.reduced || rig.shadow {
		return
	}
	// No emitter cache or snapshot-triggered events: a repeated/rejoined
	// snapshot displays the same trajectory, never another burst.
	for i, start := range []uint64{e.GolemMantleTick, e.GolemBreastTick} {
		if e.GolemBreaks&(1<<i) == 0 || tick < float64(start) {
			continue
		}
		u := float32((tick - float64(start)) / 18)
		if u >= 1 {
			continue
		}
		count := 3
		if i == 0 {
			count = 4
		}
		for j := range count {
			a := .82 + float32(j)*.67
			x, y, z := float32(-.73), float32(2.15), float32(.02)
			if i == 1 {
				x, y, z = .12, 1.81, .44
				a += 2.9
			}
			drift := .92 * u
			pos := v3(x-animSin(a)*drift, max(.11, y+.52*4*u*(1-u)-y*u*u), z+animSin(a+1.57)*drift)
			small := 1 - animStep((u-.72)/.28)
			rig.draw(goSliver, rl.MatrixMultiply(rl.MatrixScale(small, small, small), ghoulJoint(pos, a+u*5, -a+u*7, a)), .024)
		}
	}
	if e.State == config.GolemSlam+"_end" && tick >= float64(e.PhaseTick) {
		u := float32((tick - float64(e.PhaseTick)) / 10)
		if u < 1 {
			for j := range 5 {
				a := float32(j) * 1.2566
				v := v3(.40*animSin(a)+.46*u*animSin(a), .08+.19*4*u*(1-u), 1.55+(.24+.27*u)*animSin(a+1.57))
				q := .72 * (1 - u)
				rig.draw(goSliver, rl.MatrixMultiply(rl.MatrixScale(q, q, q), jointAt(v, a+u*2, u)), 0)
			}
		}
	}
}
