package dungeon

import (
	"math"

	p "dungeonforge/internal/protocol"
)

// GroundReach returns the uninterrupted length of a floor ray in one room.
// Use the same geometry for fissure damage and transient floor meshes. Unlike
// a sampled projectile line this includes solid furniture, even a thin edge
// or a rotated prop that falls between two ordinary movement samples.
func (d *Dungeon) GroundReach(room p.RoomID, origin, dir p.Vec2, reach float32) float32 {
	r := d.Room(room)
	if r == nil || !r.Bounds.Contains(origin) || reach <= 0 {
		return 0
	}
	dir = dir.Normalize()
	if dir == (p.Vec2{}) {
		return 0
	}
	limit := reach
	// A room is convex: no ray may continue into the corridor or a second
	// room, even if the intervening door happens to be open.
	if dir.X > 0 {
		limit = min(limit, (r.Bounds.Max.X-origin.X)/dir.X)
	}
	if dir.X < 0 {
		limit = min(limit, (r.Bounds.Min.X-origin.X)/dir.X)
	}
	if dir.Y > 0 {
		limit = min(limit, (r.Bounds.Max.Y-origin.Y)/dir.Y)
	}
	if dir.Y < 0 {
		limit = min(limit, (r.Bounds.Min.Y-origin.Y)/dir.Y)
	}
	cut := func(entry float32) {
		// Floor and prop faces should not overlap at the boundary. This
		// tolerance is a millimetre in world units, not a sampling interval.
		limit = min(limit, max(float32(0), entry-.001))
	}
	box := func(v, axis, half p.Vec2) {
		lo, hi := float32(0), limit
		if !groundSlab(v.X, axis.X, half.X, &lo, &hi) || !groundSlab(v.Y, axis.Y, half.Y, &lo, &hi) {
			return
		}
		cut(lo)
	}
	for _, prop := range d.Props {
		v := origin.Sub(prop.Position)
		if prop.Radius > 0 {
			// Project onto the ray. Using the perpendicular distance avoids
			// subtracting almost equal squared lengths for narrow circles.
			side := v.Dot(dir.Perp())
			discr := prop.Radius*prop.Radius - side*side
			if discr < 0 {
				continue
			}
			along := -v.Dot(dir)
			half := float32(math.Sqrt(float64(discr)))
			if along+half >= 0 && along-half <= limit {
				cut(along - half)
			}
			continue
		}
		axis := dir
		if prop.Yaw != 0 {
			s, c := math.Sincos(float64(prop.Yaw))
			rotate := func(v p.Vec2) p.Vec2 {
				return p.Vec2{X: v.X*float32(c) - v.Y*float32(s), Y: v.Y*float32(c) + v.X*float32(s)}
			}
			v, axis = rotate(v), rotate(axis)
		}
		box(v, axis, prop.Half)
	}
	for _, door := range d.Doors {
		if !door.Blocked() {
			continue
		}
		v, n := origin.Sub(door.Position), door.Inward
		t := n.Perp()
		box(p.Vec2{X: v.Dot(t), Y: v.Dot(n)}, p.Vec2{X: dir.Dot(t), Y: dir.Dot(n)}, p.Vec2{X: door.Width / 2, Y: .22})
	}
	return limit
}

func groundSlab(v, axis, half float32, lo, hi *float32) bool {
	if axis == 0 {
		return v >= -half && v <= half
	}
	a, b := (-half-v)/axis, (half-v)/axis
	*lo = max(*lo, min(a, b))
	*hi = min(*hi, max(a, b))
	return *lo <= *hi
}
