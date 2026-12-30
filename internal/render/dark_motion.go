package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

// This pose belongs to the presentation clock, including the depth pass.
// Position and impact timing always come from the interpolated simulation.
type darkMotion struct {
	tick                                 float64
	yaw, turn, walk, gait                float32
	lift, jaw, pitch, flex, wake, recoil float32
	pos                                  p.Vec2
	tip                                  point3
	tongue                               bool
}

func (g *PrimitiveGeometry) darkPose(e p.EnemyState, tick float64) darkMotion {
	if g.dark == nil {
		g.dark = make(map[p.EntityID]darkMotion)
	}
	old, ok := g.dark[e.ID]
	if ok && old.tick == tick {
		return old
	}
	dt := float32(tick - old.tick)
	valid := ok && dt > 0 && dt <= 10 && old.pos.Distance(e.Position) < 12
	d := e.Aim.Sub(e.Position)
	yaw := old.yaw
	if d.Length() > .05 {
		yaw = float32(math.Atan2(float64(d.X), float64(d.Y)))
	}
	pose := darkMotion{tick: tick, pos: e.Position, yaw: yaw, wake: 1}
	age := float32(max(0, tick-float64(e.PhaseTick)))
	u := lichFraction(tick, e.PhaseTick, e.ImpactTick)
	if e.ImpactTick > 0 {
		pose.lift = animStep(age / 7)
	}
	if e.State == "move" {
		pose.walk = min(1, e.Velocity.Length()/4)
	}
	if e.Kind == p.Mimic {
		t := undeadIdlePhase(tick * .14)
		pose.jaw = .95 + .074*animSin(t)
		switch e.State {
		case p.MimicPull:
			pose.jaw += .45 * animSin(u*math.Pi)
			pose.pitch = -.22 * animSin(u*math.Pi)
		case p.MimicReel:
			pose.jaw = 1.09
			pose.pitch = -.14
		case p.MimicBite:
			pose.jaw += .59*animStep(u*2.7) - 1.44*animStep((u-.56)/.38)
			pose.pitch = -.32*animSin(u*math.Pi) + .29*animStep((u-.55)/.4)
		case p.MimicSwallow:
			pose.jaw = .17 + .077*animSin(t*2.3)
			pose.flex = .3 * animSin(t*2.3)
		case p.MimicLeap:
			wind := float32(int64(e.ImpactTick) - int64(e.PhaseTick) - config.MimicAirTicks)
			pose.flex = animSin(math.Pi * min(1, age/max(1, wind)))
			pose.pitch = -.23 * pose.flex
			pose.jaw += .38 * animSin(u*math.Pi)
		case "move":
			if e.PhaseTick > 0 {
				pose.flex = .55 * animSin(math.Pi*min(1, age/6))
			}
		}
		if !valid && (e.State == p.MimicBite && e.ImpactTick == e.PhaseTick+config.MimicWakeTicks || e.State == "stunned") {
			pose.wake = animStep(age / 6)
			pose.yaw *= pose.wake
		}
	}
	if valid {
		pose.recoil = dt * 1.72
		blend := func(speed float32) float32 { return 1 - float32(math.Exp(float64(-speed*dt))) }
		smooth := func(a, b, rate float32) float32 { return a + (b-a)*blend(rate) }
		angle := float32(math.Remainder(float64(yaw-old.yaw), 2*math.Pi))
		limit := .33 * dt
		pose.yaw = old.yaw + max(-limit, min(limit, angle*blend(.34)))
		pose.turn = smooth(old.turn, max(-1, min(1, angle)), .28)
		pose.walk = smooth(old.walk, pose.walk, .33)
		pose.gait = old.gait
		if e.State == "move" && e.Velocity.Length() > .05 {
			pose.gait += old.pos.Distance(e.Position) * 2.71
		}
		pose.lift = smooth(old.lift, pose.lift, .41)
		pose.jaw = smooth(old.jaw, pose.jaw, .78)
		pose.pitch = smooth(old.pitch, pose.pitch, .6)
		pose.flex = smooth(old.flex, pose.flex, .72)
		pose.wake = min(1, old.wake+dt/6)
		pose.tip, pose.tongue = old.tip, old.tongue
	}
	g.dark[e.ID] = pose
	return pose
}

func (g *PrimitiveGeometry) gravePose(e p.EnemyState, tick float64) (darkMotion, float32, rl.Matrix, rl.Matrix) {
	p := g.darkPose(e, tick)
	t := undeadIdlePhase(tick*.113 + float64(e.ID))
	fall := float32(0)
	if e.Dead {
		fall = animStep(float32(tick-float64(e.PhaseTick)) / 29)
	}
	bob := .051*animSin(t) + .041*p.walk*animSin(p.gait*2)
	root := jointAt(worldPosition(e.Position, bob-.2*fall+.1*p.lift), p.yaw, -1.46*fall+.09*p.walk-.08*p.lift)
	staff := jointAt(v3(.53+.08*animSin(t*.71), 1.2+.051*animSin(t)+.44*p.lift, .41+.23*p.lift+.065*p.walk*animSin(p.gait)), .16*p.turn, -.12+.39*p.lift+.042*animSin(t))
	return p, t, root, staff
}
func (g *PrimitiveGeometry) graveSocket(e p.EnemyState, tick float64) point3 {
	_, _, root, staff := g.gravePose(e, tick)
	return jointPoint(rl.MatrixMultiply(staff, root), 0, 1.07, 0)
}
