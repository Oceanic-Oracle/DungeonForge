package render

import (
	"math"

	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Three small solid gold stars revolve above the affected head. No floor
// radius, hovering ring geometry, after-image queue or emitted particles.
// A fixed simulation clock and stable ID offset make this readable at
// any FPS and repeatable on reconnect. Both renderers use the same stars.
type stunStarPose struct {
	at          point3
	angle, size float32
}

func stunStatusStars(at point3, now float64, id p.EntityID, scale float32) (stars [3]stunStarPose) {
	if scale <= 0 {
		scale = 1
	}
	t := float32(now / p.TickRate)
	for i := range stars {
		a := t*3.65 + float32(i)*2*math.Pi/3 + float32(id%23)*.31
		stars[i] = stunStarPose{at: v3(at.X+kingCos(a)*.35*scale, at.Y+.025+.045*scale*kingSin(t*5.7+float32(i)*2.1), at.Z+kingSin(a)*.35*scale), angle: t*2.7 + float32(i)*1.37, size: (.112 + .015*kingSin(a*1.1)) * scale}
	}
	return
}
func drawStunStatus(at point3, now float64, id p.EntityID, scales ...float32) {
	scale := float32(1)
	if len(scales) > 0 {
		scale = scales[0]
	}
	for _, star := range stunStatusStars(at, now, id, scale) {
		var rim [10]point3
		for i := range rim {
			a := star.angle + float32(i)*math.Pi/5
			r := star.size
			if i%2 != 0 {
				r *= .46
			}
			rim[i] = v3(star.at.X+kingCos(a)*r, star.at.Y, star.at.Z+kingSin(a)*r)
		}
		top, bottom := v3(star.at.X, star.at.Y+.038*scale, star.at.Z), v3(star.at.X, star.at.Y-.028*scale, star.at.Z)
		for i, q := range rim {
			j := (i + 1) % len(rim)
			c := uint32(0xffdd82)
			if i%2 == 0 {
				c = 0xffefb0
			}
			rl.DrawTriangle3D(top, rim[j], q, rgb(c))
			rl.DrawTriangle3D(bottom, q, rim[j], rgb(0xd58e32))
		}
	}
}

// Only actual authoritative `stunned` actors get status stars. A newly
// received Shout area may be a few ticks ahead of buffered world motion;
// do not show that cast's target reaction before the shared contact seam.
func enemyStunVisible(s p.Snapshot, e p.EnemyState) bool {
	if e.Dead || e.State != "stunned" {
		return false
	}
	switch e.Kind {
	case p.Morgrave, p.Lich, p.LichCrystal, p.LichPrison, p.LichAnchor, p.SummonAltar:
		return false
	}
	for _, a := range s.Areas {
		if a.Skill == p.Shout && a.Center.Distance(e.Position) <= a.Radius && shoutAge(s, a) < 0 && shoutAge(s, a) > -.25 {
			return false
		}
	}
	return true
}

// Use already-rendered model sockets where available, including the
// transformed GLB head and retained spear stance. Smaller enemies have
// their own head height rather than floating a generic icon two meters up.
func (r *Renderer) enemyStunHead(s p.Snapshot, e p.EnemyState) (point3, float32) {
	tick := swarmTime(s)
	if s.SwarmTick <= 0 {
		tick += float64(s.FrameOffset) * p.TickRate
	}
	yaw := float32(math.Atan2(float64(e.Aim.X-e.Position.X), float64(e.Aim.Y-e.Position.Y)))
	scale := float32(1)
	switch e.Kind {
	case p.CaveSpider:
		return modelPoint(worldPosition(e.Position, .02), yaw, 0, .81, .24), .83
	case p.BoneRat:
		if pose, ok := r.geometry.poses[e.ID]; ok {
			yaw = pose.yaw
		}
		return modelPoint(worldPosition(e.Position, hordeLift(e, tick)), yaw, 0, .62, .32), .75
	case p.ExplodingSkull:
		phase := tick*.63 + float64(e.ID)
		return worldPosition(e.Position, 1.56+.068*float32(math.Sin(phase*.23))+hordeLift(e, tick)), .84
	case p.PossessedKnight:
		k := knightPoseHit(e, tick, enemyReaction(s, e).local(yaw))
		root := jointAt(worldPosition(e.Position, hordeLift(e, tick)), yaw, 0)
		return rl.Vector3Transform(jointPoint(k.head, 0, .365, 0), root), scale
	case p.Spearman, p.Shieldbearer:
		if pose, ok := r.geometry.spearStances[e.ID]; ok {
			root := jointAt(worldPosition(e.Position, hordeLift(e, tick)), yaw, 0)
			return rl.Vector3Transform(jointPoint(pose.head, 0, .38, 0), root), scale
		}
		return worldPosition(e.Position, 2.0+hordeLift(e, tick)), scale
	case p.BoneGolem:
		return worldPosition(e.Position, 3.06+hordeLift(e, tick)), 1.12

	case p.Ghoul:
		face := r.geometry.poses[e.ID]
		m := ghoulMotionAt(e, tick)
		if face.tick > 0 {
			yaw = face.yaw
		}
		body := ghoulBodyAt(m, face, tick, e.ID)
		root := modelTransform(worldPosition(e.Position, m.lift+hordeLift(e, tick)), v3(ghoulScale, ghoulScale, ghoulScale), yaw)
		return rl.Vector3Transform(jointPoint(body.skull, 0, .406, 0), root), scale
	case p.Zombie:
		if pose, ok := r.geometry.poses[e.ID]; ok {
			yaw = pose.yaw
		}
		return modelPoint(worldPosition(e.Position, 0), yaw, 0, 1.99, .26), scale
	case p.Spirit:
		m := spiritMotionAt(e, tick)
		return worldPosition(e.Position, 1.98+m.rise+.089*animSin(undeadIdlePhase(tick*.1+float64(e.ID)))+hordeLift(e, tick)), .92
	default:
		base := worldPosition(e.Position, summonHeight(e, s.Tick))
		reaction := enemyReaction(s, e)
		if r.stylized != nil {
			name := enemyModelName(e.Kind)
			rig, pose := r.stylized.cryptActors[name], r.stylized.actorPoses[e.ID]
			if rig != nil && pose != nil && rig.head >= 0 && rig.head < len(pose.last) && rig.hip >= 0 && rig.hip < len(pose.last) {
				joint := rl.Vector3Scale(pose.last[rig.head].Translation, r.stylized.placements[name].scale.Y)
				joint = rl.Vector3Add(joint, rl.Vector3Scale(rl.Vector3Subtract(pose.last[rig.head].Translation, pose.last[rig.hip].Translation), .151))
				joint = reaction.local(yaw).joint(rig, rig.head, joint)
				root := modelTransform(base, v3(1, 1, 1), yaw)
				return rl.Vector3Transform(rl.Vector3Add(joint, v3(0, .37, 0)), root), scale
			}
		} else {
			base.Y += modelBob(e.Velocity, e.ID)
		}
		base = rl.Vector3Add(base, rl.Vector3Add(reaction.head, reaction.wave))
		return rl.Vector3Add(base, v3(0, 2.02, 0)), scale
	}
}
