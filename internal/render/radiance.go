package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

func waveGesture(s p.Snapshot, id p.EntityID) float32 {
	for _, a := range s.Areas {
		if a.Skill == p.Wave && a.Owner == id {
			age := frameTime(s) - float32(a.CastTick)/p.TickRate
			if age >= 0 {
				return swingEase(1 - age/.26)
			}
		}
	}
	return 0
}
func recoil(s p.Snapshot, id p.EntityID) point3 {
	for _, pulse := range s.LightPulses {
		age := hitAge(s, pulse.Tick)
		if pulse.Skill != p.Wave || age < 0 || age >= .26 {
			continue
		}
		for _, hit := range pulse.Foes {
			if hit.ID == id {
				return worldPosition(hit.At.Sub(pulse.Center).Normalize().Mul(.19*swingEase(1-age/.26)), 0)
			}
		}
	}
	return point3{}
}
func gleam(q point3, size float32, c color.RGBA) {
	if size <= 0 || c.A == 0 {
		return
	}
	for _, axis := range []point3{{X: size}, {Y: size * 1.35}, {Z: size}} {
		rl.DrawLine3D(rl.Vector3Subtract(q, axis), rl.Vector3Add(q, axis), c)
	}
	rl.DrawSphereEx(q, size*.37, 4, 6, c)
}

func (r *Renderer) seals(s p.Snapshot) {
	if len(s.LightPulses) == 0 {
		active := false
		for _, a := range s.Areas {
			if a.Skill == p.Wave || a.Skill == p.Sanctuary {
				active = true
				break
			}
		}
		if !active {
			return
		}
	}
	rl.DrawRenderBatchActive()
	rl.DisableDepthMask()
	rl.DisableBackfaceCulling()
	defer func() { rl.DrawRenderBatchActive(); rl.EnableBackfaceCulling(); rl.EnableDepthMask() }()
	t := frameTime(s)
	for _, a := range s.Areas {
		if a.Skill != p.Wave && a.Skill != p.Sanctuary {
			continue
		}
		age := t - float32(a.CastTick)/p.TickRate
		if age < 0 || a.Until <= t {
			continue
		}
		wave := a.Skill == p.Wave
		u := min(1, age/.32)
		fade := min(1, (a.Until-t)*2.1)
		tint := rgb(0xb9f1ff)
		if wave {
			tint = rgb(0xffdf8f)
			fade = min(1, (a.Until-t)*4)
		}
		for i := range 64 {
			d, n := compass(i), compass(i+1)
			at := func(dir p.Vec2, radius, h float32) point3 { return worldPosition(a.Center.Add(dir.Mul(radius)), h) }
			clear := func(dir p.Vec2, dist float32) bool { return r.dungeon.LineClear(a.Center, a.Center.Add(dir.Mul(dist))) }
			if !wave {
				if !clear(d, a.Radius) || !clear(n, a.Radius) {
					continue
				}
				inner := a.Radius - .12
				if i%8 < 6 {
					surfaceQuad(at(d, inner, .088), at(n, inner, .088), at(n, a.Radius, .088), at(d, a.Radius, .088), rl.Fade(tint, .81*fade))
					rl.DrawLine3D(at(d, inner-.17, .09), at(n, inner-.17, .09), rl.Fade(white, fade))
				}
				if i%8 == 3 {
					q := at(d, inner-.52, .11)
					for _, sign := range []float32{-1, 1} {
						v := rl.Vector3Add(q, worldPosition(d.Perp().Mul(.165*sign), 0))
						rl.DrawLine3D(v, at(d, inner-.24, .11), rl.Fade(white, fade))
						rl.DrawLine3D(v, at(d, inner-.8, .11), rl.Fade(tint, fade))
					}
					rl.DrawLine3D(at(d, inner-.36, .11), at(d, inner-.94, .11), rl.Fade(white, fade))
				}
				if i%4 == 0 {
					v := float32(math.Mod(float64(age*.69+float32(i)*.397), 1))
					gleam(at(d, inner-.48, .16+1.15*v), .062, rl.Fade(tint, fade*(1-v)))
				}
				continue
			}
			if i%8 == 0 && clear(d, 1.05) {
				q := at(d, .48, .083)
				for _, sign := range []float32{-1, 1} {
					side := rl.Vector3Add(q, worldPosition(d.Perp().Mul(.14*sign), 0))
					rl.DrawTriangle3D(at(d, .22, .083), side, at(d, 1.05, .083), rl.Fade(tint, fade*.9))
				}
			}
			crest := func(j int) float32 {
				return a.Radius*u - (.077+.069*float32(math.Sin(float64(j)*math.Pi*9/16-12*float64(u))))*u*(1-u)*4
			}
			x, y := crest(i), crest(i+1)
			if !clear(d, x) || !clear(n, y) {
				continue
			}
			strength := fade * (1 - .24*u)
			h := .14 + .15*float32(math.Sin(float64(i)*2.4)*.5+.5)
			if u < 1 {
				surfaceQuad(at(d, x*.79, .058), at(n, y*.79, .058), at(n, y, .12), at(d, x, .12), rl.Fade(tint, .43*strength))
				surfaceQuad(at(d, x, .12), at(n, y, .12), at(n, y, h), at(d, x, h), rl.Fade(rgb(0xfff6d5), .94*strength))
				surfaceQuad(at(d, max(0, x-.09), .125), at(n, max(0, y-.09), .125), at(n, y, .125), at(d, x, .125), rl.Fade(white, strength))
				if i%3 == 0 {
					rl.DrawLine3D(at(d, x*.58, .07), at(d, x, .09), rl.Fade(white, strength))
				}
			}
			if i%2 == 0 {
				v := max(0, (age-.25)*3.3)
				q := at(d, x*(1-.09*v), h+v*(.35+.15*float32(i%5)))
				if age > .25 {
					gleam(q, .084*(1-v), rl.Fade(tint, fade))
				}
				if u < 1 {
					rl.DrawSphereEx(at(d, x*.93, h*.67), .038, 3, 4, rl.Fade(rgb(0xc5ac90), strength))
				}
			}
		}
	}
	for _, pulse := range s.LightPulses {
		age := t - float32(pulse.Tick)/p.TickRate
		if age < 0 || age >= .5 {
			continue
		}
		u := age * 2
		if pulse.Skill == p.HolyFire {
			q := worldPosition(pulse.Center, .87)
			gleam(q, .75*(1-u), rl.Fade(white, 1-u))
			r.flames.add(flame{q, point3{}, 1.05, 1.35, float32(pulse.Tick % 503), (1 - u) * r.skillLight.decorativeOpacity(q), sacredFire})
		}
		for _, hit := range pulse.Foes {
			q := hit.At
			for _, e := range s.Enemies {
				if e.ID == hit.ID && !e.Dead {
					q = e.Position
					break
				}
			}
			if !r.dungeon.LineClear(pulse.Center, q) {
				continue
			}
			side := pulse.Center.Sub(hit.At).Normalize()
			if pulse.Skill == p.Wave {
				gleam(worldPosition(q.Add(side.Mul(.39)), 1.12), .51*max(0, 1-2*u), rl.Fade(rgb(0xffedb5), 1-u))
			} else {
				gleam(worldPosition(q, .32+u), .36*(1-u), rl.Fade(rgb(0xff9749), 1-u))
			}
		}
		for _, hit := range pulse.Allies {
			if !r.dungeon.LineClear(pulse.Center, hit.At) {
				continue
			}
			if pulse.Skill == p.Wave {
				for j := range 10 {
					q := hit.At.Add(compass(j * 6).Mul(.36 + .51*u))
					if r.dungeon.LineClear(hit.At, q) {
						rl.DrawLine3D(worldPosition(q, .28+u), worldPosition(q.Add(compass(j*6+19).Mul(.24)), .46+u), rl.Fade(rgb(0xdac6a0), 1-u))
					}
				}
			} else if pulse.Grant {
				for j := range 6 {
					gleam(worldPosition(hit.At.Add(compass(j*11).Mul(.59)), .15+1.64*u), .125, rl.Fade(rl.SkyBlue, 1-u))
				}
			} else {
				for j := range 6 {
					v := max(0, min(1, u*1.52-float32(j)*.064))
					q := pulse.Center.Add(hit.At.Sub(pulse.Center).Mul(v))
					gleam(worldPosition(q, .12+v*v*v), .11, rl.Fade(rgb(0xc2ffe8), 1-u))
				}
			}
		}
	}
}
