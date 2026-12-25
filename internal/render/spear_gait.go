package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"math"
)

// A world-anchored stance for a footed skirmisher. The supporting ankle
// never advances with the body; a moving foot has one continuous arc to a
// predicted landing position. Left/right steps alternate even when
// backpedalling or facing a hero while strafing sideways.
type spearGait struct {
	tick                 float64
	position             p.Vec2
	yaw                  float32
	state                string
	start                uint64
	feet, goals          [2]p.Vec2
	lift                 [2]float32
	swing, last          int
	swingFrom, swingTo   p.Vec2
	swingStart, swingEnd float64
	speed                float32
	liftHeight, liftFrom float32
	soleYaw              [2]float32
	yawFrom, yawTo       float32
}

func spearWorldFoot(at p.Vec2, yaw float32, local point3) p.Vec2 {
	s, c := kingSin(yaw), kingCos(yaw)
	return at.Add(p.Vec2{X: local.X*c + local.Z*s, Y: local.Z*c - local.X*s})
}
func (gait spearGait) localFeet(e p.EnemyState, yaw float32) [2]point3 {
	s, c := kingSin(yaw), kingCos(yaw)
	var result [2]point3
	for i, world := range gait.feet {
		d := world.Sub(e.Position)
		result[i] = v3(d.X*c-d.Y*s, .126+gait.lift[i], d.X*s+d.Y*c)
	}
	return result
}
func (gait *spearGait) sampleSwing(tick float64) {
	if gait.swing < 0 {
		return
	}
	j := gait.swing
	u := float32(max(0, min(1, (tick-gait.swingStart)/max(.001, gait.swingEnd-gait.swingStart))))
	gait.feet[j] = gait.swingFrom.Add(gait.swingTo.Sub(gait.swingFrom).Mul(animStep(u)))
	arc := animSin(float32(math.Pi) * u)
	gait.lift[j] = gait.liftFrom*(1-animStep(u)) + gait.liftHeight*arc*arc
	gait.soleYaw[j] = walkAngle(gait.yawFrom + walkAngle(gait.yawTo-gait.yawFrom)*animStep(u))
	if u >= 1 {
		gait.feet[j] = gait.swingTo
		gait.lift[j] = 0
		gait.last = j
		gait.swing = -1
	}
}

func (g *PrimitiveGeometry) spearFeet(e p.EnemyState, a spearAction, tick float64, yaw float32) [2]point3 {
	if g.spearGaits == nil {
		g.spearGaits = make(map[p.EntityID]spearGait)
	}
	old, ok := g.spearGaits[e.ID]
	targets := spearFootTargets(e, a, tick)
	var goals [2]p.Vec2
	for i, foot := range targets {
		goals[i] = spearWorldFoot(e.Position, yaw, foot)
	}
	dt := tick - old.tick
	if !ok || dt < 0 || dt > 9 || e.Position.Distance(old.position) > 2.2 || dt == 0 && (old.state != a.state || old.start != a.start || old.position != e.Position || old.yaw != yaw) {
		old = spearGait{tick: tick, position: e.Position, yaw: yaw, state: a.state, start: a.start, feet: goals, goals: goals, soleYaw: [2]float32{yaw - .10, yaw + .10}, swing: -1, last: -1}
		g.spearGaits[e.ID] = old
		return old.localFeet(e, yaw)
	}
	// Main+shadow sampling the same buffered frame must not advance
	// either the step phase or the choice of supporting ankle twice.
	if dt == 0 {
		return old.localFeet(e, yaw)
	}
	v := e.Position.Sub(old.position).Mul(float32(p.TickRate / dt))
	speed := v.Length()
	motion := v.Normalize()
	gait := old
	gait.sampleSwing(tick)
	wasSwing := old.swing >= 0
	wind, n := config.SpearTiming(a.state)
	age := float32(tick - float64(a.start))
	push := n > 0 && (a.state == "spear_lunge" || a.state == "thrust") && age >= float32(wind-1) && age < float32(wind+n) && speed > .12
	if push && a.state == "spear_lunge" {
		// A 1.5m power lunge in eight ticks includes a toe-off.
		// Once the rear leg reaches its real extension, release it
		// into a brief airborne follow-through rather than dragging
		// a planted boot through a one-metre impossible leg stretch.
		for j := range gait.feet {
			behind := -gait.feet[j].Sub(e.Position).Dot(motion)
			if behind > .52 {
				excess := behind - .52
				gait.feet[j] = gait.feet[j].Add(motion.Mul(excess))
				gait.lift[j] = max(gait.lift[j], .12*animStep(excess/.16))
				if gait.swing == j {
					// Continue the same step from its attained airborne
					// position to a further reachable landing point.
					gait.swingFrom, gait.liftFrom, gait.yawFrom = gait.feet[j], gait.lift[j], gait.soleYaw[j]
					gait.swingStart = tick
					gait.swingEnd = max(tick+1, gait.swingEnd)
				}
			}
		}
	}
	if gait.swing >= 0 && speed < .10 && e.Velocity.Length() < .10 && gait.swingTo.Distance(goals[gait.swing]) > .36 {
		// The body stopped before the predicted landing. Settle the
		// still-airborne foot from its exact current position, rather
		// than snapping the supporting foot or gliding to an old goal.
		j := gait.swing
		gait.swingFrom, gait.swingTo = gait.feet[j], goals[j]
		gait.swingStart, gait.swingEnd = tick, tick+max(2, gait.swingEnd-tick)
		gait.liftFrom, gait.liftHeight, gait.yawFrom = gait.lift[j], .03, gait.soleYaw[j]
	}
	if gait.swing < 0 {
		threshold := float32(.16)
		rightAxis := p.Vec2{X: kingCos(yaw), Y: -kingSin(yaw)}
		lateral := motion.Dot(rightAxis)
		if abs32(lateral) > .65 && speed > .13 {
			threshold = .105
		}
		if speed < .13 {
			threshold = .072
		}
		if push {
			threshold = .14
		}
		errs := [2]float32{gait.feet[0].Distance(goals[0]), gait.feet[1].Distance(goals[1])}
		j := 0
		if errs[1] > errs[0] {
			j = 1
		}
		if gait.last == j && errs[1-j] > threshold*.78 {
			j = 1 - j
		}
		// Begin a lateral shuffle with the leg on the destination
		// side. Starting by crossing the trailing foot would delay
		// the first useful plant until the body was already past it.
		if abs32(lateral) > .65 && gait.last < 0 {
			if lateral > 0 {
				j = 1
			} else {
				j = 0
			}
		}
		// The shield-side lead foot begins the committed forward pass.
		if push && old.speed < .16 && errs[1] > .075 {
			j = 1
		}
		if gait.lift[1-j] > gait.lift[j]+.001 {
			j = 1 - j
		}
		if errs[j] > threshold || gait.lift[j] > .001 {
			// Put the threshold crossing on the buffered timeline even
			// when it occurs between display frames at 30/144 Hz.
			f := float32(1)
			prevErr := gait.feet[j].Distance(old.goals[j])
			if errs[j] > prevErr+.0001 {
				f = max(0, min(1, (threshold-prevErr)/(errs[j]-prevErr)))
			}
			begin := old.tick + dt*float64(f)
			if wasSwing {
				begin = max(begin, old.swingEnd)
			}
			begin = min(tick, begin)
			f = float32(max(0, min(1, (begin-old.tick)/dt)))
			goal := old.goals[j].Add(goals[j].Sub(old.goals[j]).Mul(f))
			duration := float64(3.0)
			lift := float32(.075)
			if speed > .13 {
				stride := float32(.60)
				if abs32(lateral) > .65 {
					stride = .42
				}
				duration = max(2.6, min(8, float64(stride/speed*p.TickRate)))
				travel := speed * float32(duration/p.TickRate)
				if push {
					beginAge := float32(begin - float64(a.start))
					travel = min(travel, max(0, config.SpearAdvance(a.state, beginAge+float32(duration))-config.SpearAdvance(a.state, beginAge)))
					duration = min(duration, max(2.6, float64(float32(wind+n)-beginAge+1)))
				}
				lead := min(float32(.28), .13+.035*speed)
				goal = goal.Add(motion.Mul(travel + lead))
				lift = .118
				if push {
					lift = .17
				}
			}
			// The trailing foot cannot jump across the supporting boot
			// during lateral pressure. Keep their order in actor space.
			right := p.Vec2{X: kingCos(yaw), Y: -kingSin(yaw)}
			separation := goal.Sub(gait.feet[1-j]).Dot(right)
			if j == 0 && separation > -.13 {
				goal = goal.Add(right.Mul(-.13 - separation))
			}
			if j == 1 && separation < .13 {
				goal = goal.Add(right.Mul(.13 - separation))
			}
			gait.swing, gait.swingFrom, gait.swingTo = j, gait.feet[j], goal
			gait.swingStart, gait.swingEnd = begin, begin+duration
			gait.liftFrom, gait.liftHeight = gait.lift[j], lift
			gait.yawFrom = gait.soleYaw[j]
			toe := float32(2*j-1) * .10
			if speed > .13 && !push {
				// Turn the lifting boot into a sidestep; the supporting boot
				// keeps its absolute yaw even as the shield tracks its target.
				toe += .52 * lateral
			}
			gait.yawTo = walkAngle(yaw + toe)
			gait.sampleSwing(tick)
		}
	}
	gait.tick, gait.position, gait.yaw, gait.state, gait.start, gait.goals, gait.speed = tick, e.Position, yaw, a.state, a.start, goals, speed
	g.spearGaits[e.ID] = gait
	return gait.localFeet(e, yaw)
}
