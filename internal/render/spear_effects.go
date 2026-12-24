package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

func drawSpearWarning(e p.EnemyState, tick float64) {
	dir := e.Aim.Sub(e.Position).Normalize()
	wind, n := config.SpearTiming(e.State)
	age := float32(tick - float64(e.PhaseTick))
	if age < 0 || wind == 0 {
		return
	}
	charge := min(1, age/float32(wind))
	edge := rgb(0xffad43)
	if age >= float32(wind)-4 {
		edge = rgb(0xff4728)
	}
	hot := rgb(0xffedb5)
	if e.State == "sweep" {
		at := func(t, r float32) point3 {
			aim := config.SpearTip("sweep", dir, float32(wind)+t*float32(n-1))
			return worldPosition(e.Position.Add(aim.Mul(r)), .075)
		}
		for i := 0; i < 32; i++ {
			a, b := float32(i)/32, float32(i+1)/32
			tint := rl.Fade(rgb(0xd33616), .23)
			rim := edge
			if a < charge {
				tint = rl.Fade(edge, .36)
				rim = hot
			}
			rl.DrawTriangle3D(at(a, 0), at(b, .963), at(a, .963), tint)
			surfaceQuad(at(b, .963), at(b, 1), at(a, 1), at(a, .963), rim)
		}
		for _, u := range []float32{0, 1} {
			rl.DrawCylinderEx(at(u, .09), at(u, 1), .012, .024, 5, edge)
		}
		return
	}
	start, end := float32(0), config.SpearTip(e.State, dir, float32(wind+n)).Length()
	if e.State == "brace" {
		start = 2
	}
	if e.State == "spear_lunge" {
		end += 1.2 * max(0, 1-max(0, age-float32(wind)+1)/float32(n))
	}
	at := func(z, x, h float32) point3 {
		return worldPosition(e.Position.Add(dir.Mul(z)).Add(dir.Perp().Mul(x)), h)
	}
	const w = config.SpearWidth
	rect := func(a, b, x, y, h float32, c uint32, alpha float32) {
		surfaceQuad(at(a, x, h), at(a, y, h), at(b, y, h), at(b, x, h), rl.Fade(rgb(c), alpha))
	}
	rect(start, end, -w, w, .061, 0xb11b0d, .34)
	rect(start, start+(end-start)*charge, -w, w, .065, 0xff481c, .29)
	for _, k := range []float32{-1, 1} {
		x := k * (w - .019)
		surfaceQuad(at(start, x-.017, .071), at(start, x+.017, .071), at(end, x+.017, .071), at(end, x-.017, .071), edge)
	}
	rect(end-.032, end, -w, w, .076, 0xffb953, .96)
	count := 1
	if e.State == "spear_lunge" {
		count = 2
	}
	if e.State == "brace" {
		rect(start, start+.049, -w, w, .076, 0xffde81, 1)
	}
	for i := 0; i < count; i++ {
		z := end - .074 - .37*float32(i)
		for _, k := range []float32{-1, 1} {
			a, b, c := at(z, 0, .082), at(z-.302, k*.265, .082), at(z-.162, 0, .082)
			if k > 0 {
				b, c = c, b
			}
			rl.DrawTriangle3D(a, b, c, hot)
		}
	}
}

func spearEffects(a spearAction, tick float64, root rl.Matrix, tip point3) {
	wind, n := config.SpearTiming(a.state)
	age := float32(tick - float64(a.start))
	if n == 0 || age < 0 || age > float32(wind+n+3) {
		return
	}
	q := rl.Vector3Transform(tip, root)
	flash := animStep(1 - abs32(age-float32(wind)+1)/5)
	if a.state == "brace" && age >= float32(wind) && age < float32(wind+n) {
		flash = .52 + .19*animSin(age*.62)
	}
	if flash > 0 {
		gleam(q, .132*flash, rgb(0xffefb5))
		for _, axis := range []point3{{X: .135, Y: .19}, {X: -.12, Y: .16}} {
			offset := rl.Vector3Scale(axis, flash)
			rl.DrawLine3D(rl.Vector3Subtract(q, offset), rl.Vector3Add(q, offset), rl.White)
		}
	}
	if age < float32(wind) || a.state == "brace" {
		return
	}
	finish := min(age, float32(wind+n-1))
	start := max(float32(wind), age-4)
	if finish <= start {
		return
	}
	// Sample the same fractional arc as the weapon. Translational trails
	// stay within the shaft length even when a lunge is rooted.
	var prev, inner point3
	for i := 0; i <= 12; i++ {
		t := start + (finish-start)*float32(i)/12
		d := config.SpearTip(a.state, p.Vec2{Y: 1}, t)
		outer := jointPoint(root, d.X, .35, d.Y)
		near := jointPoint(root, d.X*.69, .35, d.Y*.69)
		if a.state != "sweep" {
			near = jointPoint(root, -.089, 1.17, d.Y)
			outer = jointPoint(root, .089, 1.052, d.Y)
		}
		if i > 0 {
			fade := animStep(1 - (age-t)/4)
			band := func(a, b, c, d point3, col uint32, alpha float32) {
				tint := rl.Fade(rgb(col), alpha*fade)
				surfaceQuad(a, b, c, d, tint)
				surfaceQuad(d, c, b, a, tint)
			}
			b, c := rl.Vector3Lerp(prev, inner, .22), rl.Vector3Lerp(outer, near, .22)
			band(prev, b, c, outer, 0xfff3c4, .94)
			band(b, inner, near, c, 0xff983d, .43)
		}
		prev, inner = outer, near
	}
}

// Only embellish a confirmed directional player hit. A dodge or an empty
// thrust produces the blade trail but no impact.
func (g *PrimitiveGeometry) spearImpact(s p.Snapshot, hit p.HitEffect, age float32) {
	if age > .16 || hit.Incoming == (p.Vec2{}) || fullyAbsorbed(hit) {
		return
	}
	for _, e := range s.Enemies {
		if e.Kind != p.Spearman || hit.Tick < e.PhaseTick {
			continue
		}
		state := e.State
		if a, ok := g.spearActions[e.ID]; ok && a.start == e.PhaseTick && state == "recover" {
			state = a.state
		}
		wind, n := config.SpearTiming(state)
		dt := int(hit.Tick - e.PhaseTick)
		if n == 0 || dt < wind || dt >= wind+n {
			continue
		}
		delta := hit.Position.Sub(e.Position)
		axis := config.SpearTip(state, e.Aim.Sub(e.Position).Normalize(), float32(dt)).Normalize()
		if delta.Length() > 2.56 || delta.Normalize().Dot(hit.Incoming) < .95 || delta.Dot(axis) <= 0 || abs32(delta.Dot(axis.Perp())) > config.SpearWidth+.01 {
			continue
		}
		y := float32(1.075)
		if state == "sweep" {
			y = .37
		}
		origin := worldPosition(hit.Position.Sub(hit.Incoming.Mul(.267)), y)
		fade := 1 - age/.16
		gleam(origin, .249*fade, rgb(0xfff4cb))
		for i := 0; i < 7; i++ {
			m := float64(i) * 2 * math.Pi / 7
			v := v3(float32(math.Cos(m)), .4+animSin(float32(i)*2), float32(math.Sin(m)))
			at := func(t float32) point3 { return rl.Vector3Add(origin, rl.Vector3Scale(v, t*3)) }
			rl.DrawCylinderEx(at(age), at(age+.055), .031*fade, 0, 4, rgb(0xffbf67))
		}
		return
	}
}
