package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func transformed(s p.Snapshot, id p.EntityID) bool {
	for _, e := range s.Enemies {
		if e.Kind == p.Zombie && !e.Dead && e.FormerID == id {
			return true
		}
	}
	return false
}

func drawGhoulWarning(e p.EnemyState, tick float64) {
	t := min(1, max(0, float32(tick-float64(e.PhaseTick))/config.GhoulWindup))
	c, edge := rgb(0xffbf89), rgb(0xe05336)
	if tick < float64(e.PhaseTick+config.GhoulTrackTicks) {
		edge = rgb(0xe5a44c)
	}
	skullBand(e.SwarmPoint, .11, config.GhoulBiteRadius, .072, edge)
	skullBand(e.SwarmPoint, .13, .12+(config.GhoulBiteRadius-.12)*t, .044, c)
	dir := e.SwarmPoint.Sub(e.Position)
	for d := float32(.7); d < dir.Length()-1.15; d += .76 {
		tip := e.Position.Add(dir.Normalize().Mul(d))
		for _, side := range []float32{-1, 1} {
			tail := tip.Add(dir.Normalize().Mul(-.32)).Add(dir.Normalize().Perp().Mul(.24 * side))
			rl.DrawCylinderEx(worldPosition(tip, .14), worldPosition(tail, .14), .028, .004, 4, rl.Fade(c, .8))
		}
	}
}

func drawUndead(g *PrimitiveGeometry, e p.EnemyState, tick float64, s *StylizedScene) {
	if e.Dead && e.Kind != p.Ghoul {
		delete(g.poses, e.ID)
		delete(g.walks, e.ID)
		return
	}
	if e.Kind == p.Ghoul {
		drawGhoul(g, e, tick, s)
		return
	}
	pose := g.swarmFacing(e, tick)
	yaw := pose.yaw
	age := max(0, float32(tick-float64(e.PhaseTick)))
	swing := float32(0)
	if e.State == "maul" {
		swing = min(1, age/float32(max(e.ImpactTick, e.PhaseTick+1)-e.PhaseTick))
	}
	base := worldPosition(e.Position, 0)
	at := func(x, y, z float32) point3 { return modelPoint(base, yaw, x, y, z) }
	part := func(pos, size point3, c color.RGBA, block bool) {
		if s == nil {
			g.Draw(ShapeCube, pos, size, yaw, c)
			return
		}
		mesh := styledSphere
		if block {
			mesh = styledBlock
		}
		s.draw(mesh, materialSkin, pos, size, yaw, c)
	}
	rod := func(a, b point3, width float32, c color.RGBA) {
		if s == nil {
			g.drawTransformed(ShapeCube, segmentTransform(a, b, width), c)
			return
		}
		s.segmentMesh(styledBlock, a, b, width, materialSkin, c)
	}
	skin, dark, teeth := rgb(0x73968b), rgb(0x39463d), rgb(0xf5dfaa)
	cloth := classColor(e.FormerClass)
	walk := g.walkFor(e.ID)
	walk.sample(e.ID, tick, e.Position, e.Velocity, yaw, .23, 1.54, .12)
	stride := animSin(float32(stepUnit(walk.cycle))*2*math.Pi) * walk.weight
	hip, shoulder, neck := float32(.79), float32(1.38), float32(.26)
	part(at(0, hip, -.16), v3(.65, .38, .48), cloth, false)
	body := cloth
	part(at(0, shoulder-.19, 0), v3(.88, .77, .63), body, false)
	part(at(0, shoulder, .1), v3(1, .51, .51), body, false)
	for i, k := range []float32{-1, 1} {
		q := rl.Vector3Lerp(v3(.23*k, .09, -.10), walk.local(i, e.Position, yaw, .09), walk.weight)
		n := walkKnee(v3(.18*k, hip, -.14), q, .79, walkAngle(walk.heading-yaw)*walk.weight)
		foot, knee := at(q.X, q.Y, q.Z), at(n.X, n.Y, n.Z)
		rod(at(.18*k, hip, -.14), knee, .24, dark)
		rod(knee, foot, .17, skin)
		part(knee, v3(.26, .26, .26), dark, false)
		part(foot, v3(.23, .18, .38), dark, true)
		arm := .48 + .5*max(0, swing*k)
		elbow := at(k*(.74-.14*arm), shoulder-.31+.25*arm, -.18+.59*arm)
		hand := at(k*(.67-.32*arm), .38+arm*.8, .5+.74*arm-.19*stride*k)
		part(at(.45*k, shoulder, 0), v3(.41, .44, .47), body, false)
		rod(at(.46*k, shoulder, 0), elbow, .26, skin)
		part(elbow, v3(.3, .3, .3), skin, false)
		rod(elbow, hand, .21, skin)
		part(hand, v3(.26, .26, .23), dark, false)
		for j := -1; j <= 1; j++ {
			start := modelPoint(hand, yaw, float32(j)*.09, 0, .05)
			rod(start, modelPoint(start, yaw, float32(j)*.04, -.2, .18), .055, teeth)
		}
	}
	head := shoulder + .22
	part(at(0, head, neck), v3(.58, .58, .52), skin, false)
	gape := float32(.1)
	part(at(0, head-.08, neck+.205), v3(.49, gape, .14), rgb(0x3c1220), true)
	part(at(0, head-.08-gape/2, neck+.17), v3(.52, .095, .25), skin, true)
	for i := -2; i <= 2; i++ {
		x := float32(i) * .089
		for _, sign := range []float32{-1, 1} {
			y := head - .08 + sign*(gape/2-.04)
			part(at(x, y, neck+.28), v3(.052, .085, .045), teeth, true)
		}
	}
	for _, k := range []float32{-1, 1} {
		part(at(k*.136, head+.156, neck+.203), v3(.19, .132, .096), dark, false)
		part(at(k*.136, head+.15, neck+.249), v3(.124, .063, .06), rgb(0xf5ff60), true)
	}
	bronze := rgb(0xd9a04b)
	switch e.FormerClass {
	case p.Guardian:
		part(at(.64, 1, .65), v3(.72, 1.05, .17), bronze, true)
		part(at(.64, 1, .7), v3(.59, .91, .16), cloth, true)
		part(at(.64, 1, .81), v3(.24, .24, .14), bronze, false)
		rod(at(-.54, .8, .82), at(-.77, 1.91, .83), .105, rgb(0xb7c9d5))
		rod(at(-.76, .94, .83), at(-.36, 1.02, .83), .09, bronze)
	case p.Ranger:
		part(at(0, head+.2, .19), v3(.66, .32, .6), cloth, false)
		for _, k := range []float32{-1, 1} {
			tip := at(-.98, .86+k*.81, .58)
			mid := at(-.83, .86+k*.46, 1)
			rod(at(-.53, .86, 1), mid, .09, bronze)
			rod(mid, tip, .08, bronze)
			rod(at(-.98, .86, .58), tip, .026, teeth)
		}
		rod(at(.28, .92, -.27), at(.54, 1.85, -.37), .19, rgb(0x784c35))
	case p.Cleric:
		part(at(0, .64, -.14), v3(.78, .78, .56), teeth, true)
		part(at(0, head+.23, .19), v3(.61, .18, .54), teeth, true)
		rod(at(.38, .08, .88), at(1.03, 2, .88), .105, bronze)
		rod(at(.69, 1.87, .88), at(1.22, 1.68, .88), .1, bronze)
		part(at(.95, 1.76, .94), v3(.24, .24, .2), rgb(0x64ffe1), false)
	}
}
