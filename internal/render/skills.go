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
	r.flames.wake.used = 0
	now := float32(s.Tick) / protocol.TickRate
	for _, a := range s.Areas {
		if draw := expandedVisuals[a.Skill]; draw != nil {
			draw(r, s, a)
			continue
		}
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
				r.drawSwordWave(a, frameTime(s))
			}
			continue
		case protocol.Dash:
			r.holyTrail(a, frameTime(s))
			continue
		case protocol.Cleave:
			drawContacts(a, frameTime(s))
			continue
		case protocol.Shout:
			r.drawShoutGround(s, a)
			continue
		case protocol.HolyFire:
			continue
		case protocol.PowerShot:
			r.skillLight.powerImpact(a, frameTime(s))
			continue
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
			r.effects.aura.draw(p, frameTime(s), r.stylized == nil, &r.flames, r.skillLight.decorativeOpacity(worldPosition(p.Position, 1.1)))
		}
	}
	for _, e := range s.Enemies {
		if e.Dead {
			continue
		}
		if e.RootUntil > now {
			drawSnare(e.Position)
		}

		stunned := enemyStunVisible(s, e)
		if e.TauntUntil > now && !stunned {
			ring(e.Position, 1.98, .4, rl.Red)
		}
		if stunned {
			at, scale := r.enemyStunHead(s, e)
			drawStunStatus(at, swarmTime(s), e.ID, scale)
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
			r.drawRangerModel(worldPosition(g.Position, modelBob(g.Velocity, g.ID)), point3{}, yaw, white, g.Velocity, g.ID)
		}
	}
	if r.stylized != nil {
		r.stylized.setFloat("ghost", 0)
	}
	r.ghost = false
}
