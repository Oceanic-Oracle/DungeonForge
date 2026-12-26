package render

import (
	"math"

	p "dungeonforge/internal/protocol"
)

// Heroes in a twin-stick game look and aim independently of their motion.
// A true travelling step with a turning pelvis is preferable to cycling a
// tiny side-shuffle whenever the cursor happens to be perpendicular.
// One foot supports in world space while the other travels to its next
// contact. Steps follow distance, not speed or mouse-angle animation time.
const (
	heroWalkWidth    = float32(.157)
	heroHalfCycle    = float32(.84)
	heroWalkLift     = float32(.15)
	heroWalkMaxReach = float32(.73)
)

type heroWalkStep struct {
	active, settling             bool
	index                        int
	distance, length             float32
	start, goal, direction       p.Vec2
	startYaw, goalYaw, startLift float32
}

func travelYaw(v p.Vec2) float32 {
	return float32(math.Atan2(float64(v.X), float64(v.Y)))
}
func walkSide(yaw float32) p.Vec2 {
	return p.Vec2{X: kingCos(yaw), Y: -kingSin(yaw)}
}
func walkForward(yaw float32) p.Vec2 {
	return p.Vec2{X: kingSin(yaw), Y: kingCos(yaw)}
}
func advanceWalkAngle(from, to, limit float32) float32 {
	return walkAngle(from + max(-limit, min(limit, walkAngle(to-from))))
}

func (w *groundWalk) resetHero(id p.EntityID, tick float64, at p.Vec2, yaw float32, dead bool) {
	*w = groundWalk{hero: true, ready: true, tick: tick, at: at, heading: yaw, cycle: .24 + .5*float64(id%2)}
	w.heroNext = int(id % 2)
	if dead {
		return
	}
	w.weight = 1
	for i := range w.sole {
		w.plant[i] = at.Add(walkSide(yaw).Mul(float32(2*i-1) * heroWalkWidth))
		w.sole[i], w.soleYaw[i], w.plantYaw[i] = w.plant[i], yaw, yaw
	}
}

// A straight lateral run uses the travel axis, not the aim axis. On/near
// the perpendicular boundary retain whichever forward/backward polarity
// is already being used, instead of flipping the hips each frame.
func (w *groundWalk) heroHeading(dir p.Vec2, aim float32) float32 {
	travel := travelYaw(dir)
	dot := walkForward(aim).Dot(dir)
	if dot > .40 {
		return travel
	}
	if dot < -.40 {
		return walkAngle(travel + math.Pi)
	}
	if abs32(walkAngle(travel-w.heading)) > math.Pi*.5 {
		return walkAngle(travel + math.Pi)
	}
	return travel
}

// A fast cursor turn must not move the hip sockets to the wrong side of
// the two planted feet. Rotate as contacts permit, with the next swing
// planning its landing a little farther into the desired turn.
func (w *groundWalk) constrainHeroPelvis() {
	sep := w.sole[1].Sub(w.sole[0])
	length := sep.Length()
	if length < .001 {
		return
	}
	mid := travelYaw(sep) - math.Pi*.5
	limit := float32(math.Acos(float64(min(float32(1), float32(.055)/length))))
	w.heading = walkAngle(mid + max(-limit, min(limit, walkAngle(w.heading-mid))))
}

// A landing stays within the new body's stride rather than being pushed
// arbitrarily far by a support foot that points in an old direction.
func (w *groundWalk) heroLanding(at, dir p.Vec2, aim, remaining float32, index int) (p.Vec2, float32) {
	target := w.heroHeading(dir, aim)
	nextYaw := advanceWalkAngle(w.heading, target, 1.08)
	sign := float32(2*index - 1)
	side := walkSide(nextYaw)
	future := at.Add(dir.Mul(remaining))
	goal := future.Add(dir.Mul(heroHalfCycle * .43)).Add(side.Mul(sign * heroWalkWidth))
	support := w.plant[1-index]
	if sep := goal.Sub(support).Dot(side) * sign; sep < .23 {
		goal = goal.Add(side.Mul(sign * (.23 - sep)))
	}
	if offset := goal.Sub(future); offset.Length() > .53 {
		goal = future.Add(offset.Normalize().Mul(.53))
	}
	return goal, nextYaw
}

func (w *groundWalk) planHeroStep(at, dir p.Vec2, aim, length float32, index int) {
	goal, nextYaw := w.heroLanding(at, dir, aim, length, index)
	w.heroStep = heroWalkStep{active: true, index: index, length: length, start: w.sole[index], goal: goal, direction: dir, startYaw: w.soleYaw[index], goalYaw: nextYaw, startLift: w.height[index]}
	w.swing[index] = true
	w.swing[1-index] = false
	w.height[1-index] = 0
}

// A support foot has a finite stride. Cut the current swing short if a
// turn would otherwise drag the grounded leg farther than its reach. The
// existing progress is retained: never reset the airborne leg on a cut.
func (w *groundWalk) limitHeroStep(at, dir p.Vec2) {
	step := &w.heroStep
	from := at.Sub(w.plant[1-step.index])
	along := from.Dot(dir)
	disc := along*along + heroWalkMaxReach*heroWalkMaxReach - from.Dot(from)
	limit := max(float32(.035), -along+float32(math.Sqrt(float64(max(float32(0), disc)))))
	step.length = min(step.length, step.distance+limit)
}

// Steer the same swing to a fresh landing, preserving its distance clock.
// A sustained zigzag therefore cannot hold one foot in the air forever.
func (w *groundWalk) steerHeroStep(at, dir p.Vec2, aim, distance float32) {
	step := &w.heroStep
	steer := min(float32(1), distance/.36)
	mixed := step.direction.Mul(1 - steer).Add(dir.Mul(steer))
	if mixed.Length() > .08 {
		step.direction = mixed.Normalize()
	} else {
		step.direction = dir
	}
	left := max(float32(0), step.length-step.distance)
	goal, yaw := w.heroLanding(at, step.direction, aim, left, step.index)
	// Use the measured position, not the filtered direction, when contact
	// happens within this sample. Its forecast is then known exactly.
	if left <= distance {
		goal, yaw = w.heroLanding(at.Add(dir.Mul(left)), step.direction, aim, 0, step.index)
	}
	step.goal, step.goalYaw = goal, yaw
}

// Finish the lifted foot on the floor, then adjust the other foot if the
// hero has stopped/turned. A planted sole does not slide back into an idle
// clip. There is no moving-step cadence for stationary cursor changes.
func (w *groundWalk) settleHero(at p.Vec2, aim, seconds float32) {
	w.heading = advanceWalkAngle(w.heading, aim, seconds*7)
	w.constrainHeroPelvis()
	if !w.heroStep.active || !w.heroStep.settling {
		i := w.heroNext
		if w.heroStep.active {
			i = w.heroStep.index
		}
		plannedYaw := advanceWalkAngle(w.heading, aim, 1.08)
		rest := func(j int) p.Vec2 { return at.Add(walkSide(plannedYaw).Mul(float32(2*j-1) * heroWalkWidth)) }
		if !w.heroStep.active && w.sole[1-i].Distance(rest(1-i)) > w.sole[i].Distance(rest(i)) {
			i = 1 - i
		}
		if w.sole[i].Distance(rest(i)) < .035 && abs32(walkAngle(plannedYaw-w.soleYaw[i])) < .16 && w.height[i] < .001 {
			return
		}
		w.heroStep = heroWalkStep{active: true, settling: true, index: i, length: .22, start: w.sole[i], goal: rest(i), startYaw: w.soleYaw[i], goalYaw: plannedYaw, startLift: w.height[i]}
	}
	w.moveHeroFoot(seconds*.98, heroWalkLift*.46)
	w.constrainHeroPelvis()
}

func (w *groundWalk) moveHeroFoot(distance, lift float32) {
	step := &w.heroStep
	index := step.index
	before := animStep(step.distance / step.length)
	step.distance = min(step.length, step.distance+distance)
	t := step.distance / step.length
	k := animStep(t)
	if step.settling {
		w.sole[index] = step.start.Add(step.goal.Sub(step.start).Mul(k))
		w.soleYaw[index] = walkAngle(step.startYaw + walkAngle(step.goalYaw-step.startYaw)*k)
	} else {
		f := min(float32(1), (k-before)/max(float32(.000001), 1-before))
		// Limit the correction in physical metres. A late steering update
		// cannot teleport a foot at contact, even on a shortened swing.
		delta := step.goal.Sub(w.sole[index]).Mul(f)
		if limit := distance * 3.0; delta.Length() > limit {
			delta = delta.Normalize().Mul(limit)
		}
		w.sole[index] = w.sole[index].Add(delta)
		w.soleYaw[index] = advanceWalkAngle(w.soleYaw[index], step.goalYaw, distance*4.5)
	}
	arc := animSin(t * math.Pi)
	w.height[index] = step.startLift*(1-k) + lift*arc*arc
	w.swing[index] = true
	if step.distance >= step.length-.00001 {
		// Land where the sole actually arrived. Reaching a newly retargeted
		// ideal point is optional; finishing the contact is mandatory.
		w.plant[index], w.plantYaw[index] = w.sole[index], w.soleYaw[index]
		w.height[index], w.swing[index] = 0, false
		w.heroNext = 1 - index
		w.heroStep = heroWalkStep{}
	}
}

// Use the same sample for depth/shadows/colour; a duplicate frame is a no-op.
// Actual rendered motion (not requested movement) advances contacts. Cast
// offsets or weapon bearing do not become extra steps.
func (w *groundWalk) sampleHero(id p.EntityID, tick float64, at, velocity p.Vec2, aim float32, dead bool) {
	dt := tick - w.tick
	delta := at.Sub(w.at)
	dist := delta.Length()
	if !w.ready || !w.hero || dead || w.weight == 0 || dt < 0 || dt > 9 || dist > 1.6 || (dt > 0 && dist > float32(dt/p.TickRate)*12+.09) {
		w.resetHero(id, tick, at, aim, dead)
		return
	}
	if dt == 0 {
		return
	}
	start := w.at
	w.tick, w.at = tick, at
	seconds := float32(dt / p.TickRate)
	if dist < .00001 || (velocity.Length() < .08 && dist < .04) {
		w.heroWasMoving = false
		w.settleHero(at, aim, seconds)
		return
	}
	dir := delta.Normalize()
	// Turn at a physically reasonable rate. An aim change never changes
	// step length, nor rotates the currently supporting boot.
	heading := w.heroHeading(dir, aim)
	w.heading = advanceWalkAngle(w.heading, heading, seconds*8.5)
	w.constrainHeroPelvis()
	if !w.heroWasMoving || w.heroStep.settling {
		index := w.heroNext
		if w.heroStep.active {
			index = w.heroStep.index
		}
		w.planHeroStep(start, dir, aim, .43, index)
	}
	w.heroWasMoving = true
	remaining := dist
	for remaining > .00001 {
		if !w.heroStep.active {
			w.planHeroStep(start, dir, aim, heroHalfCycle, w.heroNext)
		}
		w.limitHeroStep(start, dir)
		used := min(remaining, w.heroStep.length-w.heroStep.distance)
		w.steerHeroStep(start, dir, aim, used)
		w.moveHeroFoot(used, heroWalkLift)
		w.constrainHeroPelvis()
		remaining -= used
		start = start.Add(dir.Mul(used))
		w.cycle += float64(used / (2 * heroHalfCycle))
	}
}
