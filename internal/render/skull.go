package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

// Generate the plume from this sample only. An interruption, seek or reconnect
// cannot leave particles belonging to the previous flight behind.
func skullTrail(e protocol.EnemyState) protocol.Vec2 {
	if e.Dead || (e.State != "move" && e.State != "track" && e.State != "dive") {
		return protocol.Vec2{}
	}
	return e.Velocity.Mul(-min(.25, 1.65/max(.01, e.Velocity.Length())))
}

func drawSkullFire(e protocol.EnemyState, h float32, phase float64, charge float32) {
	trail := skullTrail(e)
	if trail.Length() < .01 && e.ImpactTick == 0 {
		return
	}
	side := trail.Normalize().Perp()
	if side == (protocol.Vec2{}) {
		side = e.Aim.Sub(e.Position).Normalize().Perp()
	}
	for i := -2; i <= 2; i++ {
		f := float32(i)
		a := phase*.55 + float64(i)*2.1
		length := 1 - .135*abs32(f) + .17*float32(math.Sin(a))
		width := .12 + .055*charge - .016*abs32(f)
		point := func(t float32) point3 {
			sway := float32(math.Sin(a - float64(t)*5))
			p := e.Position.Add(trail.Mul(t * length)).Add(side.Mul(f*.125 + t*.19*sway))
			return worldPosition(p, h+.18+t*length*(.58+.46*charge)+t*.15*sway)
		}
		prev := point(0)
		for j, c := range [...]uint32{0xddffff, 0x68fff4, 0x27cedf, 0x517bec, 0x805abc} {
			u := float32(j+1) / 5
			next := point(u)
			rl.DrawCylinderEx(prev, next, width*(1.2-u), width*(1-u), 5, rl.Fade(rgb(c), 1-.67*u))
			prev = next
		}
		rl.DrawCylinderEx(point(1.09), point(1.19), .022, 0, 4, rgb(0x86faff))
	}
}

// The outer edge, not the centreline of the band, is the damage limit.
func skullBand(center protocol.Vec2, height, radius, width float32, tint color.RGBA) {
	base := worldPosition(center, height)
	at := func(d point3, r float32) point3 { return rl.Vector3Add(base, rl.Vector3Scale(d, r)) }
	inner := max(0, radius-width)
	prev := radial(0)
	for i := 1; i <= 64; i++ {
		d := radial(float64(i) * 2 * math.Pi / 64)
		surfaceQuad(at(prev, inner), at(prev, radius), at(d, radius), at(d, inner), tint)
		prev = d
	}
}

func drawSkullWarning(e protocol.EnemyState, tick float64) {
	if e.ImpactTick == 0 || tick >= float64(e.ImpactTick) {
		return
	}
	center := e.SwarmPoint
	tint := rgb(0xff5029)
	if e.State == "track" {
		tint = gold
	}
	rl.DrawCylinder(worldPosition(center, .08), config.BlastCore, config.BlastCore, .01, 48, rl.Fade(rl.Red, .32))
	ring(center, .1, config.BlastCore, rl.Orange)
	rl.DrawLine3D(worldPosition(e.Position, .12), worldPosition(center, .12), tint)
	skullBand(center, .11, config.BlastRadius, .072, tint)
	if e.State != "track" {
		skullBand(center, .13, config.BlastRadius*windup(e, tick), .035, rgb(0xffde82))
	}
}

func skullWave(e protocol.EnemyState, tick float64) (age, radius float32) {
	if !e.Dead || e.State != "exploded" || e.ImpactTick == 0 || tick < float64(e.ImpactTick) {
		return 0, 0
	}
	age = float32(tick - float64(e.ImpactTick))
	if age >= 14 {
		return 0, 0
	}
	u := min(1, age/8)
	return age, config.BlastRadius * (1 - .88*(1-u)*(1-u))
}

func drawSkullBlast(e protocol.EnemyState, tick float64) {
	age, radius := skullWave(e, tick)
	if radius == 0 {
		return
	}
	t := age / 14
	fade := 1 - t*t
	skullBand(e.Position, .15, radius, .34*fade, rl.Fade(rgb(0x34bfef), .42*fade))
	skullBand(e.Position, .16, radius, .079*fade, rl.Fade(rgb(0xbcfffc), fade))
	if age < 5 {
		rl.DrawSphereEx(worldPosition(e.Position, .54), .43*(1-age/5), 7, 9, rl.Fade(rgb(0xd0ffff), .78*(1-age/5)))
	}
	for i := 0; i < 18; i++ {
		d := radial(float64(i)*2.4 + float64(e.ID))
		reach := .19 + t*(1.16+.29*float32(i%5))
		y := max(.06, .53+(.85+.65*float32(i%4))*t-3.5*t*t)
		p := worldPosition(e.Position, y)
		p = rl.Vector3Add(p, rl.Vector3Scale(d, reach))
		spin := float64(i) + float64(t)*9
		axis := rl.Vector3Scale(d, float32(math.Cos(spin)))
		axis.Y = float32(math.Sin(spin))
		tip := rl.Vector3Add(p, rl.Vector3Scale(axis, .24*fade))
		rl.DrawCylinderEx(p, tip, .06*fade, .012*fade, 4, rl.Fade(rgb(0xffe6bc), fade))
	}
}
