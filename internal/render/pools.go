package render

import (
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

func carvePool(b *carving, q d.Pool) {
	at := func(i int) point3 {
		a := float64(i) * 2 * math.Pi / 128
		k := q.Radius(a)
		return v3(q.X+q.Width*k*float32(math.Cos(a)), .046, q.Y+q.Depth*k*float32(math.Sin(a)))
	}
	for i := range 128 {
		b.face(0xff0000, v3(q.X, .046, q.Y), at(i+1), at(i))
		b.paint[len(b.paint)-12] = 0
	}
}

// A drop keeps its own origin while the wave expands. Each new drop gets
// a different point in the guaranteed inner part of the irregular pool.
func waterDrop(q d.Pool, cycle int, seed float64) p.Vec2 {
	a := float64(cycle)*2.39996323 + seed + q.Phase
	r := .19 + .29*(.5+.5*math.Sin(float64(cycle)*4.27+seed))
	return p.Vec2{X: q.X + q.Width*float32(r*math.Cos(a)), Y: q.Y + q.Depth*float32(r*math.Sin(a))}
}

func poolRipples(r *d.Room, s p.Snapshot) {
	t := float32(swarmTime(s)) / p.TickRate
	c := r.Bounds.Center()
	for i, q := range d.Pools(r.PoolLayout()) {
		seed := float64(c.X)*.117 + float64(c.Y)*.43 + float64(i)*.97
		phase := t*(.74+.08*float32(i)) + .54*float32(i) + float32(math.Abs(seed))
		f := phase - float32(int(phase))
		at := waterDrop(q, int(phase), seed)
		at.Y *= r.InlayScale()
		at = c.Add(at)
		radius := min(float32(.74), q.Depth*.38)
		alpha := animStep(f*11) * (1 - f)
		ring(at, .071, .04+radius*f, rl.Fade(rgb(0xb3fffa), .71*alpha))
		if f > .18 {
			ring(at, .075, radius*(f-.18), rl.Fade(rgb(0x9fe5fe), .53*alpha))
		}
	}
	wake := func(id p.EntityID, pos, velocity p.Vec2) {
		if velocity.Length() < 1 || r.GroundAt(pos) != d.Cistern {
			return
		}
		for i := range 2 {
			f := t*2.35 + float32(i)*.5 + float32(id%9)*.117
			f -= float32(int(f))
			where := pos.Sub(velocity.Mul(.27 * f))
			if r.GroundAt(where) == d.Cistern {
				ring(where, .079, .13+.36*f, rl.Fade(rgb(0xc8ffff), .86*(1-f)))
			}
		}
	}
	for _, h := range s.Players {
		if h.RoomID == r.ID && !h.Dead {
			wake(h.ID, h.Position, h.Velocity)
		}
	}
	for _, e := range s.Enemies {
		if e.RoomID == r.ID && !e.Dead && e.State == "move" {
			wake(e.ID, e.Position, e.Velocity)
		}
	}
}
