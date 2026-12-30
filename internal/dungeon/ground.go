package dungeon

import (
	p "dungeonforge/internal/protocol"
	"math"
)

// Inlay coordinates are shared by the authoritative simulation and the mesh.
func (r *Room) InlayScale() float32 {
	return min(float32(1.45), (r.Bounds.Max.Y-r.Bounds.Min.Y-1)/14)
}

type Pool struct {
	X, Y, Width, Depth float32
	Phase              float64
}

// Index by room so that the server and the public map can pick the same
// shoreline without transmitting geometry or consuming generator randomness.
const PoolLayouts = 3

func (r *Room) PoolLayout() int {
	var n int
	for _, c := range r.ID {
		n = (n*10 + int(c)) % PoolLayouts
	}
	return n
}

func Pools(layout int) [3]Pool {
	switch layout {
	case 1:
		return [3]Pool{{-4.1, 2.25, 2.23, 2.13, 1.83}, {.46, -.5, 1.65, 3.78, 4.1}, {4.92, -2.85, 1.74, 1.47, 2.14}}
	case 2:
		return [3]Pool{{-2.85, 2.75, 3.94, 1.46, 3.35}, {-1.46, -3.4, 2.54, 1.63, 1.13}, {4.28, .36, 1.91, 2.87, 5.86}}
	default:
		return [3]Pool{{-3.18, -2.62, 2.88, 1.91, .73}, {3.18, 1.13, 2.94, 2.06, 2.5}, {-1.85, 4.52, 2.16, 1.18, 5.6}}
	}
}

func (q Pool) Radius(angle float64) float32 {
	t := angle + q.Phase
	return float32(1 + .19*math.Sin(3*t) + .11*math.Cos(5*t+.7) + .07*math.Sin(8*t) + .034*math.Cos(13*t))
}
func (q Pool) Contains(x, y float32) bool {
	u, v := (x-q.X)/q.Width, (y-q.Y)/q.Depth
	r2 := u*u + v*v
	if r2 > 2 {
		return false
	}
	a := q.Radius(math.Atan2(float64(v), float64(u)))
	return r2 <= a*a
}
func (r *Room) GroundAt(at p.Vec2) Region {
	if r == nil || r.Region == 0 || r.Role != RoleCombat || !r.Bounds.Contains(at) {
		return 0
	}
	delta := at.Sub(r.Bounds.Center())
	x, y := float32(math.Abs(float64(delta.X))), float32(math.Abs(float64(delta.Y/r.InlayScale())))
	switch r.Region {
	case Fortress:
		if x <= 1.41 && y <= 6 {
			return Fortress
		}
	case Catacombs:
		if x >= 2.86 && x <= 4.54 && (y <= 1.525 || y >= 2.275 && y <= 5.325) {
			return Catacombs
		}
	case Cistern:
		for _, q := range Pools(r.PoolLayout()) {
			if q.Contains(delta.X, delta.Y/r.InlayScale()) {
				return Cistern
			}
		}
	case Chapel:
		if x*x+y*y <= 4.16*4.16 {
			return Chapel
		}
	}
	return 0
}
