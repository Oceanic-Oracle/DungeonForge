package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
)

func firstCast46(a []cast46Pose) cast46Pose {
	if len(a) > 0 {
		return a[0]
	}
	return cast46Pose{}
}
func (r *Renderer) drawVoxelCast46(base point3, yaw float32, c cast46Pose, class p.ClassID, armor, handColor color.RGBA, id p.EntityID, motion bladeMotion) {
	world := func(v point3) point3 { return modelPoint(base, yaw, v.X, v.Y, v.Z) }
	mirror := class != p.Guardian
	weaponSide := float32(-1)
	if mirror {
		weaponSide = 1
	}
	pos := func(idle, goal point3) point3 { return rl.Vector3Lerp(idle, c.target(goal, yaw, mirror), c.weight) }
	wi := v3(-.58, .85, 0)
	fi := v3(.68, .95, .12)
	if mirror {
		wi = v3(.55, 1.05, .05)
		fi = v3(-.4, .78, 0)
	}
	hand := pos(wi, c.k.weapon)
	other := pos(fi, c.k.free)
	axis := rl.Vector3Normalize(pos(v3(0, 1, 0), c.k.axis))
	wood := rgb(0x86552e)
	switch class {
	case p.Ranger:
		top := rl.Vector3Add(hand, rl.Vector3Scale(axis, .55))
		bottom := rl.Vector3Subtract(hand, rl.Vector3Scale(axis, .55))
		ahead := c.target(v3(0, 0, 1), yaw, mirror)
		tipBack := rl.Vector3Scale(ahead, -.18)
		top, bottom = rl.Vector3Add(top, tipBack), rl.Vector3Add(bottom, tipBack)
		draw := float32(0)
		if c.bow {
			draw = .43 * swingEase((c.bowTime-.10)/.30) * (1 - swingEase((c.bowTime-.5)/.065)) * c.weight
		}
		nock := rl.Vector3Add(hand, rl.Vector3Scale(ahead, -.18-draw))
		// Fingers continue past the loose string after the release instead of
		// following the nock as it springs forward.
		if c.bow {
			a := swingEase(c.bowTime/.18) * (1 - swingEase((c.bowTime-.48)/.25)) * c.weight
			other = rl.Vector3Lerp(other, nock, a)
		}
		rl.DrawCylinderEx(world(bottom), world(hand), .045, .045, 6, wood)
		rl.DrawCylinderEx(world(hand), world(top), .045, .045, 6, wood)
		rl.DrawLine3D(world(top), world(nock), rgb(0xe4d6ab))
		rl.DrawLine3D(world(nock), world(bottom), rgb(0xe4d6ab))
		if c.bow && c.bowTime > .15 && c.bowTime < .5 {
			rl.DrawCylinderEx(world(nock), world(rl.Vector3Add(nock, rl.Vector3Scale(ahead, .72))), .014, .016, 5, wood)
		}
		r.effects.recordCast46(c, world(other), world(hand))
	case p.Cleric:
		low, top := rl.Vector3Subtract(hand, rl.Vector3Scale(axis, .80)), rl.Vector3Add(hand, rl.Vector3Scale(axis, .85))
		r.staffGeometry(base, world(low), world(top), false, true)
		r.effects.recordCast46(c, world(other), world(top))
	case p.Guardian:
		dir := rl.Vector3Normalize(rl.Vector3Subtract(world(axis), base))
		side := rl.Vector3CrossProduct(dir, v3(0, 0, 1))
		if rl.Vector3Length(side) < .18 {
			side = rl.Vector3CrossProduct(dir, v3(0, 1, 0))
		}
		drawVoxelBlade(world(hand), dir, rl.Vector3Normalize(side), white, motion)
		anchor := world(other)
		r.effects.recordCast46(c, anchor, rvAdd(world(hand), rvScale(dir, 1.139)))
		if c.id != p.ShieldBash {
			r.geometry.Draw(ShapeCube, anchor, v3(.2, 1.25, .95), yaw+c.k.turn*c.weight, rgb(0x69a0d7))
			r.geometry.Draw(ShapeCube, rl.Vector3Add(anchor, v3(0, .01, 0)), v3(.235, .34, .55), yaw+c.k.turn*c.weight, rgb(0xbfd9ed))
		}
		if h := r.effects.shields[id]; h != nil {
			h.anchor = anchor
		}
	}
	for i, palm := range [2]point3{hand, other} {
		side := weaponSide
		if i == 1 {
			side = -side
		}
		shoulder := c.shift(v3(.4*side, 1.29, 0), 1.3, yaw)
		_, _, _, dip := c.stance()
		shoulder.Y -= dip
		elbow := castElbow46(shoulder, palm, side)
		rl.DrawCylinderEx(world(shoulder), world(elbow), .111, .097, 5, armor)
		rl.DrawCylinderEx(world(elbow), world(palm), .093, .079, 5, armor)
		r.geometry.Draw(ShapeCube, world(palm), v3(.16, .16, .16), yaw, handColor)
	}
}
