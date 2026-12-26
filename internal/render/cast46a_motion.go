package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

// Casts and their areas are stamped with the current snapshot tick. SwarmTick
// interpolates the previous enemy snapshot and would put the hands behind.
func cast46Clock(s p.Snapshot) float64 {
	return float64(s.Tick) + float64(s.FrameOffset)*p.TickRate
}

func blendCast46(a, b cast46Key, t float32) cast46Key {
	return cast46Key{
		weapon: rvMix(a.weapon, b.weapon, t), free: rvMix(a.free, b.free, t),
		axis: rl.Vector3Normalize(rvMix(a.axis, b.axis, t)),
		turn: a.turn + (b.turn-a.turn)*t, lean: a.lean + (b.lean-a.lean)*t,
	}
}

// Model-space animation only. Never change the simulation position or camera.
const ironTravelTicks = 5

func ironTravel(ticks float32) float32 {
	u := min(float32(1), max(float32(0), ticks/ironTravelTicks))
	return 1 - (1-u)*(1-u)
}

func (c *cast46Pose) animate(a p.Area, h p.PlayerState, ticks float32) {
	tr := cast46Tracks[a.Skill]
	switch a.Skill {
	case p.ShieldBash:
		// Brace, drive the shoulder into the shield, recoil, then lower the arm.
		drive := swingEase(ticks / 2.5)
		c.weight = (.62 + .38*swingEase(ticks/1.5)) * (1 - swingEase((ticks-7)/8))
		c.k = blendCast46(tr.pickup, tr.strike, drive*(1-.64*swingEase((ticks-3)/5)))
	case p.IronStep:
		c.weight = (.74 + .26*swingEase(ticks/1.4)) * (1 - swingEase((ticks-10)/8))
		c.k = ironCutKey(ticks)
		if len(a.Path) > 0 && ticks < ironTravelTicks && !motion.reduced {
			// Use the original lane even when the network interpolator has already
			// advanced partway through it. Preserve subsequent movement at the exit.
			lane := a.Path[0].Sub(a.Center)
			if lane.Length() > .01 && h.Position.Distance(a.Path[0]) <= lane.Length()+.75 {
				desired := a.Center.Add(lane.Mul(ironTravel(ticks)))
				// The first network snapshot still interpolates from the old
				// position. Blend back to actual movement before landing.
				rest := h.Position.Sub(a.Path[0])
				along := min(float32(0), rest.Dot(lane)/lane.Dot(lane))
				settle := swingEase((ticks - p.SnapshotEvery) / (ironTravelTicks - p.SnapshotEvery))
				desired = desired.Add(rest.Sub(lane.Mul(along * (1 - settle))))
				c.offset = desired.Sub(h.Position)
			}
		}
	case p.SeraphDescent:
		// Lift on the first wing, guide the second, then drive the staff down.
		lift := ck(-.41, 1.81, .18, .43, 1.65, .31, -.23, .96, .16, -.21, -.087)
		open := ck(-.56, 1.62, .31, .59, 1.74, .19, -.38, .88, .25, .23, -.047)
		c.k = blendCast46(tr.pickup, lift, swingEase(ticks/12))
		c.k = blendCast46(c.k, open, swingEase((ticks-12)/12))
		c.k = blendCast46(c.k, tr.strike, swingEase((ticks-29)/7))
		c.weight = swingEase(ticks/5) * (1 - swingEase((ticks-38)/7))
	case p.PilgrimOil:
		c.k = blendCast46(tr.pickup, tr.strike, swingEase(ticks/5))
	case p.RoyalFalcon:
		c.k = blendCast46(tr.pickup, tr.strike, swingEase(ticks/4))
	case p.CenserSweep:
		// Keep the staff on the weapon side while the other hand swings the chain.
		angle := ticks/p.TickRate*6.9 - 1.6
		c.k.weapon = v3(-.48, 1.21, .19)
		c.k.axis = rl.Vector3Normalize(v3(-.34, .9, .28))
		c.k.free = v3(.28-.25*kingSin(angle), 1.44, .36+.19*kingCos(angle))
		c.k.turn = -.26 * kingCos(angle)
	}
}

// Brace on the shield side or land on the sword side. Fade back to the
// locomotion pose sampled this frame, including when moving through a cast.
func (c cast46Pose) stance() (plant, stride, lift, dip float32) {
	switch c.id {
	case p.ShieldBash:
		t := c.t * cast46Tracks[c.id].span
		plant = swingEase(t/2.5) * c.weight
		return plant, .23, .09 * kingSin(math.Pi*min(1, t/2.5)), .09 * plant
	case p.IronStep:
		t := c.t * cast46Tracks[c.id].span
		plant = swingEase(t/1.6) * c.weight
		step := min(float32(1), t/ironTravelTicks)
		return plant, -.35, .24 * kingSin(math.Pi*step), plant * (.11 + .085*kingSin(math.Pi*step))
	}
	return
}

func (c cast46Pose) brace(old [2][3]point3, ground float32) stompBody {
	plant, stride, lift, dip := c.stance()
	body := stompBody{plant: plant, shift: v3(0, -dip, 0), rotation: rl.QuaternionIdentity()}
	for i, leg := range old {
		sign := float32(1)
		if leg[0].X < old[1-i][0].X {
			sign = -1
		}
		hip := rvAdd(leg[0], body.shift)
		target := v3(.21*sign, ground, stride*sign)
		if stride*sign > 0 {
			target.Y += lift
		}
		foot := rvMix(leg[2], target, plant)
		knee := stompKnee(hip, foot, leg[0], leg[1], leg[2])
		body.legs[i] = [3]point3{hip, rvMix(leg[1], knee, plant), foot}
	}
	return body
}

func ironCutKey(ticks float32) cast46Key {
	tr := cast46Tracks[p.IronStep]
	// Sweep the blade in an arc instead of interpolating through the torso.
	u := swingEase((ticks - .45) / 4.85)
	k := blendCast46(tr.pickup, tr.strike, u)
	angle := -2.08 + 3.26*u
	k.axis = rl.Vector3Normalize(v3(kingSin(angle), .27-.57*u, kingCos(angle)))
	k.weapon.Z += .27 * kingSin(u*math.Pi)
	ready := ck(-.36, 1.13, .34, .41, 1.17, .23, -.37, .78, .45, -.08, .015)
	return blendCast46(k, ready, swingEase((ticks-6)/7))
}

func (c cast46Pose) root(base point3, yaw float32) (point3, float32) {
	if c.weight == 0 {
		return base, yaw
	}
	// Turn the feet along with the torso on off-axis casts.
	return rvAdd(base, worldPosition(c.offset, 0)), yaw + c.bearing(yaw)*swingEase(c.weight)
}

// Bend the elbow outward in the plane perpendicular to the upper arm's
// reach. An extended arm straightens, a close grip folds below the shoulder.
func castElbow46(shoulder, palm point3, side float32) point3 {
	reach := rl.Vector3Subtract(palm, shoulder)
	unit := rl.Vector3Normalize(reach)
	pole := v3(side*.74, -.86, -.56)
	bend := rl.Vector3Subtract(pole, rvScale(unit, rl.Vector3DotProduct(unit, pole)))
	depth := float32(math.Sqrt(float64(max(float32(.0025), .355*.355-.25*rl.Vector3LengthSqr(reach)))))
	return rvAdd(rvMix(shoulder, palm, .5), rvScale(rl.Vector3Normalize(bend), depth))
}

// Store attachments after posing the visible model. Matching the cast prevents
// an interrupted gesture from handing its sockets to the next skill.
type cast46Sockets struct {
	id        p.SkillID
	tick      uint64
	palm, tip point3
	weight    float32
}

func (f *skillFrame) recordCast46(c cast46Pose, palm, tip point3) {
	if c.weight <= 0 || f == nil {
		return
	}
	if f.castSockets == nil {
		f.castSockets = make(map[p.EntityID]cast46Sockets)
	}
	f.castSockets[c.owner] = cast46Sockets{c.id, c.tick, palm, tip, c.weight}
}
func (f *skillFrame) sockets46(a p.Area) (cast46Sockets, bool) {
	m, ok := f.castSockets[a.Owner]
	return m, ok && m.id == a.Skill && m.tick == a.CastTick
}
