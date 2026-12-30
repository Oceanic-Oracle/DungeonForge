package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const lichStaffGemHeight = .875

type lichGesture struct {
	hover, lean, twist, headPitch, headYaw, robe, glow, jaw float32
	force, ward, fury                                       float32
	bank, windX, windZ                                      float32
	staff, free, staffAxis                                  point3
	freeYaw, freePitch                                      float32
}

func lichTime(s protocol.Snapshot) float64 {
	if s.SwarmTick > 0 {
		return s.SwarmTick
	}
	return float64(s.Tick) + float64(s.FrameOffset)*protocol.TickRate
}

func lichIdlePose(t float32) lichGesture {
	// One coherent slow breathing rhythm, with a little follow-through
	// in the free claw. The head anticipates the real target below,
	// rather than continuously scanning to a random sine wave.
	breath := kingSin(t * 2.15)
	return lichGesture{
		hover: .15 + .045*breath, lean: .035 + .012*breath,
		twist: .025 * kingSin(t*1.65), headYaw: .018 * kingSin(t*1.3),
		robe: .1 + .028*breath, glow: .23 + .018*breath,
		staff:     v3(-.57, 1.48+.024*breath, .24),
		free:      v3(.56, 1.33+.032*kingSin(t*2.15+.65), .22),
		staffAxis: rl.Vector3Normalize(v3(-.075, 1, -.072)), freeYaw: .23, freePitch: .27,
	}
}

func blendLich(a, b lichGesture, weight float32) lichGesture {
	if weight <= 0 {
		return a
	}
	if weight >= 1 {
		return b
	}
	t := easeKing(weight)
	return lichGesture{
		hover: mixKing(a.hover, b.hover, t), lean: mixKing(a.lean, b.lean, t), twist: mixKing(a.twist, b.twist, t),
		headPitch: mixKing(a.headPitch, b.headPitch, t), headYaw: mixKing(a.headYaw, b.headYaw, t),
		robe: mixKing(a.robe, b.robe, t), glow: mixKing(a.glow, b.glow, t), jaw: mixKing(a.jaw, b.jaw, t),
		force: mixKing(a.force, b.force, t), ward: mixKing(a.ward, b.ward, t), fury: mixKing(a.fury, b.fury, t),
		bank: mixKing(a.bank, b.bank, t), windX: mixKing(a.windX, b.windX, t), windZ: mixKing(a.windZ, b.windZ, t),
		staff: rl.Vector3Lerp(a.staff, b.staff, t), free: rl.Vector3Lerp(a.free, b.free, t),
		staffAxis: rl.Vector3Normalize(rl.Vector3Lerp(a.staffAxis, b.staffAxis, t)),
		freeYaw:   mixKing(a.freeYaw, b.freeYaw, t), freePitch: mixKing(a.freePitch, b.freePitch, t),
	}
}

// Specific contacts share the same rig and exact staff/palm attachments.
// Spell cues shape the whole silhouette, not just a colored floor marker.
func lichCastContact(rest lichGesture, action protocol.LichAction) lichGesture {
	p := rest
	p.glow += .60
	p.robe += .22
	p.jaw += .09
	p.force = 1
	switch action {
	case protocol.LichVolley:
		p.lean, p.twist = .22, .17
		p.staff, p.free = v3(-.48, 1.53, .58), v3(.60, 1.42, .42)
		p.staffAxis, p.freeYaw, p.freePitch = v3(.18, .16, .97), .23, -.05
		p.headPitch, p.jaw = .045, .12
	case protocol.LichCurse:
		p.lean, p.twist = .14, -.20
		p.staff, p.free = v3(-.57, 1.59, .25), v3(.42, 1.8, .78)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.11, .96, .20), -.2, -.24
		p.headPitch, p.jaw = .07, .16
	case protocol.LichTeleport:
		p.lean, p.twist, p.hover = -.15, 0, rest.hover+.18
		p.staff, p.free = v3(-.35, 1.72, .29), v3(.25, 1.77, .39)
		p.staffAxis, p.freeYaw, p.freePitch = v3(.12, 1, -.15), -.45, -.50
		p.glow += .25
		p.robe += .32
	case protocol.LichSummon, protocol.LichRaise, protocol.LichCrystals:
		p.lean, p.twist, p.hover = -.12, -.10, rest.hover+.10
		p.staff, p.free = v3(-.54, 1.91, .21), v3(.70, 1.76, .42)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.19, 1, .07), .28, -.70
		p.headPitch, p.jaw = -.17, .14
	case protocol.LichDrain:
		p.lean, p.twist = .22, -.14
		p.staff, p.free = v3(-.54, 1.62, .41), v3(.37, 1.68, .84)
		p.staffAxis, p.freeYaw, p.freePitch = v3(.02, .83, .55), -.09, -.12
		p.glow += .24
		p.jaw = .20
	case protocol.LichPrisonCast:
		// The open tracking claw snaps inwards to close the bone
		// ribs; the staff follows through toward the locked site.
		p.lean, p.twist = .19, -.16
		p.staff, p.free = v3(-.62, 1.55, .40), v3(.28, 1.52, .47)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.12, .76, .64), -.68, .25
		p.jaw = .18
		p.robe += .14
	case protocol.LichReap:
		p.lean, p.twist, p.hover = -.16, .12, rest.hover+.22
		p.staff, p.free = v3(-.95, 1.94, .30), v3(.95, 1.91, .30)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.78, .60, .18), .85, -.48
		p.headPitch = -.16
		p.glow += .42
		p.robe += .34
		p.jaw = .31
	case protocol.LichGrasp:
		// The empty claw commands the bone hand with a pronounced
		// forward thrust before the travelling grip is hauled back.
		p.lean, p.twist = .25, -.19
		p.staff, p.free = v3(-.64, 1.54, .20), v3(.31, 1.68, .87)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.16, .98, .06), -.28, .24
		p.jaw, p.glow = .19, p.glow+.17
	case protocol.LichThread:
		// Both arms open a conduit through the chest. The staff is
		// held raised and steadied; it never becomes a fake melee hit.
		p.lean, p.twist = -.09, .08
		p.staff, p.free = v3(-.70, 1.84, .23), v3(.67, 1.73, .45)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.25, .95, .16), .32, -.37
		p.jaw, p.robe = .18, p.robe+.18
	case protocol.LichCollapse:
		p.lean, p.twist, p.hover = -.18, 0, rest.hover+.16
		p.staff, p.free = v3(-.57, 1.98, .24), v3(.65, 1.98, .32)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.13, 1, .10), .31, -.94
		p.robe += .30
		p.headPitch, p.jaw = -.25, .24
	default:
		return rest
	}
	p.staffAxis = rl.Vector3Normalize(p.staffAxis)
	return p
}

// A cast begins with a recognisable, deliberately opposite anticipation:
// drawing the staff back, curling the open claw in, or lowering both arms.
// This extra travel is in the rig, never in the simulated boss position.
func lichCastLoad(rest, contact lichGesture, action protocol.LichAction) lichGesture {
	p := contact
	p.hover = rest.hover + .025
	p.glow = rest.glow + .20
	p.robe = rest.robe + .06
	p.jaw = .035
	p.force = .22
	switch action {
	case protocol.LichVolley:
		p.lean, p.twist = -.12, -.18
		p.staff, p.free = v3(-.58, 1.40, -.06), v3(.37, 1.51, .29)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.13, .92, -.40), -.25, -.25
	case protocol.LichCurse:
		p.lean, p.twist = -.045, .12
		p.staff, p.free = v3(-.55, 1.49, .19), v3(.25, 1.67, .30)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.19, .97, -.08), -.73, -.52
		p.headPitch = -.08
	case protocol.LichTeleport:
		p.lean, p.twist = .17, -.08
		p.hover = max(.035, rest.hover-.075)
		p.staff, p.free = v3(-.36, 1.43, .23), v3(.27, 1.45, .26)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.13, .96, .18), -.62, -.28
		p.headPitch = .12
	case protocol.LichSummon, protocol.LichRaise, protocol.LichCrystals:
		p.lean, p.twist = .13, .06
		p.staff, p.free = v3(-.54, 1.30, .32), v3(.43, 1.31, .45)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.18, .76, .58), -.18, .38
		p.headPitch = .20
	case protocol.LichDrain:
		// The beam is sustained: reach out quickly, then hold the
		// connection before the final wrench. Do not pull back a staff
		// while its beam is still charging.
		p = contact
		p.lean -= .10
		p.staff.Z -= .09
		p.free.Z -= .13
		p.freePitch = .18
		p.staffAxis = v3(-.09, .91, .40)
		p.glow = rest.glow + .39
		p.force = .58
	case protocol.LichPrisonCast:
		// Track with a recognisably raised, open claw, rather than
		// already closing it while the target can still be aimed.
		p.lean, p.twist = -.09, .08
		p.staff, p.free = v3(-.61, 1.66, .25), v3(.63, 1.82, .58)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.20, .96, .16), .32, -.38
		p.headPitch = -.035
	case protocol.LichReap:
		p.lean, p.twist = .24, -.25
		p.hover = max(.045, rest.hover-.075)
		p.staff, p.free = v3(-.32, 1.44, .35), v3(.23, 1.40, .40)
		p.staffAxis, p.freeYaw, p.freePitch = v3(.10, .95, .30), -.54, -.17
		p.headPitch = .20
	case protocol.LichGrasp:
		p.lean, p.twist = -.13, .14
		p.staff, p.free = v3(-.51, 1.56, .14), v3(.63, 1.92, .05)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.11, .98, -.10), .36, -.72
		p.headPitch = -.08
	case protocol.LichThread:
		p.lean, p.twist = .15, -.08
		p.staff, p.free = v3(-.39, 1.54, .25), v3(.25, 1.57, .37)
		p.staffAxis, p.freeYaw, p.freePitch = v3(.06, .98, .19), -.65, -.27
		p.headPitch = .12
	case protocol.LichCollapse:
		p.lean, p.twist = .20, -.10
		p.staff, p.free = v3(-.48, 1.36, .34), v3(.44, 1.35, .39)
		p.staffAxis, p.freeYaw, p.freePitch = v3(-.14, .77, .60), -.15, .41
		p.headPitch = .21
	}
	p.staffAxis = rl.Vector3Normalize(p.staffAxis)
	return p
}

// Each cue has three parts: anticipate, a readable loaded silhouette, and
// one quick release timed against the existing authoritative impact tick.
// Using the fractional buffered clock makes even the eleven-tick teleport
// just as continuous at 30 Hz and 144 Hz, while the actual snap stays exact.
func lichCastTiming(action protocol.LichAction) (loaded, release float32) {
	switch action {
	case protocol.LichDrain:
		return .28, .76
	case protocol.LichTeleport:
		return .42, .61
	case protocol.LichVolley:
		return .51, .69
	case protocol.LichReap, protocol.LichCollapse:
		return .51, .69
	case protocol.LichGrasp:
		return .56, .71
	case protocol.LichThread:
		return .54, .68
	default:
		return .55, .71
	}
}

// The phase reveal ramps against a stamped server tick. A new cast or
// recovery never resets it, and phase III starts from the fully established
// phase II posture. A late-joining/synthetic snapshot with no stamp shows
// the established phase rather than keeping the Lich permanently dormant.
func lichPhaseIntensity(s protocol.Snapshot) (ward, fury float32) {
	k := s.Lich
	if k == nil || k.Phase <= 1 {
		return 0, 0
	}
	amount := float32(1)
	if k.PhaseStart != 0 {
		amount = easeKing(float32(lichTime(s)-float64(k.PhaseStart)) / 18)
	}
	if k.Phase == 2 {
		return amount, 0
	}
	return 1, amount
}

// Escalate the *same* rig: levitate higher, spread the articulated arms,
// and let the mantle and supernatural seams respond to each exertion. All
// transforms remain continuous and native to the model. The real ground
// position, collision body and spell direction are never modified.
func lichPhaseGesture(p lichGesture, s protocol.Snapshot) lichGesture {
	ward, fury := lichPhaseIntensity(s)
	p.ward, p.fury = ward, fury
	t := float32(lichTime(s) / protocol.TickRate)
	p.hover += ward*(.10+.018*kingSin(t*2.7)) + fury*(.13+.025*kingSin(t*3.4))
	p.lean += .024*ward + .055*fury*(1-.65*p.force)
	p.headPitch += .025 * fury * (1 - .8*p.force)
	p.twist += .035 * fury * kingSin(t*2.2)
	p.jaw += .025*ward + .055*fury*(.45+.55*p.force)
	p.robe += .11*ward + .22*fury + .12*p.force*fury
	p.glow += .17*ward + .20*fury + .19*p.force*ward + .27*p.force*fury
	p.staff.X -= .038*ward + .055*fury
	p.staff.Y += .045*ward + .042*fury
	p.free.X += .065*ward + .105*fury
	p.free.Y += .075*ward + .085*fury
	p.free.Z += .035*ward + .048*fury
	return p
}

// A volley series is one sustained firing posture, not three unrelated
// casts that all lower the staff between shots. The server stamps each
// individual windup/recover; a short inter-shot recovery ends in the
// exact braced frame that the next follow-up begins in.
func lichVolleyReady(rest lichGesture) lichGesture {
	p := rest
	p.lean, p.twist = .08, -.08
	p.staff, p.free = v3(-.57, 1.52, .23), v3(.48, 1.52, .34)
	p.staffAxis = rl.Vector3Normalize(v3(.08, .70, .70))
	p.freeYaw, p.freePitch = .17, -.15
	p.jaw, p.glow, p.force = .075, rest.glow+.31, .35
	p.robe += .13
	return p
}

func lichGraspFinish(rest lichGesture) lichGesture {
	p := lichCastContact(rest, protocol.LichGrasp)
	p.lean, p.twist = -.14, .13
	p.free = v3(.32, 1.44, .27)
	p.freeYaw, p.freePitch = -.68, -.28
	p.staff = v3(-.60, 1.57, .18)
	p.staffAxis = rl.Vector3Normalize(v3(-.13, .98, -.09))
	p.force, p.glow, p.jaw = .34, rest.glow+.27, .10
	return p
}

func lichThreadHold(rest lichGesture) lichGesture {
	p := lichCastContact(rest, protocol.LichThread)
	p.lean, p.twist = .06, .04
	p.staff, p.free = v3(-.63, 1.73, .24), v3(.65, 1.60, .46)
	p.staffAxis = rl.Vector3Normalize(v3(-.19, .96, .20))
	p.force, p.glow, p.jaw = .49, rest.glow+.36, .10
	return p
}

func lichWindup(rest lichGesture, action protocol.LichAction, t float32) lichGesture {
	contact := lichCastContact(rest, action)
	load := lichCastLoad(rest, contact, action)
	loaded, release := lichCastTiming(action)
	if t < loaded {
		return blendLich(rest, load, t/loaded)
	}
	if t < release {
		return load
	}
	return blendLich(load, contact, (t-release)/(1-release))
}

// The shell opens on a bowed figure. Unfold the arms and lift the robe
// with the wings while the body is visible, then settle into idle.
func lichArrivalGesture(rest lichGesture, u float32) lichGesture {
	if u >= 1 {
		return rest
	}
	gather := rest
	gather.hover = .035
	gather.lean, gather.twist, gather.headPitch = .29, -.06, .24
	gather.staff, gather.free = v3(-.35, 1.42, .18), v3(.27, 1.49, .27)
	gather.staffAxis = rl.Vector3Normalize(v3(.09, .98, -.10))
	gather.freeYaw, gather.freePitch = -.65, -.24
	gather.glow, gather.robe = rest.glow+.09, .07
	open := rest
	open.hover, open.lean, open.headPitch = rest.hover+.65, -.19, -.19
	open.staff, open.free = v3(-.97, 1.94, .30), v3(1.02, 1.96, .29)
	open.staffAxis = rl.Vector3Normalize(v3(-.44, .91, .13))
	open.freeYaw, open.freePitch = .48, -.48
	open.glow, open.robe, open.force, open.jaw = rest.glow+.69, .65, .95, .24
	b := (u - lichArrivalBurst) / (1 - lichArrivalBurst)
	if b < .34 {
		return blendLich(gather, open, b/.34)
	}
	return blendLich(open, rest, (b-.46)/.54)
}

func lichBaseGesture(s protocol.Snapshot) lichGesture {
	tick := lichTime(s)
	rest := lichIdlePose(float32(tick / protocol.TickRate))
	k := s.Lich
	if k != nil && k.Action == protocol.LichIntro {
		return lichArrivalGesture(rest, lichFraction(tick, k.IntroStart, k.IntroEnd))
	}
	if k == nil || k.Action == protocol.LichIdle || k.Action == protocol.LichGlide {
		return rest
	}
	duration := float64(k.End) - float64(k.Start)
	t := float32((tick - float64(k.Start)) / max(1, duration))
	t = max(0, min(1, t))
	if k.Action == protocol.LichRecover {
		if k.Contact == 0 && k.LastAction == protocol.LichDrain && duration >= config.LichDrainInterruptRecover {
			// An interrupted drain is not a successful release. Fold
			// the reaching hand back to the ribs; its beam is cut on
			// the same authoritative tick. A normal failed cast still
			// finishes the attempted gesture continuously below.
			flinch := rest
			flinch.lean = -.19
			flinch.twist = .12
			flinch.headPitch = -.24
			flinch.free = v3(.28, 1.58, .22)
			flinch.staff = v3(-.44, 1.52, .23)
			flinch.staffAxis = rl.Vector3Normalize(v3(-.21, 1, -.16))
			flinch.glow = .10
			flinch.robe += .14
			return blendLich(flinch, rest, min(1, t*1.6))
		}
		contact := lichCastContact(rest, k.LastAction)
		if k.LastAction == protocol.LichGrasp {
			contact = lichGraspFinish(rest)
		}
		if k.LastAction == protocol.LichThread {
			contact = lichThreadHold(rest)
		}
		end := rest
		if k.LastAction == protocol.LichVolley && k.Phase >= 2 && k.Contact != 0 && duration == float64(config.LichVolleyBurstRecover(k.Phase)) {
			end = lichVolleyReady(rest)
		}
		hold, recoil := float32(.07), float32(.82)
		if k.LastAction == protocol.LichReap {
			// Hold the open arms while the outward blade leaves the
			// caster, then fold back before the next attack.
			hold, recoil = .22, .72
		}
		return blendLich(contact, end, (t-hold)/recoil)
	}
	if k.Action == protocol.LichPrisonCast && k.PrisonLock > k.Start && k.PrisonLock < k.End {
		contact := lichCastContact(rest, k.Action)
		track := lichCastLoad(rest, contact, k.Action)
		lock := float64(k.PrisonLock)
		if tick < lock {
			return blendLich(rest, track, float32((tick-float64(k.Start))/max(1, lock-float64(k.Start))))
		}
		// Hold the open claw for a beat on the stamped lock, then
		// close once at the real impact. No retargeting in this span.
		progress := float32((tick - lock) / max(1, float64(k.End)-lock))
		return blendLich(track, contact, (progress-.12)/.88)
	}
	if k.Action == protocol.LichGrasp {
		release, finish := float64(k.Start+config.LichGraspWindupTicks(k.Phase)), float64(k.End)
		if k.Hand != nil {
			release, finish = float64(k.Hand.Release), float64(k.Hand.Finish)
		}
		if tick < release {
			return lichWindup(rest, k.Action, float32((tick-float64(k.Start))/max(1, release-float64(k.Start))))
		}
		return blendLich(lichCastContact(rest, k.Action), lichGraspFinish(rest), float32((tick-release)/max(1, finish-release)))
	}
	if k.Action == protocol.LichThread {
		active := float64(k.Start + config.LichThreadWindupTicks(k.Phase))
		if k.Thread != nil {
			active = float64(k.Thread.Active)
		}
		if tick < active {
			return lichWindup(rest, k.Action, float32((tick-float64(k.Start))/max(1, active-float64(k.Start))))
		}
		return blendLich(lichCastContact(rest, k.Action), lichThreadHold(rest), float32((tick-active)/7))
	}
	contact := lichCastContact(rest, k.Action)
	load := lichCastLoad(rest, contact, k.Action)
	loaded, release := lichCastTiming(k.Action)
	if t < loaded {
		start := rest
		if k.Action == protocol.LichVolley && k.Phase >= 2 && duration == float64(config.LichTempo(k.Phase, config.LichVolleyFollowTicks)) {
			start = lichVolleyReady(rest)
		}
		return blendLich(start, load, t/loaded)
	}
	if t < release {
		return load
	}
	return blendLich(load, contact, (t-release)/(1-release))
}

func lichGestureAt(s protocol.Snapshot) lichGesture {
	return lichPhaseGesture(lichBaseGesture(s), s)
}

type lichRigPose struct {
	root, body, hood, staff, free, grasp rl.Matrix
	shoulder, elbow, wrist               [2]point3
	gesture                              lichGesture
	fade                                 float32
}

func lichFacing(e protocol.EnemyState, k *protocol.LichState) float32 {
	d := e.Aim.Sub(e.Position)
	if k != nil && k.ID == e.ID && k.Direction.Length() > .001 {
		// The sampled Aim is a unit world-space vector from the actor.
		// It may briefly turn toward the committed cast direction. A raw
		// or synthetic snapshot without that vector uses Direction.
		dynamic := k.Action == protocol.LichGlide || k.Action == protocol.LichThread || k.Action == protocol.LichIdle || k.Action == protocol.LichRecover
		if l := d.Length(); l < .001 || !dynamic && (l < .95 || l > 1.05) {
			d = k.Direction
		}
	}
	return float32(math.Atan2(float64(d.X), float64(d.Y)))
}

// Motion is expressed in the actor's current local frame, not in the
// direction of the spell or a looping walk cycle. A backward glide leans
// backward, a strafe banks laterally, and both cloth and held staff trail
// actual velocity. The root position remains precisely authoritative.
func lichLivingMotion(p lichGesture, e protocol.EnemyState, s protocol.Snapshot, yaw float32) lichGesture {
	forward := protocol.Vec2{X: kingSin(yaw), Y: kingCos(yaw)}
	right := protocol.Vec2{X: forward.Y, Y: -forward.X}
	v := e.Velocity.Mul(1 / max(float32(5.5), e.Velocity.Length()))
	x, z := v.Dot(right), v.Dot(forward)
	speed := v.Length()
	p.windX, p.windZ = x, z
	weight := 1 - .35*p.force
	p.lean += .31 * z * weight
	p.bank += .32 * x * weight
	p.robe += .18 * speed
	p.hover += .028 * speed
	p.staff.X -= x * .09 * weight
	p.staff.Z -= z * .12 * weight
	p.free.X -= x * .10 * weight
	p.free.Z -= z * .18 * weight
	p.free.Y += .10 * speed * weight
	p.staffAxis = rl.Vector3Normalize(rl.Vector3Add(p.staffAxis, v3(-x*.22, 0, -z*.24)))
	p.freeYaw -= .18 * x * weight
	// Look at the actual selected living hero. The cross product is
	// continuous even if a hero crosses exactly behind the head; no
	// +/-pi head snap, and the locked spell's main aim is unchanged.
	id := e.TargetID
	gaze := float32(1)
	if s.Lich != nil {
		if s.Lich.TargetID != 0 {
			id = s.Lich.TargetID
		}
		if s.Lich.Action == protocol.LichPrisonCast && s.Lich.PrisonLock > 0 {
			gaze *= 1 - easeKing(float32(lichTime(s)-float64(s.Lich.PrisonLock)+3)/3)
		} else if s.Lich.Action == protocol.LichRecover && s.Lich.LastAction == protocol.LichPrisonCast && s.Lich.PrisonLock > 0 {
			gaze *= easeKing(float32(lichTime(s)-float64(s.Lich.Start)) / 5)
		}
	}
	if id != 0 {
		for _, h := range s.Players {
			if h.ID != id || h.Dead {
				continue
			}
			d := h.Position.Sub(e.Position).Normalize()
			p.headYaw += d.Dot(right) * .34 * (1 - .6*p.force) * gaze
			p.headPitch += max(0, d.Dot(forward)) * .065 * (1 - p.force) * gaze
			break
		}
	}
	// A moving conduit responds to the actual anchor on either side.
	// The connection itself is still through the fixed chest socket.
	if s.Lich != nil && s.Lich.Action == protocol.LichThread && s.Lich.Thread != nil {
		k := s.Lich.Thread
		w := easeKing(float32(lichTime(s)-float64(k.Start)) / 9)
		// Fade the extra steering near normal channel completion so
		// the stationary recovery begins from the same scaffold pose.
		w *= easeKing(float32(float64(k.End)-lichTime(s)) / 7)
		d := k.Position.Sub(e.Position).Normalize()
		p.twist += d.Dot(right) * .13 * w
		p.free.Z += d.Dot(forward) * .12 * w
		p.freeYaw += d.Dot(right) * .28 * w
	}
	// Confirmed contacts cause a subtle physical recoil, not a second
	// impact flash. The response has a continuous attack and decay,
	// and a bounded sum prevents many small hits from ragdolling the
	// caster or moving the real hit/collision root.
	var recoil protocol.Vec2
	for _, h := range s.Hits {
		if h.TargetID != e.ID || h.Damage <= 0 {
			continue
		}
		age := float32(lichTime(s) - float64(h.Tick) + float64(max(0, min(1, h.BossLead))))
		if age < 0 || age >= 7.5 {
			continue
		}
		d := h.Incoming
		if d.Length() < .001 && h.Sword != nil {
			d = h.Sword.Direction
		}
		if d.Length() < .001 {
			d = forward.Mul(-1)
		}
		gain := min(float32(1), max(float32(.22), h.Damage/36))
		gain *= easeKing(age/1.4) * easeKing((7.5-age)/6.1)
		recoil = recoil.Add(d.Normalize().Mul(gain))
	}
	if size := recoil.Length(); size > .001 {
		recoil = recoil.Mul(1 / max(float32(1), size))
		xr, zr := recoil.Dot(right), recoil.Dot(forward)
		p.bank += .13 * xr
		p.lean += .14 * zr
		p.twist += .065 * xr
		p.headPitch -= .055 * recoil.Length()
		p.staff.X += .045 * xr
		p.staff.Z += .05 * zr
		p.free.X += .055 * xr
		p.free.Z += .065 * zr
	}
	return p
}

func buildLichPose(e protocol.EnemyState, s protocol.Snapshot) lichRigPose {
	p := lichGestureAt(s)
	yaw := lichFacing(e, s.Lich)
	if !e.Dead {
		p = lichLivingMotion(p, e, s, yaw)
	}
	fade, sink, drop := float32(0), float32(0), float32(0)
	if e.Dead {
		fade = easeKing(float32(lichTime(s)-float64(e.PhaseTick)) / 54)
		sink = easeKing(fade * 1.55)
		drop = .98 * sink
		p.hover *= 1 - sink
		p.lean += 1.08 * sink
		p.twist += .30 * sink
		p.headPitch += .36 * sink
		p.staff = rl.Vector3Lerp(p.staff, v3(-.68, .25, .44), sink)
		p.staffAxis = rl.Vector3Normalize(rl.Vector3Lerp(p.staffAxis, v3(-.86, .09, -.51), sink))
		p.free = rl.Vector3Lerp(p.free, v3(.47, .24, .38), sink)
		p.glow *= 1 - fade
		p.ward *= 1 - fade
		p.fury *= 1 - fade
		p.force *= 1 - fade
		p.robe += .38 * sink
	}
	root := modelTransform(worldPosition(e.Position, p.hover), v3(1, 1, 1), yaw)
	body := jointAt(v3(0, 1.47-drop, 0), p.twist, p.lean)
	body = rl.MatrixMultiply(rl.MatrixRotateZ(p.bank), body)
	hood := jointAt(jointPoint(body, 0, .43, .012), p.twist*.4+p.headYaw, p.lean*.36+p.headPitch)
	hood = rl.MatrixMultiply(rl.MatrixRotateZ(p.bank*.36), hood)
	rig := lichRigPose{root: root, body: body, hood: hood, gesture: p, fade: fade}
	for j, side := range []float32{-1, 1} {
		a := jointPoint(body, side*.395, .235, -.014)
		goal := p.free
		if j == 0 {
			goal = p.staff
		}
		elbow, wrist := bentLimb(a, goal, v3(side*.8, -.68, -.15), .42, .47)
		rig.shoulder[j], rig.elbow[j], rig.wrist[j] = a, elbow, wrist
	}
	rig.staff = kingAxis(rig.wrist[0], p.staffAxis, 1, 1)
	rig.grasp = rig.staff
	rig.free = jointAt(rig.wrist[1], p.freeYaw, p.freePitch)
	return rig
}

// Model/VFX contract: these are precisely the transformed gem, open
// palm, and pendant sockets used by the color and shadow render passes.
func lichCastSockets(s protocol.Snapshot, e protocol.EnemyState) (staff, freeHand, core point3) {
	rig := buildLichPose(e, s)
	world := func(m rl.Matrix, v point3) point3 {
		return rl.Vector3Transform(v, rl.MatrixMultiply(m, rig.root))
	}
	return world(rig.staff, v3(0, lichStaffGemHeight, .012)),
		world(rig.free, v3(0, 0, .19)), world(rig.body, v3(0, -.095, .449))
}

type lichPartDraw func(part int, world rl.Matrix, glow, spec float32, tint color.RGBA)

func drawLich(g *PrimitiveGeometry, e protocol.EnemyState, s protocol.Snapshot, scene *StylizedScene) {
	if e.Kind != protocol.Lich && e.Kind != protocol.LichCrystal && e.Kind != protocol.LichPrison {
		return
	}
	if e.Dead && e.Kind != protocol.Lich {
		return
	}
	if e.Kind == protocol.Lich && s.Lich == nil && !e.Dead {
		return
	}
	mode := 0
	if scene == nil {
		mode = 1
	}
	kit := &g.lich[mode]
	if kit[0].VertexCount == 0 {
		for i, b := range carveLich(mode == 1) {
			kit[i] = b.upload()
		}
	}
	shadow := scene != nil && scene.shadowPass
	if scene != nil && !shadow {
		scene.setInt("useNormalMap", 0)
		scene.setFloat("actorLight", 1)
		defer scene.setFloat("actorLight", 0)
		defer scene.setFloat("swarmGlow", 0)
	}
	material := g.material
	if scene != nil {
		material = scene.materials[materialRoyal]
		if shadow {
			material = scene.depthMaterial
		}
	}
	if !shadow {
		defer func() { material.GetMap(rl.MapDiffuse).Color = rl.White }()
		if scene == nil {
			defer rl.SetShaderValue(g.shader, g.skullGlow, []float32{0}, rl.ShaderUniformFloat)
		}
	}
	draw := func(part int, world rl.Matrix, glow, spec float32, tint color.RGBA) {
		if tint.A == 0 || (shadow && tint.A < 220) {
			return
		}
		if !shadow {
			material.GetMap(rl.MapDiffuse).Color = tint
			if scene != nil {
				scene.setFloat("swarmGlow", glow)
				scene.setFloat("specularStrength", spec)
			} else {
				rl.SetShaderValue(g.shader, g.skullGlow, []float32{glow}, rl.ShaderUniformFloat)
			}
		}
		rl.DrawMesh(kit[part], material, world)
		if scene != nil {
			scene.drawCalls++
			if shadow {
				scene.shadowDraws++
			}
		}
	}
	t := float32(lichTime(s) / protocol.TickRate)
	if e.Kind == protocol.LichCrystal {
		base := modelTransform(worldPosition(e.Position, 0), v3(1, 1, 1), 0)
		jewel := modelTransform(worldPosition(e.Position, .07*kingSin(t*3.1+float32(e.ID%7))), v3(1, 1, 1), .65*t)
		draw(lichCrystalBase, base, .06, .48, rl.White)
		draw(lichCrystalGem, jewel, .60+.09*kingSin(t*5+.4), .30, rl.White)
		return
	}
	if e.Kind == protocol.LichPrison {
		drawLichPrison(e, lichTime(s), shadow, draw)
		return
	}
	alpha := lichArrivalOpacity(s)
	if alpha <= .002 || shadow && alpha < .86 {
		return
	}
	if !shadow && alpha < .995 {
		// The forming body is spectral. Let the room's drawn mist
		// remain visible through it until the opaque reveal.
		rl.DrawRenderBatchActive()
		rl.DisableDepthMask()
		defer rl.EnableDepthMask()
	}
	rig := buildLichPose(e, s)
	if rig.fade >= 1 {
		return
	}
	p := rig.gesture
	white := rl.White
	if alpha < 1 {
		white = color.RGBA{R: uint8(mixKing(171, 255, alpha)), G: uint8(mixKing(112, 255, alpha)), B: 255, A: uint8(255 * alpha)}
	}
	if e.Dead {
		white.A = uint8(float32(white.A) * (1 - rig.fade))
	}
	world := func(m rl.Matrix) rl.Matrix { return rl.MatrixMultiply(m, rig.root) }
	body := func(part int, m rl.Matrix, glow, spec float32) { draw(part, world(m), glow, spec, white) }
	// Both fans share the torso pivot with the mantle. The lower vanes
	// follow the upper ones a fraction of a beat later.
	for j, side := range []float32{-1, 1} {
		for row := range 2 {
			wing := rl.MatrixMultiply(lichWingMatrix(p, t, side, row), rig.body)
			body(lichPinionLeft+j+2*row, wing, .06, .37)
			if !shadow {
				tint := color.RGBA{R: 255, G: uint8(mixKing(255, 87, p.fury)), B: 255, A: white.A}
				pulse := .32 + .17*p.ward + .19*p.fury + .41*p.force + .09*kingSin(t*3.1-float32(row))
				draw(lichPinionLightLeft+j+2*row, world(wing), pulse, .16, tint)
			}
		}
	}
	// Loose outer robe panels flare in independent rhythms. The pelvis
	// and root never play a running gait: the hem floats above the floor.
	for i := 0; i < 10; i++ {
		a := float32(i) * 2 * math.Pi / 10
		f := kingSin(t*3.0 + a*2.7)
		origin := jointPoint(rig.body, .255*kingSin(a), -.32, .195*kingCos(a))
		length := .95 + .065*kingSin(a*3+.4)
		trail := -(p.windX*kingSin(a) + p.windZ*kingCos(a))
		flare := .08 + .14*p.robe + .09*p.ward + .12*p.fury + .20*p.force + (.04+.02*p.ward+.025*p.fury)*f + .30*trail
		flare = max(.025, flare)
		angle := a + (.055+.045*p.fury)*kingSin(t*2.2+a)
		if e.Dead {
			length *= 1 - .72*rig.fade
			flare += .35 * rig.fade
		}
		part := lichPanelLong
		if i%3 == 1 {
			part = lichPanelShort
		} else if i%3 == 2 {
			part = lichPanelLining
		}
		panel := jointAt(origin, angle, -flare)
		body(part, rl.MatrixMultiply(rl.MatrixScale(1+.08*p.robe, length, 1), panel), .045, .12)
	}
	// Pivot at the sewn collar, rather than tearing the cloth attachment
	// from the shoulders when a shock of magic lifts the rear mantle.
	capePitch := .04*kingSin(t*2.1) + .095*p.ward + .13*p.fury + .30*p.force + .38*p.windZ
	cape := rl.MatrixMultiply(rl.MatrixTranslate(0, -.24, .25), rl.MatrixRotateX(-capePitch))
	cape = rl.MatrixMultiply(cape, rl.MatrixRotateY(-.40*p.windX))
	cape = rl.MatrixMultiply(cape, rl.MatrixTranslate(0, .24, -.25))
	body(lichCape, rl.MatrixMultiply(cape, rig.body), .035, .12)
	body(lichBody, rig.body, .03, .14)
	body(lichRibs, rig.body, .035, .32)
	body(lichMantle, rig.body, .05, .16)
	// Match the flare of the front panel even when the torso leans back.
	pitch := .065 + .14*p.robe + .09*p.ward + .12*p.fury + .20*p.force - .30*p.windZ
	stole := jointAt(jointPoint(rig.body, 0, -.116, .378), .055*kingSin(t*2.7), -max(.06, pitch+.038*kingSin(t*2.4)))
	body(lichTabard, stole, .15, .23)
	body(lichInsignia, rig.body, p.glow+.35, .29)
	// Skeletal jaw opens around its hinge, not an arbitrary floating head.
	body(lichHood, rig.hood, .045, .16)
	body(lichSkull, rig.hood, .04, .31)
	jaw := rl.MatrixMultiply(rl.MatrixTranslate(0, -.14, -.125), rl.MatrixRotateX(-p.jaw))
	jaw = rl.MatrixMultiply(jaw, rl.MatrixTranslate(0, .14, .125))
	body(lichJaw, rl.MatrixMultiply(jaw, rig.hood), .05, .31)
	body(lichEyes, rig.hood, .62+p.glow*.24+.20*p.fury, .18)
	for j := range 2 {
		a, elbow, hand := rig.shoulder[j], rig.elbow[j], rig.wrist[j]
		d := rl.Vector3Subtract(elbow, a)
		body(lichSleeve, kingAxis(a, d, rl.Vector3Length(d), 1), .04, .17)
		d = rl.Vector3Subtract(hand, elbow)
		body(lichForearm, kingAxis(elbow, d, rl.Vector3Length(d), 1), .045, .34)
	}
	body(lichGrip, rig.grasp, .06, .34)
	body(lichClaw, rig.free, .06, .32)
	body(lichStaff, rig.staff, .07, .65)
	body(lichStaffGem, rig.staff, .55+p.glow*.48, .31)

	if shadow {
		return
	}
	// The native flame meshes grow from the same sockets and hems. A
	// secondary set warms to amethyst in the last phase. This gives a
	// distinct silhouette from overhead without a ring or global aura.
	// The palette stays on the flames, never recolouring armor or bones.
	wispTint := func(alpha float32) color.RGBA {
		return color.RGBA{R: 255, G: uint8(mixKing(255, 90, p.fury)), B: 255, A: uint8(float32(white.A) * min(1, max(0, alpha)))}
	}
	wisp := func(at point3, yaw, pitch float32, size point3, alpha float32) {
		m := rl.MatrixMultiply(rl.MatrixScale(size.X, size.Y, size.Z), jointAt(at, yaw, pitch))
		tint := wispTint(alpha)
		draw(lichWisp, world(m), .47+p.glow*.4, .1, tint)
		draw(lichWispCore, world(m), .72+p.glow*.43, .11, tint)
	}
	for i := 0; i < 3; i++ {
		a := t*1.45 + float32(i)*2*math.Pi/3
		f := kingSin(t*4.4 + float32(i)*2.1)
		radius := .13 + .025*f + .055*p.ward + .045*p.fury
		pos := jointPoint(rig.staff, kingSin(a)*radius, lichStaffGemHeight+.025+.06*f, .012+kingCos(a)*radius)
		scale := .30 + .045*f + .065*p.glow + .12*p.force
		wisp(pos, -a, -.10*kingSin(a), v3(scale, scale*(1+.16*f+.19*p.fury), scale), .42+.5*p.force)
	}
	for i := 0; i < 4; i++ {
		// The same angular slots persist in all phases so existing
		// trails never jump when two more wisps fade into the hem.
		a := float32(i)*math.Pi/2 - t*.75
		f := kingSin(t*3.0 + a*2)
		radius := .26 + .055*p.ward + .13*p.fury
		pos := v3(radius*kingSin(a), .15+.08*f, radius*kingCos(a))
		scale := .40 + .045*f + .095*p.ward + .11*p.fury + .17*p.force
		alpha := .45 + .45*p.force
		if i%2 == 1 {
			alpha *= p.ward
		}
		wisp(pos, a, -.15*(p.ward+p.fury), v3(scale, scale*(1+.22*p.fury), scale), alpha)
	}
	// Short flames tearing backwards out of the robe seams, similar
	// to air flowing over the shoulders, do not cast false shadows.
	for _, side := range []float32{-1, 1} {
		// Hem wisps can be hidden from the normal top-down view. A
		// narrow, flowing plume beside each shoulder reads the phase
		// at gameplay distance while remaining attached to the cloak.
		breath := kingSin(t*3.9 + side*.82)
		seam := jointPoint(rig.body, side*.585, .18, -.20)
		width := .38 + .08*p.ward + .13*p.fury + .045*breath
		height := .58 + .17*p.ward + .30*p.fury + .27*p.force + .07*breath
		wisp(seam, -side*.82, -.43-.13*p.fury, v3(width, height, width), max(p.ward*.6, p.fury*.8)*(.65+.35*p.force))
		for j := 0; j < 2; j++ {
			f := kingSin(t*3.8 + side*.9 + float32(j)*1.6)
			at := jointPoint(rig.body, side*(.42+.045*float32(j)), -.36-.35*float32(j), -.29-.06*float32(j))
			xz := .43 + .14*p.ward + .18*p.fury + .06*f
			height := .72 + .40*p.fury + .22*p.force + .1*f
			wisp(at, side*.4, -.48-.24*p.fury, v3(xz, height, xz), max(p.ward*.65, p.fury)*p.force*.75)
		}
	}
}

// A single outlined gate belongs to the one real attackable entity.
// The separate curved ribs form a recognisable dome around the actual
// captive, with an open top so their model is visible in gameplay. No
// circle of tiny duplicate gates or crosshatched grid hides the hero.
func drawLichPrison(e protocol.EnemyState, now float64, shadow bool, draw lichPartDraw) {
	if e.PhaseTick > 0 && now < float64(e.PhaseTick) {
		return
	}
	center := e.SwarmPoint
	if center.Distance(e.Position) < .1 {
		center = e.Aim
	}
	d := center.Sub(e.Position)
	yaw := float32(math.Atan2(float64(d.X), float64(d.Y)))
	age := float32(12)
	if e.PhaseTick > 0 {
		age = float32(max(0, now-float64(e.PhaseTick)))
	}
	rise := easeKing(age / 6)
	if d.Length() > .1 && d.Length() < config.LichPrisonRadius+1 {
		radius := d.Length()
		a0 := yaw + math.Pi
		// Eight individual ribs surround the one prominent gate.
		// Their design is visibly narrower and cooler than the only
		// rune-bearing attackable body.
		for i := 1; i < 9; i++ {
			a := a0 + float32(i)*2*math.Pi/9
			pos := center.Add(protocol.Vec2{X: kingSin(a) * radius, Y: kingCos(a) * radius})
			scaleY := .47 + .53*rise
			tint := color.RGBA{R: 173, G: 187, B: 196, A: 238}
			m := modelTransform(worldPosition(pos, 0), v3(1, scaleY, 1), a+math.Pi)
			draw(lichPrisonCageRib, m, .055, .25, tint)
		}
	}
	// The real collision width appears at the first contact frame;
	// the bones settle upwards over a few frames without flickering.
	gate := modelTransform(worldPosition(e.Position, 0), v3(1, .82+.18*rise, 1), yaw)
	draw(lichPrisonRib, gate, .085, .38, rl.White)
	draw(lichPrisonRune, gate, .98+.11*kingSin(float32(now/protocol.TickRate)*3.2), .21, rl.White)
}
