package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

type shieldMark struct {
	until, start float32
	anchor       point3
}

type shieldMarks map[p.EntityID]*shieldMark

func (m *shieldMarks) update(s p.Snapshot) {
	now := frameTime(s)
	for id, h := range *m {
		if h.until <= now {
			delete(*m, id)
		}
	}
	for _, hero := range s.Players {
		if hero.Dead || hero.ShieldUntil <= now {
			delete(*m, hero.ID)
			continue
		}
		if *m == nil {
			*m = make(shieldMarks)
		}
		h := (*m)[hero.ID]
		if h == nil {
			h = &shieldMark{}
			(*m)[hero.ID] = h
		}
		if hero.ShieldUntil > h.until {
			h.start = now
		}
		h.until = hero.ShieldUntil
		h.anchor = point3{}
	}
}

// Basic bolt mana refunds also use Aegis, without granting a shield.
func aegisPhase(a p.Area, now float32) (float32, bool) {
	span := float32(.6)
	small := a.Radius <= .7
	if small {
		span = .3
	}
	return 1 - (a.Until-now)/span, small
}

func wardTint(hex uint32, strength float32) color.RGBA {
	c := rgb(hex)
	c.A = uint8(255 * min(1, max(0, strength)))
	return c
}

// Face the camera so the pointed silhouette survives the overhead view.
func (r *Renderer) crest(at point3, size, opacity float32) {
	eye := rl.Vector3Normalize(rl.Vector3Subtract(r.camera.Position, r.camera.Target))
	right := rl.Vector3Normalize(rl.Vector3CrossProduct(r.camera.Up, eye))
	up := rl.Vector3CrossProduct(eye, right)
	pt := func(x, y float32) point3 {
		return rl.Vector3Add(at, rl.Vector3Add(rl.Vector3Scale(right, x*size), rl.Vector3Scale(up, y*size)))
	}
	edge := [...]point3{pt(0, .95), pt(.78, .68), pt(.64, -.42), pt(0, -1), pt(-.64, -.42), pt(-.78, .68)}
	for i, a := range edge {
		b := edge[(i+1)%len(edge)]
		rl.DrawTriangle3D(a, b, at, wardTint(0x2989cd, .76*opacity))
		surfaceQuad(a, b, rl.Vector3Lerp(b, at, .18), rl.Vector3Lerp(a, at, .18), wardTint(0xffda73, opacity))
	}
	surfaceQuad(pt(0, .7), pt(.17, .08), pt(0, -.67), pt(-.17, .08), wardTint(0xffed99, opacity))
	surfaceQuad(pt(-.54, .18), pt(0, .31), pt(.54, .18), pt(0, .01), wardTint(0xffed99, opacity))
}

func (r *Renderer) drawWards(s p.Snapshot, viewer p.Vec2) {
	now := frameTime(s)
	active := len(r.effects.shields) > 0
	for _, a := range s.Areas {
		if a.Skill == p.Aegis {
			active = true
			break
		}
	}
	if !active {
		return
	}
	rl.DrawRenderBatchActive()
	rl.DisableBackfaceCulling()
	rl.DisableDepthMask()
	defer func() {
		rl.DrawRenderBatchActive()
		rl.EnableDepthTest()
		rl.EnableDepthMask()
		rl.EnableBackfaceCulling()
	}()
	for _, a := range s.Areas {
		if a.Skill != p.Aegis || !r.dungeon.Lit(a.Center) {
			continue
		}
		u, small := aegisPhase(a, now)
		if !small && u >= -.001 && u < 1 {
			r.wardWave(a, max(0, u))
		}
	}
	// Keep status glyphs readable over armor but never through walls.
	rl.DrawRenderBatchActive()
	rl.DisableDepthTest()
	for _, a := range s.Areas {
		if a.Skill != p.Aegis {
			continue
		}
		u, small := aegisPhase(a, now)
		if !small || u < -.001 || u >= 1 || !r.dungeon.Lit(a.Center) || !r.dungeon.LineClear(viewer, a.Center) {
			continue
		}
		for i := range 5 {
			q := a.Center.Add(compass(i * 13).Mul(a.Radius * (1 - .5*u)))
			if r.dungeon.LineClear(a.Center, q) {
				gleam(worldPosition(q, .38+u*.88), .19*(1-u), wardTint(0x75eaff, 1-u))
			}
		}
	}
	for _, hero := range s.Players {
		h := r.effects.shields[hero.ID]
		if h == nil || !r.dungeon.Lit(hero.Position) || !r.dungeon.LineClear(viewer, hero.Position) {
			continue
		}
		flash := swingEase(1 - (now-h.start)/.24)

		// Aegis omits the public owner. Find the protected Guardian at the cast origin.
		if h.anchor != (point3{}) && hero.Class == p.Guardian {
			for _, a := range s.Areas {
				if a.Skill != p.Aegis || hero.Position.Distance(a.Center) > 1.6 || !r.dungeon.LineClear(a.Center, hero.Position) {
					continue
				}
				u, small := aegisPhase(a, now)
				if small || u < -.001 || u >= .4 {
					continue
				}
				r.crest(h.anchor, .52-.24*u, swingEase((.44-u)/.15))
				gleam(h.anchor, .25*(1-u/.4), wardTint(0xffeca6, 1-u/.4))
				break
			}
		}
		if flash > 0 {
			for j := range 5 {
				q := hero.Position.Add(compass(j * 13).Mul(.72))
				if !r.dungeon.LineClear(hero.Position, q) {
					continue
				}
				gleam(worldPosition(q, .68+.69*(1-flash)), .23*flash, wardTint(0xd0faff, flash))
			}
		}
	}
}

func (r *Renderer) wardWave(a p.Area, u float32) {
	remaining := max(0, 1-u/.56)
	front := a.Radius * (1 - remaining*remaining)
	lift := swingEase((u - .24) / .28)
	fade := swingEase((.9 - u) / .32)
	for i := range 96 {
		dir := func(j int) p.Vec2 {
			angle := float64(j) * math.Pi / 48
			return p.Vec2{X: float32(math.Cos(angle)), Y: float32(math.Sin(angle))}
		}
		d, e := dir(i), dir(i+1)
		pos := func(v p.Vec2, dist, y float32) point3 { return worldPosition(a.Center.Add(v.Mul(dist)), y) }
		clear := func(v p.Vec2, dist float32) bool { return r.dungeon.LineClear(a.Center, a.Center.Add(v.Mul(dist))) }
		band := func(outer, width float32, c color.RGBA) {
			inner := max(.48, outer-width)
			if inner < outer {
				surfaceQuad(pos(d, inner, .075), pos(e, inner, .075), pos(e, outer, .075), pos(d, outer, .075), c)
			}
		}
		if front > .48 && u < .56 && clear(d, front) && clear(e, front) {
			f := swingEase((.56 - u) / .14)
			band(front, .76, wardTint(0x499fec, .13*f))
			band(front, .36, wardTint(0x50caff, .23*f))
			band(front, .057, wardTint(0xc8faff, .88*f))
		}
		j := i % 8
		if j >= 4 || !clear(d, a.Radius) || !clear(e, a.Radius) {
			continue
		}
		// Four chords form one bowed shield with a raised central peak.
		edge := func(v p.Vec2, k int) (point3, point3) {
			x := float32(math.Abs(float64(k-2))) / 2
			return pos(v, a.Radius, .08+lift*(1.17-.31*x)), pos(v, a.Radius, .08+lift*.36*x)
		}
		top, low := edge(d, j)
		next, bottom := edge(e, j+1)
		if lift == 0 {
			band(a.Radius, .054, wardTint(0x9feaff, .44))
			continue
		}
		surfaceQuad(low, bottom, next, top, wardTint(0x58bbff, (.19+.13*float32(j%2))*fade))
		rim := wardTint(0xffda83, fade*(.46+.54*lift))
		surfaceQuad(top, next, rl.Vector3Lerp(next, bottom, .083), rl.Vector3Lerp(top, low, .083), rim)
		surfaceQuad(low, bottom, rl.Vector3Lerp(bottom, next, .054), rl.Vector3Lerp(low, top, .054), rim)
		if j == 0 || j == 3 {
			if j == 3 {
				top, next, low, bottom = next, top, bottom, low
			}
			surfaceQuad(top, low, rl.Vector3Lerp(low, bottom, .14), rl.Vector3Lerp(top, next, .14), rim)
		}
		if u > .61 && j != 0 {
			t := (u - .61) / .39
			gleam(pos(d, a.Radius, .48+.17*float32((i*7)%4)+t*.85), .145*(1-t), wardTint(0xffe6a4, 1-t))
		}
	}
}
