package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

// Poses in metres in actor space (+Z forward, weapon to the left of the
// screen). They drive palms, not a second prop floating over the idle grip.
// Each gesture moves from pickup to release; the hips and planted feet stay
// entirely under the locomotion controller.
type cast46Key struct {
	weapon, free, axis point3
	turn, lean         float32
}
type cast46Track struct {
	class          p.ClassID
	span, contact  float32
	pickup, strike cast46Key
	bow            bool
}

func ck(wx, wy, wz, fx, fy, fz, ax, ay, az, turn, lean float32) cast46Key {
	return cast46Key{v3(wx, wy, wz), v3(fx, fy, fz), v3(ax, ay, az), turn, lean}
}

var cast46Tracks = map[p.SkillID]cast46Track{

	p.ShieldBash: {p.Guardian, 15, 2.0 / 15, ck(-.49, 1.08, -.06, .40, 1.16, .41, -.49, .77, -.32, .13, .025), ck(-.52, 1.01, -.14, .20, 1.21, .93, -.62, .50, -.45, -.5, .24), false},

	p.IronStep:      {p.Guardian, 18, 5.0 / 18, ck(-.51, 1.25, -.2, .39, 1.16, .32, -.84, .22, -.51, -.44, .15), ck(.06, 1.02, .64, .5, 1.12, -.06, .88, -.18, .44, .68, .18), false},
	p.Riposte:       {p.Guardian, 18, .54, ck(-.21, 1.24, .32, .32, 1.10, .26, .68, .70, .19, -.17, -.03), ck(-.02, 1.43, .36, .33, 1.14, .20, .63, .74, -.08, -.32, -.05), false},
	p.ChainGrasp:    {p.Guardian, 16, .47, ck(-.42, 1.1, .10, .17, 1.32, .68, -.46, .83, .25, .36, .085), ck(-.52, 1.05, .02, .38, 1.18, .06, -.53, .81, -.12, -.38, -.09), false},
	p.Earthsplitter: {p.Guardian, 17, 4.0 / 17, ck(-.22, 1.83, .07, .07, 1.67, .17, -.04, .91, -.45, -.22, -.065), ck(-.12, .91, .52, .08, 1.05, .38, .07, -.60, .79, .23, .145), false},
	p.LastBastion:   {p.Guardian, 24, .53, ck(-.28, 1.25, .25, .40, 1.23, .20, -.15, .88, .25, -.13, -.02), ck(-.29, 1.90, .13, .43, 1.32, .43, -.12, .98, .12, .19, -.035), false},
	p.HareTurn:      {p.Ranger, 12, .25, ck(-.32, 1.33, .31, .19, 1.34, .33, 0, 1, 0, -.17, 0), ck(-.42, 1.42, .51, .21, 1.40, .01, 0, 1, 0, -.31, -.095), true},
	p.Flintskip:     {p.Ranger, 14, .32, ck(-.29, 1.24, .23, .18, 1.34, .27, 0, 1, 0, .14, -.02), ck(-.37, 1.18, .56, .21, 1.31, .0, 0, 1, 0, -.22, .075), true},
	p.Wallpin:       {p.Ranger, 15, .36, ck(-.28, 1.38, .32, .17, 1.38, .30, 0, 1, 0, -.13, -.055), ck(-.39, 1.42, .60, .25, 1.42, -.01, 0, 1, 0, -.34, .09), true},
	p.QuarryBell:    {p.Ranger, 17, .41, ck(-.28, 1.49, .30, .18, 1.44, .32, 0, 1, 0, -.08, -.015), ck(-.35, 1.49, .53, .2, 1.47, .05, 0, 1, 0, -.25, .032), true},
	p.FletchingWind: {p.Ranger, 18, .39, ck(-.31, 1.09, .22, .11, 1.32, .29, -.48, .78, .26, -.32, -.025), ck(-.52, 1.04, .18, .69, 1.42, .23, -.53, .74, .24, .31, .075), false},
	p.RoyalFalcon:   {p.Ranger, 21, .44, ck(-.43, 1.05, .13, .22, 1.29, .17, -.41, .84, .21, -.19, -.045), ck(-.47, 1.02, .08, .51, 1.77, .44, -.45, .82, .22, .30, .07), false},
	p.SunNeedle:     {p.Cleric, 12, .29, ck(-.41, 1.32, -.06, .14, 1.24, .17, -.25, .91, -.25, -.24, -.05), ck(-.25, 1.34, .62, .34, 1.11, .08, -.10, .18, .97, .27, .11), false},
	p.CenserSweep:   {p.Cleric, 42, .59, ck(-.52, 1.22, .03, .19, 1.29, .16, -.90, .34, .24, -.49, -.035), ck(.00, 1.15, .50, .42, 1.23, -.02, .79, .04, .62, .54, .055), false},
	p.PilgrimOil:    {p.Cleric, 19, .51, ck(-.35, 1.39, .12, .10, 1.26, .30, -.24, .94, .18, -.21, 0), ck(-.11, 1.41, .38, .17, 1.12, .54, .58, -.38, .71, .22, .07), false},
	p.JudgmentBell:  {p.Cleric, 26, 16.0 / 26, ck(-.30, 1.79, .09, .19, 1.50, .19, -.10, .98, -.12, -.15, -.065), ck(-.29, 1.12, .45, .12, 1.16, .52, -.11, .41, .91, .23, .09), false},
	p.VotiveThread:  {p.Cleric, 22, .55, ck(-.10, 1.28, .34, .10, 1.30, .37, -.24, .89, .26, -.19, 0), ck(-.56, 1.40, .17, .48, 1.34, .48, -.46, .86, .21, .26, -.045), false},
	p.SeraphDescent: {p.Cleric, 45, 36.0 / 45, ck(-.29, 1.18, .33, .2, 1.14, .24, -.26, .78, .49, .12, .04), ck(-.29, .94, .52, .24, 1.10, .54, -.10, .32, .94, .25, .16), false},
}

type cast46Pose struct {
	id                            p.SkillID
	owner                         p.EntityID
	tick                          uint64
	offset                        p.Vec2
	k                             cast46Key
	t, weight, bowTime, direction float32
	aimed, bow                    bool
}

// These are contact-confirmed hitscans, not attacks with a windup. As
// with Holy Fire, enter at release; the visible action is recoil and
// recovery. Do not nock a second arrow after the target has taken damage.
func instantCast46(id p.SkillID) bool {
	switch id {
	case p.HareTurn, p.Flintskip, p.Wallpin, p.QuarryBell, p.SunNeedle:
		return true
	}
	return false
}
func playerCast46(s p.Snapshot, h p.PlayerState) (out cast46Pose) {
	if h.Dead || h.AttackPending || h.StunnedUntil > frameTime(s) || h.ID == 0 {
		return
	}
	clock := cast46Clock(s)
	var latest uint64
	for _, dash := range s.Dashes {
		if dash.EntityID == h.ID && clock >= float64(dash.StartTick) && clock-float64(dash.StartTick) < 5 {
			return
		}
	}
	for i := range s.Areas {
		a := &s.Areas[i]
		tr, ok := cast46Tracks[a.Skill]
		if !ok || a.Owner != h.ID || tr.class != h.Class || a.CastTick < latest {
			continue
		}
		if cast46Secondary(*a) {
			continue
		}
		if a.Skill == p.Riposte && a.StrongFinal {
			tr = cast46Tracks[p.IronStep]
		}
		span := tr.span
		if a.Until > 0 {
			span = min(span, a.Until*p.TickRate-float32(a.CastTick))
		}
		age := float32(clock - float64(a.CastTick))
		if age < 0 || age >= span || span <= 0 {
			continue
		}
		t := age / span
		// The strike consumes a narrow portion of the gesture, followed by a
		// longer, eased recovery. Spell pose never holds for the life of a zone.
		u := swingEase((t - .10) / max(.08, tr.contact-.10))
		entry := swingEase(t / .13)
		instant := instantCast46(a.Skill) || (a.Skill == p.Riposte && a.StrongFinal)
		if instant {
			// Carry momentum from contact into a small asymmetric recoil.
			u = 1 - .33*swingEase(t/.48)
			entry = .88 + .12*swingEase(age/1.5)
		} else if a.Skill == p.ChainGrasp {
			// Leave the hook hand extended until the chain attaches (+4), then
			// draw the elbow back as the server reels the target home (+10).
			u = swingEase((age - 4) / 6)
			entry = .80 + .20*swingEase(age/1.5)
		}
		k := blendCast46(tr.pickup, tr.strike, u)
		release := tr.contact
		bowTime := .5 * t / release
		if t > release {
			bowTime = .5 + .5*(t-release)/(1-release)
		}
		if instant {
			bowTime = .505 + .495*t
		}
		out = cast46Pose{id: a.Skill, owner: h.ID, tick: a.CastTick, k: k, t: t, weight: entry * (1 - swingEase((t-max(release, .5))/(1-max(release, .5)))), bowTime: bowTime, direction: float32(math.Atan2(float64(a.Direction.X), float64(a.Direction.Y))), aimed: a.Direction.Length() > .1, bow: tr.bow}
		out.animate(*a, h, age)
		latest = a.CastTick
	}
	return
}
func (c cast46Pose) bearing(yaw float32) float32 {
	if !c.aimed {
		return 0
	}
	// Do not clip a sidestep or a snap-aim to the last locomotion
	// heading: the chain, arrow and blade use the confirmed cast bearing.
	return walkAngle(c.direction - yaw)
}
func (c cast46Pose) target(q point3, yaw float32, mirror bool) point3 {
	if mirror {
		q.X = -q.X
	}
	a := c.bearing(yaw)
	co, si := kingCos(a), kingSin(a)
	return v3(q.X*co+q.Z*si, q.Y, q.Z*co-q.X*si)
}
func (c cast46Pose) shift(q point3, shoulderY float32, yaw float32) point3 {
	if c.weight == 0 {
		return q
	}
	a := (c.bearing(yaw)*.65 + c.k.turn) * c.weight
	co, si := kingCos(a), kingSin(a)
	return v3(q.X*co+q.Z*si, q.Y, q.Z*co-q.X*si+c.k.lean*c.weight*max(0, (q.Y-.77)/max(.15, shoulderY-.77)))
}

// Rotate the actual attached mesh around its translated grip. Keep the
// original roll rather than reconstructing a basis that flips at vertical.
func cast46Equipment(old rl.Matrix, hand, axis point3, weight float32) rl.Matrix {
	origin := rl.Vector3Transform(point3{}, old)
	up := rl.Vector3Normalize(rl.Vector3Subtract(rl.Vector3Transform(v3(0, 1, 0), old), origin))
	rot := rl.QuaternionSlerp(rl.QuaternionIdentity(), rl.QuaternionFromVector3ToVector3(up, rl.Vector3Normalize(axis)), weight)
	m := rl.MatrixMultiply(old, rl.MatrixTranslate(-origin.X, -origin.Y, -origin.Z))
	m = rl.MatrixMultiply(m, rl.MatrixTranspose(rl.QuaternionToMatrix(rot)))
	return rl.MatrixMultiply(m, rl.MatrixTranslate(hand.X, hand.Y, hand.Z))
}

// Only these server areas repurpose their cast clock for a later autonomous
// event. Keep the original gesture (not the area/VFX) just through recovery.
// Do not reconstruct a gesture for a peer who joined on the return flight.
func cast46Secondary(a p.Area) bool {
	switch a.Skill {
	case p.QuarryBell:
		return a.StrongFinal
	case p.LastBastion:
		return a.StrongFinal || len(a.Path) > 0
	case p.PilgrimOil:
		return a.VolleyCount > 0
	case p.FletchingWind:
		return len(a.Path) > 2
	case p.RoyalFalcon:
		return a.VolleyCount == 2
	}
	return false
}
func (f *skillFrame) observeCasts46(s, prev p.Snapshot) {
	if s.Training.Epoch != prev.Training.Epoch || s.RunID != prev.RunID || s.Tick < prev.Tick {
		f.castHistory = nil
	}
	now := cast46Clock(s)
	for owner, a := range f.castHistory {
		if now >= float64(a.CastTick)+float64(cast46Tracks[a.Skill].span) {
			delete(f.castHistory, owner)
		}
	}
	for _, a := range s.Areas {
		if a.Skill != p.RoyalFalcon && a.Skill != p.QuarryBell && a.Skill != p.FletchingWind && a.Skill != p.LastBastion && a.Skill != p.PilgrimOil {
			continue
		}
		if cast46Secondary(a) || now >= float64(a.CastTick)+float64(cast46Tracks[a.Skill].span) {
			continue
		}
		if old, ok := f.castHistory[a.Owner]; ok && old.CastTick > a.CastTick {
			continue
		}
		if f.castHistory == nil {
			f.castHistory = make(map[p.EntityID]p.Area)
		}
		a.Path = nil // keep the initial gesture after a passive trigger rewrites the area
		f.castHistory[a.Owner] = a
	}
}
func (f *skillFrame) actorCast46(h p.PlayerState) cast46Pose {
	s := f.snapshot
	fresh := playerCast46(s, h)
	cached, ok := f.castHistory[h.ID]
	if !ok || (fresh.id != "" && fresh.tick >= cached.CastTick) {
		return fresh
	}
	s.Areas = []p.Area{cached}
	return playerCast46(s, h)
}
