package render

import (
	"dungeonforge/internal/combat"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

func (r *Renderer) modelTint(tint color.RGBA) color.RGBA {
	if r.ghost {
		return color.RGBA{255, 255, 255, 143}
	}
	return tint
}
func (r *Renderer) drawSkills(s protocol.Snapshot) {
	now := float32(s.Tick) / protocol.TickRate
	ring := func(pos protocol.Vec2, height, radius float32, c color.RGBA) {
		rl.DrawCircle3D(worldPosition(pos, height), radius, rl.Vector3{X: 1}, 90, c)
	}
	for _, a := range s.Areas {
		c := gold
		switch a.Skill {
		case protocol.BasicAttack:
			if len(a.Path) != 2 {
				continue
			}
			from, to := a.Path[0], a.Path[1]
			if a.Radius == 0 {
				rl.DrawCylinderEx(worldPosition(from, .95), worldPosition(to, .95), .045, .025, 6, gold)
				ring(to, .95, .35, white)
			} else {
				delta := to.Sub(from)
				side := delta.Normalize().Perp().Mul(a.Radius)
				t := min(float32(1), max(float32(0), 1-(a.Until-now)/.35))
				for _, sign := range []float32{-1, 1} {
					offset := side.Mul(sign)
					rl.DrawLine3D(worldPosition(from.Add(offset), .25), worldPosition(to.Add(offset), .25), gold)
					rl.DrawLine3D(worldPosition(from.Add(delta.Mul(t*t)).Add(offset), .55), worldPosition(from.Add(delta.Mul(t)), .85), white)
				}
			}
			continue
		case protocol.Dash:
			if len(a.Path) < 2 {
				continue
			}
			for j := 1; j < len(a.Path); j++ {
				start, end := a.Path[j-1], a.Path[j]
				d := end.Sub(start)
				side := d.Normalize().Perp()
				for _, offset := range []float32{-a.Radius, 0, a.Radius} {
					edge := side.Mul(offset)
					rl.DrawLine3D(worldPosition(start.Add(edge), .1), worldPosition(end.Add(edge), .1), rl.Orange)
				}
				for k := float32(0); k < d.Length(); k += .18 {
					pos := start.Add(d.Normalize().Mul(k)).Add(side.Mul(a.Radius * .6 * float32(math.Sin(float64(k*24)))))
					h := .3 + .16*float32(math.Sin(float64(now*13+k*7)))
					rl.DrawLine3D(worldPosition(pos, .1), worldPosition(pos, h), gold)
				}
			}
			ring(a.Path[0], .1, a.Radius, rl.Orange)
			ring(a.Path[len(a.Path)-1], .1, a.Radius, rl.Orange)
			continue
		case protocol.Cleave:
			if a.Direction == (protocol.Vec2{}) {
				ring(a.Center, .32, a.Radius, c)
				continue
			}
			prev := worldPosition(a.Center, .32)
			for i := 0; i <= 32; i++ {
				dir := combat.Rotate(a.Direction, float32(i-16)*math.Pi/32)
				next := worldPosition(a.Center.Add(dir.Mul(a.Radius)), .32)
				rl.DrawLine3D(prev, next, c)
				prev = next
			}
			rl.DrawLine3D(prev, worldPosition(a.Center, .32), c)
			continue
		case protocol.PowerShot, protocol.HolyFire:
			c = rl.Orange
			ring(a.Center, .55, a.Radius*(1-max(0, a.Until-now)/.35), gold)
		case protocol.Rain:
			c = mist
			if a.StrongFinal && a.Until-now <= .5 {
				c = gold
			}
			for i := 0; i < 24; i++ {
				pos := a.Center.Add(combat.Rotate(protocol.Vec2{Y: a.Radius * (.2 + float32(i%5)*.18)}, float32(i)*2.4))
				h := float32(math.Mod(float64(a.Until-now)*8+float64(i)*1.7, 4))
				rl.DrawLine3D(worldPosition(pos, h), worldPosition(pos, h+.65), white)
			}
		case protocol.Snare:
			c = rangerColor
		case protocol.Heal, protocol.Sanctuary:
			c = rl.Lime
		case protocol.Wave:
			c = white
		case protocol.Aegis:
			c = rl.SkyBlue
		}
		ring(a.Center, .12, a.Radius, c)
		ring(a.Center, .16, a.Radius-.12, c)
	}
	for _, p := range s.Players {
		if p.EmpoweredArrow {
			ring(p.Position, 1.3, .65, rl.Lime)
		}
		if p.AvatarUntil > now {
			ring(p.Position, 1.9, .61, gold)
			ring(p.Position, .2, .9, gold)
		}
		if p.HasteUntil > now {
			ring(p.Position, .15, .78, rl.Orange)
		}
	}
	for _, e := range s.Enemies {
		if e.Dead {
			continue
		}
		if e.RootUntil > now {
			drawSnare(e.Position)
		}
		if e.BurnUntil > now {
			ring(e.Position, .85, .67, rl.Orange)
		}
		if e.TauntUntil > now {
			ring(e.Position, 1.98, .4, rl.Red)
		}
		if e.State == "stunned" {
			ring(e.Position, 2.1, .48, gold)
		}
		if e.SlowUntil > now {
			ring(e.Position, .15, .8, rl.SkyBlue)
		}
	}
	if len(s.Ghosts) == 0 {
		return
	}
	r.ghost = true
	if r.stylized != nil {
		r.stylized.setFloat("ghost", 1)
	}
	for _, g := range s.Ghosts {
		if r.stylized != nil {
			r.stylized.DrawPlayer(g, s.Tick)
		} else {
			yaw := float32(math.Atan2(float64(g.Aim.X), float64(g.Aim.Y)))
			r.drawRangerModel(worldPosition(g.Position, modelBob(g.Velocity, g.ID)), yaw, white, g.Velocity, g.ID)
		}
	}
	if r.stylized != nil {
		r.stylized.setFloat("ghost", 0)
	}
	r.ghost = false
}
