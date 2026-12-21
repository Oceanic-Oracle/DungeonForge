package render

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

// Listener must be in the actual approach, even if a parallel corridor is closer.
func approach(g dungeon.Door, c dungeon.Rect, p protocol.Vec2) float32 {
	delta := p.Sub(g.Position)
	if !c.Contains(p) && !(delta.Dot(g.Inward) >= 0 && delta.Dot(g.Inward) < dungeon.EntryClearance && abs32(delta.Dot(g.Inward.Perp())) <= g.Width/2) {
		return 0
	}
	x := max(float32(0), 1-max(float32(0), -delta.Dot(g.Inward))/6)
	return x * x * (3 - 2*x)
}

func (r *Renderer) drawThresholds(s protocol.Snapshot, listener protocol.Vec2) {
	var gain float32
	var source, spread protocol.Vec2
	t := float32(s.Tick) / protocol.TickRate
	for _, h := range s.Thresholds {
		room := r.dungeon.Room(h.Room)
		if room == nil || room.Visited {
			continue
		}
		for _, e := range r.dungeon.Neighbors(h.Room) {
			if !r.dungeon.Room(e.To).Visited {
				continue
			}
			g := r.dungeon.Opening(e)
			if listener.Distance(g.Position) > 22 {
				continue
			}
			drawShadows(g, h, t)
			if h.Horde {
				if v := approach(g, r.dungeon.Corridors[e.Corridor], listener); v > gain {
					gain = v
					source = g.Position.Add(g.Inward.Mul(1.4)).Sub(listener)
					spread = g.Inward.Perp().Mul(g.Width * .32)
				}
			}
		}
	}
	offset := rl.Vector3Subtract(r.camera.Position, r.camera.Target)
	right := protocol.Vec2{X: offset.Z, Y: -offset.X}.Normalize()
	var roar float32
	pan := float32(.5)
	for _, e := range s.Enemies {
		if !e.Dead && e.Kind == protocol.ExplodingSkull && e.ImpactTick != 0 {
			dir := e.Position.Sub(listener)
			v := (.35 + windup(e, swarmTime(s))) * (1 - dir.Length()/18)
			if v > roar {
				roar = v
				pan = ratPan(right, dir)
			}
		}
	}
	r.rats[3].update(roar, pan)
	for i := range r.rats[:3] {
		dir := source.Add(spread.Mul(float32(i - 1)))
		r.rats[i].update(gain, ratPan(right, dir))
	}
}

// Raylib uses 0 for hard right and 1 for hard left.
func ratPan(right, dir protocol.Vec2) float32 {
	return .5 - .42*right.Dot(dir.Normalize())
}

func drawShadows(g dungeon.Door, h protocol.Threshold, t float32) {
	n, u := g.Inward, g.Inward.Perp()
	at := func(x, z, y float32) rl.Vector3 { return worldPosition(g.Position.Add(u.Mul(x)).Add(n.Mul(z)), y) }
	edge := g.Width*.5 - .55
	if h.Horde {
		for i := 0; i < 7; i++ {
			f := float32(math.Mod(float64(t*(.8+.12*float32(i))+.37*float32(i)), 1))
			x := (2*f - 1) * edge
			rl.DrawCylinder(at(x, .28+.15*float32(i), .05), .13, .14, .025, 8, color.RGBA{8, 8, 13, uint8(200 * 4 * f * (1 - f))})
		}
	}
}
