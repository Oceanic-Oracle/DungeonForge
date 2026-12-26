package view

import p "dungeonforge/internal/protocol"

// DashRoute is a read-only view of the actual movement polyline. Most dashes
// are straight and no extra points are transmitted or allocated.
type DashRoute struct {
	Effect p.DashEffect
	Length float32
}

func Route(d p.DashEffect) (r DashRoute) {
	r.Effect = d
	prev := d.From
	for _, v := range d.Bends {
		r.Length += prev.Distance(v)
		prev = v
	}
	r.Length += prev.Distance(d.To)
	return
}
func (r DashRoute) node(i int) p.Vec2 {
	if i == len(r.Effect.Bends) {
		return r.Effect.To
	}
	return r.Effect.Bends[i]
}

// At returns the position and tangent at an arc distance.
func (r DashRoute) At(distance float32) (p.Vec2, p.Vec2) {
	prev := r.Effect.From
	for i := 0; i <= len(r.Effect.Bends); i++ {
		v := r.node(i)
		d := v.Sub(prev)
		n := d.Length()
		if n > 0 && (distance <= n || i == len(r.Effect.Bends)) {
			u := d.Mul(1 / n)
			return prev.Add(u.Mul(max(0, min(n, distance)))), u
		}
		distance -= n
		prev = v
	}
	return r.Effect.To, p.Vec2{}
}

// Travel never emits a trace ahead of the rendered actor or beyond a wall.
func (r DashRoute) Travel(at p.Vec2) float32 {
	prev := r.Effect.From
	var sum, out float32
	best := float32(1e30)
	for i := 0; i <= len(r.Effect.Bends); i++ {
		v := r.node(i)
		d := v.Sub(prev)
		n := d.Length()
		if n > 0 {
			u := d.Mul(1 / n)
			along := max(0, min(n, at.Sub(prev).Dot(u)))
			diff := at.Sub(prev.Add(u.Mul(along)))
			if q := diff.Dot(diff); q < best {
				best = q
				out = sum + along
			}
		}
		prev = v
		sum += n
	}
	return out
}

// Only render the eased pose in Draw. The snapshot exposed to camera, aim and
// gameplay input is exactly the same interpolated position as before.
func (i *Interpolator) DashPresentation(s p.Snapshot) p.Snapshot {
	if !i.ready || len(s.Dashes) == 0 || i.latest.Tick != s.Tick || i.previous.Tick >= s.Tick {
		return s
	}
	t := float32((s.SwarmTick - float64(i.previous.Tick)) / float64(s.Tick-i.previous.Tick))
	if t <= 0 || t >= 1 {
		return s
	}
	sampleDashes(i.previous, i.latest, &s, t)
	return s
}

func sampleDashes(old, latest p.Snapshot, out *p.Snapshot, alpha float32) {
	if latest.Tick <= old.Tick {
		return
	}
	players, enemies := false, false
	for _, e := range latest.Dashes {
		if e.Teleport || e.StartTick < old.Tick || e.StartTick > latest.Tick {
			continue
		}
		// The same event is included in several updates. Only change the
		// interpolation interval that actually contained the displacement.
		seen := false
		for _, d := range old.Dashes {
			if d.EntityID == e.EntityID && d.StartTick == e.StartTick {
				seen = true
				break
			}
		}
		if seen {
			continue
		}
		// A simultaneous boss shove has its own impact-clock sampler.
		pushed := false
		for _, h := range latest.Hits {
			if h.Boss && h.TargetID == e.EntityID && h.BossPush.Dot(h.BossPush) > 0 && h.Tick >= old.Tick {
				pushed = true
				break
			}
		}
		if pushed {
			continue
		}
		sample := func(prev, next p.Vec2) p.Vec2 {
			route := Route(e)
			if route.Length < .08 {
				return lerp(prev, next, alpha)
			}
			// A planted push-off, quick extension and soft stop, independent
			// of display FPS. Keep normal movement on either side of the event.
			t := alpha + alpha*(1-alpha)*(.20+.75*alpha)
			// Include the small ordinary steps before/after the dash as
			// endpoint segments, not a side offset through a clipped corner.
			lead, tail := prev.Distance(e.From), next.Distance(e.To)
			distance := t * (lead + route.Length + tail)
			if distance < lead {
				return lerp(prev, e.From, distance/lead)
			}
			if distance > lead+route.Length && tail > 0 {
				return lerp(e.To, next, min(1, (distance-lead-route.Length)/tail))
			}
			pos, _ := route.At(distance - lead)
			return pos
		}
		for i := range out.Players {
			if out.Players[i].ID == e.EntityID {
				for _, b := range old.Players {
					if b.ID == e.EntityID {
						if !players {
							out.Players = append([]p.PlayerState(nil), out.Players...)
							players = true
						}
						out.Players[i].Position = sample(b.Position, latest.Players[i].Position)
						break
					}
				}
				break
			}
		}
		for i := range out.Enemies {
			if out.Enemies[i].ID == e.EntityID {
				for _, b := range old.Enemies {
					if b.ID == e.EntityID {
						if !enemies {
							out.Enemies = append([]p.EnemyState(nil), out.Enemies...)
							enemies = true
						}
						out.Enemies[i].Position = sample(b.Position, latest.Enemies[i].Position)
						break
					}
				}
				break
			}
		}
	}
}
