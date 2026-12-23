package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

func drawSpearWarning(e p.EnemyState, tick float64) {
	dir := e.Aim.Sub(e.Position).Normalize()
	wind, n := config.SpearTiming(e.State)
	age := float32(tick - float64(e.PhaseTick))
	c := rgb(0xffb64a)
	if age >= float32(wind)-4 {
		c = rgb(0xff5534)
	}
	line := func(a, b p.Vec2) { rl.DrawCylinderEx(worldPosition(a, .09), worldPosition(b, .09), .026, .026, 5, c) }
	end := config.SpearTip(e.State, dir, float32(wind+n))
	if e.State == "sweep" {
		last := e.Position
		for i := 0; i < n; i++ {
			v := e.Position.Add(config.SpearTip(e.State, dir, float32(wind+i)))
			line(last, v)
			last = v
		}
		line(last, e.Position)
		return
	}
	start := e.Position
	if e.State == "brace" {
		start = start.Add(dir.Mul(2))
	}
	if e.State == "spear_lunge" {
		end = end.Add(dir.Mul(1.2 * max(0, 1-max(0, age-float32(wind)+1)/float32(n))))
	}
	b := e.Position.Add(end)
	off := dir.Perp().Mul(config.SpearWidth)
	line(start.Add(off), b.Add(off))
	line(start.Sub(off), b.Sub(off))
	line(b.Add(off), b.Sub(off))
}

func drawSpearman(g *PrimitiveGeometry, e p.EnemyState, tick float64, s *StylizedScene) {
	dir := e.Aim.Sub(e.Position).Normalize()
	yaw := float32(math.Atan2(float64(dir.X), float64(dir.Y)))
	base := worldPosition(e.Position, 0)
	at := func(x, y, z float32) point3 { return modelPoint(base, yaw, x, y, z) }
	box := func(x, y, z, w, h, d float32, c color.RGBA) {
		pos, size := at(x, y, z), point3{X: w, Y: h, Z: d}
		if s == nil {
			g.Draw(ShapeCube, pos, size, yaw, c)
		} else {
			s.draw(styledBlock, materialSkin, pos, size, yaw, c)
		}
	}
	rod := func(a, b point3, w float32, c color.RGBA) {
		if s == nil {
			g.drawTransformed(ShapeCube, segmentTransform(a, b, w), c)
		} else {
			s.segmentMesh(styledBlock, a, b, w, materialSkin, c)
		}
	}
	bone, iron, steel, ink, gold := rgb(0xf4deb2), rgb(0x435366), rgb(0xa6bac4), rgb(0x201e27), rgb(0xe4ac52)
	if e.Dead {
		box(0, .15, 0, .62, .27, .54, iron)
		box(.45, .15, 0, .33, .31, .35, bone)
		rod(at(-.4, .09, -1), at(-.4, .09, 1.3), .07, rgb(0x805034))
		return
	}
	age := float32(tick - float64(e.PhaseTick))
	tip := config.SpearTip(e.State, dir, age)
	height := float32(1.08)
	if e.State == "sweep" {
		height = .38
	}
	point := worldPosition(e.Position.Add(tip), height)
	grip := at(-.39, height, .26)
	shaft := rl.Vector3Normalize(rl.Vector3Subtract(point, grip))
	back := func(d float32) point3 { return rl.Vector3Subtract(point, rl.Vector3Scale(shaft, d)) }
	rod(back(2.65), back(.22), .072, rgb(0x97633b))
	rod(back(.35), back(.25), .11, gold)
	rod(back(.25), back(.09), .14, steel)
	rod(back(.09), point, .07, bone)
	rod(at(-.29, 1.33, 0), grip, .13, bone)
	rod(at(.29, 1.33, 0), at(.43, 1.13, .37), .14, bone)
	stride := float32(math.Sin(tick*.39)) * .2 * min(1, e.Velocity.Length())
	for _, k := range []float32{-1, 1} {
		rod(at(.15*k, .81, 0), at(.18*k, .14, k*stride), .13, bone)
		box(.18*k, .12, k*stride+.05, .19, .19, .32, iron)
		box(.3*k, 1.36, 0, .23, .21, .42, steel)
	}
	box(0, 1.1, 0, .56, .74, .39, iron)
	for i := 0; i < 6; i++ {
		for j := 0; j < 6; j++ {
			box(float32(j)*.088-.22+float32(i%2)*.035, .85+float32(i)*.1, .20, .067, .042, .034, steel)
		}
	}
	box(0, .92, 0, .59, .1, .44, rgb(0x693c29))
	box(0, 1.68, 0, .43, .42, .4, bone)
	box(0, 1.48, .1, .29, .12, .25, bone)
	for _, k := range []float32{-1, 1} {
		box(.104*k, 1.68, .204, .13, .115, .05, ink)
		box(.104*k, 1.67, .235, .05, .05, .02, gold)
	}
	box(0, 1.88, 0, .49, .14, .46, iron)
	box(0, 1.82, 0, .53, .05, .48, gold)
	box(.46, 1.1, .42, .58, .67, .095, gold)
	box(.46, 1.1, .48, .5, .59, .06, rgb(0x205967))
	box(.46, 1.1, .53, .19, .19, .09, steel)
}
