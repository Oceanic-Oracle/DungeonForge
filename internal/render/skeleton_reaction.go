package render

import (
	"dungeonforge/internal/protocol"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// World-space offsets from the current animation, never from the last draw.
type bodyReaction struct {
	shoulders, head, weapon point3
	wave                    point3
}

func enemyReaction(s protocol.Snapshot, e protocol.EnemyState) bodyReaction {
	if e.Dead {
		return bodyReaction{}
	}
	if r, ok := swordRecoil(s, e.ID); ok {
		return r
	}
	return bodyReaction{wave: recoil(s, e.ID)}
}

func swordRecoil(s protocol.Snapshot, id protocol.EntityID) (bodyReaction, bool) {
	const durationMS = 260
	const duration = durationMS / 1000.0
	// One impulse per tick, independent of packet order. Prefer the
	// strongest cut, then the server's event ID for simultaneous hits.
	var hits [(durationMS*protocol.TickRate + 999) / 1000]*protocol.HitEffect
	active := false
	for i := range s.Hits {
		h := &s.Hits[i]
		if h.TargetID != id || h.Sword == nil || h.Tick > s.Tick || s.Tick-h.Tick >= uint64(len(hits)) || hitAge(s, h.Tick) >= duration {
			continue
		}
		slot := &hits[s.Tick-h.Tick]
		prev := *slot
		if prev == nil || h.Sword.Step > prev.Sword.Step || h.Sword.Step == prev.Sword.Step && h.ID > prev.ID {
			*slot = h
			active = true
		}
	}
	var r bodyReaction
	for i := len(hits) - 1; i >= 0 && active; i-- {
		h := hits[i]
		if h == nil {
			continue
		}
		c := h.Sword
		side := float32(.14)
		switch c.Step {
		case 2:
			side = .17
		case 3:
			side = .24
		}
		arc := rl.Vector3Scale(swordTangent(c), side)
		offset := rl.Vector3Add(arc, worldPosition(c.Direction.Normalize().Mul(.075), 0))
		age := hitAge(s, h.Tick)
		// Blend out the previous hit as each joint catches up. The
		// weapon keeps its attack direction throughout the follow-through.
		follow := func(previous point3, delay, scale float32) point3 {
			const rise = .060
			in := swingEase((age - delay) / rise)
			out := swingEase((duration - age) / (duration - delay - rise))
			return rl.Vector3Add(rl.Vector3Scale(previous, 1-in), rl.Vector3Scale(offset, scale*out*in))
		}
		r.shoulders = follow(r.shoulders, 0, 1)
		r.head = follow(r.head, .018, 1.12)
		r.weapon = follow(r.weapon, .032, .8)
	}
	return r, active
}

// The crypt rig is drawn in model space. Tilt its breastplate and
// pauldrons together, keeping the belt and both leg chains on the clip.
type rigReaction struct {
	bodyReaction
	lean, nod rl.Quaternion
}

func (r bodyReaction) local(yaw float32) rigReaction {
	if r == (bodyReaction{}) {
		return rigReaction{}
	}
	inverse := rl.MatrixRotateY(yaw)
	tilt := func(offset point3) rl.Quaternion {
		return rl.QuaternionFromVector3ToVector3(v3(0, 1, 0), rl.Vector3Normalize(v3(offset.X, .62, offset.Z)))
	}
	r.shoulders = rl.Vector3Transform(r.shoulders, inverse)
	r.head = rl.Vector3Transform(r.head, inverse)
	r.weapon = rl.Vector3Transform(r.weapon, inverse)
	r.wave = rl.Vector3Transform(r.wave, inverse)
	return rigReaction{r, tilt(r.shoulders), tilt(r.head)}
}

func (r rigReaction) joint(rig *cryptRig, id int, p point3) point3 {
	switch id {
	case rig.hip, rig.legs[0][0], rig.legs[1][0], rig.legs[0][1], rig.legs[1][1], rig.legs[0][2], rig.legs[1][2]:
		return p
	}
	if r.wave != (point3{}) {
		return rl.Vector3Add(p, rl.Vector3Scale(r.wave, min(1, max(0, p.Y-.55))))
	}
	switch id {
	case rig.head:
		return rl.Vector3Add(p, r.head)
	case rig.grip, rig.shield, rig.arms[0][2], rig.arms[1][2]:
		return rl.Vector3Add(p, r.weapon)
	case rig.arms[0][1], rig.arms[1][1]:
		return rl.Vector3Add(p, rl.Vector3Lerp(r.shoulders, r.weapon, .5))
	}
	return rl.Vector3Add(p, r.shoulders)
}

func (r rigReaction) rotate(rig *cryptRig, id int, q rl.Quaternion) rl.Quaternion {
	switch {
	case id == rig.chest && r.shoulders != (point3{}):
		return rl.QuaternionMultiply(r.lean, q)
	case id == rig.head && r.head != (point3{}):
		return rl.QuaternionMultiply(r.nod, q)
	}
	return q
}
