package render

import (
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
func ring(pos protocol.Vec2, height, radius float32, c color.RGBA) {
	rl.DrawCircle3D(worldPosition(pos, height), radius, rl.Vector3{X: 1}, 90, c)
}
func (r *Renderer) drawSkills(s protocol.Snapshot) {
	r.flames.usedTrails = 0
	now := float32(s.Tick) / protocol.TickRate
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
			r.holyTrail(a, frameTime(s))
			continue
		case protocol.Cleave:
			drawContacts(a, frameTime(s))
			continue
		case protocol.HolyFire:
			continue
		case protocol.PowerShot:
			c = rl.Orange
			ring(a.Center, .55, a.Radius*(1-max(0, a.Until-now)/.35), gold)
		case protocol.Rain:
			drawVolley(a, frameTime(s))
			continue
		case protocol.Snare:
			c = rangerColor
		case protocol.Heal:
			c = rl.Lime
		case protocol.Wave, protocol.Sanctuary:
			continue
		case protocol.Aegis:
			continue
		}
		ring(a.Center, .12, a.Radius, c)
		ring(a.Center, .16, a.Radius-.12, c)
	}
	r.seals(s)
	for _, a := range r.effects.landed {
		drawVolley(a, frameTime(s))
	}
	for _, p := range s.Players {
		if p.EmpoweredArrow {
			ring(p.Position, 1.3, .65, rl.Lime)
		}
		if p.ID == r.effects.aura.owner && p.Class == protocol.Guardian {
			r.effects.aura.draw(p, frameTime(s), r.stylized == nil, &r.flames)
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
