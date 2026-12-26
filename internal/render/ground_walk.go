package render

import (
	"math"

	p "dungeonforge/internal/protocol"
)

// Independent distance clocks, not animation seconds multiplied by the current
// speed. During stance store the contact in *world* space: a sidestep or a turn
// of the upper body does not spin a planted sole around the character.
type groundWalk struct {
	dash                dashLean // pose overlay only; never moves a saved foot plant
	hero, heroWasMoving bool
	heroStep            heroWalkStep
	heroNext            int
	tick                float64
	ready               bool
	at                  p.Vec2
	cycle               float64
	weight              float32
	plant               [2]p.Vec2
	sole                [2]p.Vec2
	height              [2]float32
	swing               [2]bool
	heading             float32
	soleYaw, plantYaw   [2]float32
}

func walkAngle(x float32) float32 { return float32(math.Remainder(float64(x), 2*math.Pi)) }
func stepUnit(c float64) float32  { return float32(c - math.Floor(c)) }

// cycleLength is a complete pair of steps in metres. speed changes cadence
// without changing the continuous phase. Different rigs keep their proportions.
func (w *groundWalk) sample(id p.EntityID, tick float64, at, velocity p.Vec2, yaw, width, cycleLength, clearance float32) {
	dt := tick - w.tick
	delta := at.Sub(w.at)
	dist := delta.Length()
	if !w.ready || dt < 0 || dt > 9 || dist > 1.6 || (dt > 0 && dist > float32(dt/p.TickRate)*12+.09) {
		*w = groundWalk{tick: tick, at: at, ready: true, heading: yaw, cycle: .24 + .5*float64(id%2)}
		for j := range w.plant {
			w.soleYaw[j], w.plantYaw[j] = yaw, yaw
			w.plant[j] = spearWorldFoot(at, yaw, v3(float32(2*j-1)*width, 0, 0))
		}
		w.sole = w.plant
		return
	}
	if dt == 0 {
		return
	}
	w.tick, w.at = tick, at
	gain := min(float32(1), float32(dt)*.26)
	if dist < .00001 || velocity.Length() < .08 {
		w.weight = max(0, w.weight-gain)
		if w.weight == 0 {
			w.heading = yaw
			for i := range w.plant {
				w.soleYaw[i], w.plantYaw[i] = yaw, yaw
				w.plant[i] = spearWorldFoot(at, yaw, v3(float32(2*i-1)*width, 0, 0))
			}
			w.sole, w.swing, w.height = w.plant, [2]bool{}, [2]float32{}
			w.cycle = .24 + .5*float64(id%2)
		}
		return
	}
	w.weight = min(1, w.weight+gain)
	dir := delta.Normalize()
	// Turn the LOWER body partway into a strafe, but keep the torso aiming.
	// In reverse both boots still point roughly toward the opponent.
	diff := walkAngle(float32(math.Atan2(float64(dir.X), float64(dir.Y))) - yaw)
	if diff > math.Pi*.5 {
		diff = math.Pi - diff
	} else if diff < -math.Pi*.5 {
		diff = -math.Pi - diff
	}
	target := yaw + max(float32(-1.16), min(float32(1.16), diff))
	w.heading = walkAngle(w.heading + walkAngle(target-w.heading)*min(float32(1), float32(dt)*.30))
	// A lateral shuffle has a shorter reach than a forward run.
	side := p.Vec2{X: kingCos(w.heading), Y: -kingSin(w.heading)}
	lateral := abs32(side.Dot(dir))
	width += .043 * abs32(dir.Dot(p.Vec2{X: kingCos(yaw), Y: -kingSin(yaw)}))
	cycleLength *= 1 - .19*lateral
	const duty float32 = .51
	// A shuffle must not send the left boot through the right leg.
	// Shorten the crossing component until the hips have turned into travel.
	if lateral > .05 {
		cycleLength = min(cycleLength, (2*width-.035)/(duty*lateral))
	}
	w.cycle += float64(dist / cycleLength)
	for i := range w.sole {
		u := stepUnit(w.cycle + float64(i)*.5)
		rest := at.Add(side.Mul(float32(2*i-1) * width))
		if u < duty {
			if w.swing[i] {
				// Contact may have happened between paint frames.
				w.plantYaw[i] = w.heading
				w.plant[i] = rest.Add(dir.Mul((duty*.5 - u) * cycleLength))
			}
			w.sole[i], w.swing[i], w.height[i], w.soleYaw[i] = w.plant[i], false, 0, w.plantYaw[i]
			continue
		}
		t := (u - duty) / (1 - duty)
		landing := rest.Add(dir.Mul((1 - u + duty*.5) * cycleLength))
		k := animStep(t)
		w.soleYaw[i] = walkAngle(w.plantYaw[i] + walkAngle(w.heading-w.plantYaw[i])*k)
		w.sole[i] = w.plant[i].Add(landing.Sub(w.plant[i]).Mul(k))
		// Zero vertical velocity at contact and at toe-off.
		arc := animSin(t * math.Pi)
		w.height[i], w.swing[i] = clearance*arc*arc, true
	}
}

func (w *groundWalk) local(i int, at p.Vec2, yaw, ground float32) point3 {
	foot, height := w.dash.foot(w, i, at, ground)
	d := foot.Sub(at)
	s, c := kingSin(yaw), kingCos(yaw)
	return v3(d.X*c-d.Y*s, height, d.X*s+d.Y*c)
}

func (g *PrimitiveGeometry) walkFor(id p.EntityID) *groundWalk {
	if g.walks == nil {
		g.walks = make(map[p.EntityID]*groundWalk)
	}
	if g.walks[id] == nil {
		g.walks[id] = new(groundWalk)
	}
	return g.walks[id]
}

// Retain the old upper-body pose and solve just the articulated lower body.
// The knee pole points along the leg heading (not toward the camera or cursor).
func walkKnee(hip, ankle point3, reach, heading float32) point3 {
	line := vsubWalk(ankle, hip)
	dist := max(float32(.001), float32(math.Sqrt(float64(line.X*line.X+line.Y*line.Y+line.Z*line.Z))))
	axis := v3(line.X/dist, line.Y/dist, line.Z/dist)
	s, c := kingSin(heading), kingCos(heading)
	dot := axis.X*s + axis.Z*c
	pole := v3(s-axis.X*dot, -axis.Y*dot, c-axis.Z*dot)
	n := max(float32(.001), float32(math.Sqrt(float64(pole.X*pole.X+pole.Y*pole.Y+pole.Z*pole.Z))))
	// Equal segments prevent a side bias in the same rig. At the generous
	// contact extremes keep a small knee bend instead of inverting the leg.
	h := max(float32(.04), float32(math.Sqrt(float64(max(float32(0), reach*reach*.25-dist*dist*.25)))))
	return v3(hip.X+line.X*.5+pole.X*h/n, hip.Y+line.Y*.5+pole.Y*h/n, hip.Z+line.Z*.5+pole.Z*h/n)
}
func vsubWalk(a, b point3) point3 { return v3(a.X-b.X, a.Y-b.Y, a.Z-b.Z) }

// Leg sockets for the block models, in local space. Keep this independent
// of their stylized upper body and of the fake height used for the torso.
func blockLeg(w *groundWalk, base point3, yaw float32, i int, width float32) (hip, knee, foot point3, bootYaw float32) {
	sign := float32(2*i - 1)
	hip = v3(sign*.16, .7, 0)
	neutral := v3(sign*.16, width*.7, 0)
	foot = neutral
	var heading float32
	bootYaw = yaw
	if w != nil && w.weight > 0 {
		heading = walkAngle(w.heading-yaw) * w.weight
		if w.hero {
			hip.X, hip.Z = sign*.16*kingCos(heading), -sign*.16*kingSin(heading)
		}
		goal := w.local(i, p.Vec2{X: base.X, Y: base.Z}, yaw, neutral.Y)
		foot = v3(neutral.X+(goal.X-neutral.X)*w.weight, neutral.Y+(goal.Y-neutral.Y)*w.weight, neutral.Z+(goal.Z-neutral.Z)*w.weight)
		bootYaw = yaw + walkAngle(w.soleYaw[i]-yaw)*w.weight
	}
	knee = walkKnee(hip, foot, .72, heading)
	return
}
