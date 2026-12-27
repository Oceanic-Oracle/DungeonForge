package dungeon

import (
	"slices"

	p "dungeonforge/internal/protocol"
)

// Bend the layout a row at a time away from the first spring. All objects
// move with their rooms. Keep each altar spur rigid, including Morgrave.
func (l *Layout) spreadWings(seed int64, attempt int) {
	origin := l.Rooms[2].Bounds.Center()
	forward := origin.Sub(l.Rooms[1].Bounds.Center()).Normalize()
	side := forward.Perp()
	rng := stream(seed, attempt, 15, "maze/wings")
	offsets := make([]p.Vec2, len(l.Rooms))
	for i := 1; i < len(offsets); i++ {
		bend := float32(2 + rng.IntN(4))
		if rng.IntN(2) == 0 {
			bend = -bend
		}
		offsets[i] = offsets[i-1].Add(forward.Mul(float32(1 + rng.IntN(5)))).Add(side.Mul(bend))
	}
	move := make(map[p.RoomID]p.Vec2)
	for _, r := range l.Rooms[6:] {
		if r.Role == RoleAltar || r.Role == RoleMiniboss {
			continue
		}
		v := r.Bounds.Center().Sub(origin)
		row, col := int(v.Dot(forward)/30), v.Dot(side)/30
		move[r.ID] = offsets[row].Add(side.Mul(col * 3))
	}
	d := (*Dungeon)(l)
	for _, e := range l.Transitions {
		if role := d.Room(e.To).Role; role == RoleMiniboss || role == RoleAltar {
			move[e.To] = move[e.From]
		}
	}
	for i, prop := range l.Props {
		l.Props[i].Position = prop.Position.Add(move[d.FindRoom(prop.Position)])
	}
	for i, f := range l.Fountains {
		l.Fountains[i].Position = f.Position.Add(move[d.FindRoom(f.Position)])
	}
	for _, r := range l.Rooms[6:] {
		delta := move[r.ID]
		r.Bounds.Min, r.Bounds.Max = r.Bounds.Min.Add(delta), r.Bounds.Max.Add(delta)
		for _, roster := range [][]Spawn{r.Spawns, r.partyPlan} {
			for i := range roster {
				roster[i].Position = roster[i].Position.Add(delta)
			}
		}
		for _, wave := range r.Waves {
			for j := range wave.Points {
				wave.Points[j] = wave.Points[j].Add(delta)
			}
		}
	}
}

// Keep the graph, opening fork and authored boss/altar approaches intact.
func (l *Layout) shapeHalls(seed int64, attempt int) {
	l.spreadWings(seed, attempt)
	d := (*Dungeon)(l)
	fixed := map[p.RoomID]bool{}
	for _, r := range l.Rooms {
		if r.Role == RoleFinal || r.Role == RoleMiniboss || r.Role == RoleAltar {
			for _, e := range d.Neighbors(r.ID) {
				fixed[e.To] = true
			}
		}
	}
	for _, r := range l.Rooms[6:] {
		if (r.Role != RoleCombat && r.Role != RoleRest) || len(r.Waves) > 0 {
			continue
		}
		rng := stream(seed, attempt, 15, "maze/hall/"+string(r.ID))
		// Narrow galleries, square chambers and wide cross halls. Reserve
		// more space for large formations and less around a single spring.
		minimum := 8
		if len(r.Spawns) >= 4 {
			minimum = 10
		}
		if r.Role == RoleRest {
			minimum = 7
		}
		old := r.Bounds.Center()
		// The two recessed arches need at least six metres between walls.
		// Account for neighbors already shifted, as well as fixed arenas.
		mx, my := 13, 13
		for _, e := range d.Neighbors(r.ID) {
			b := d.Room(e.To).Bounds
			v := b.Center().Sub(old)
			if abs(v.X) > abs(v.Y) {
				mx = min(mx, int(abs(v.X)-(b.Max.X-b.Min.X)/2)-6)
			} else {
				my = min(my, int(abs(v.Y)-(b.Max.Y-b.Min.Y)/2)-6)
			}
		}
		axis := func(limit int) (float32, float32) {
			// A rejected site must reach CheckMaze, even when two
			// adjacent envelopes leave no room for a valid hall.
			limit = max(limit, minimum)
			maximum := limit
			if r.Role == RoleRest {
				maximum = min(10, limit)
			}
			h := minimum + rng.IntN(maximum-minimum+1)
			margin := min(3, limit-h)
			if fixed[r.ID] {
				margin = 0
			}
			return float32(h), float32(rng.IntN(2*margin+1) - margin)
		}
		hx, dx := axis(mx)
		hy, dy := axis(my)
		half := p.Vec2{X: hx, Y: hy}
		center := old.Add(p.Vec2{X: dx, Y: dy})
		for i := range l.Props {
			prop := &l.Props[i]
			if !r.Bounds.Contains(prop.Position) {
				continue
			}
			offset := prop.Position.Sub(old)
			if prop.Kind != Basin {
				offset.X = (hx - 2) * signOf(offset.X)
				offset.Y = (hy - 2) * signOf(offset.Y)
			}
			prop.Position = center.Add(offset)
		}
		for i := range l.Fountains {
			if l.Fountains[i].Position == old {
				l.Fountains[i].Position = center
			}
		}
		for _, roster := range [][]Spawn{r.Spawns, r.partyPlan} {
			for i := range roster {
				v := roster[i].Position.Sub(old)
				v.X *= min(1, (hx-4)/6)
				v.Y *= min(1, (hy-4)/6)
				roster[i].Position = center.Add(v)
			}
		}
		r.Bounds = Rect{Min: center.Sub(half), Max: center.Add(half)}
		if r.Role == RoleCombat && rng.IntN(3) != 0 {
			l.placeColumns(r, rng.IntN(4))
		}
	}
	edges := l.Transitions
	l.Transitions, l.Corridors = nil, nil
	clear(l.Doors)
	for _, r := range l.Rooms {
		r.DoorIDs = nil
	}
	for _, e := range edges {
		l.link(d.Room(e.From), d.Room(e.To))
	}
}

func signOf(v float32) float32 {
	if v < 0 {
		return -1
	}
	return 1
}

// Keep the center cross clear for entry and pursuit. A column pair must
// fit the largest roster as well as solo, even when a rat changed species.
func (l *Layout) placeColumns(r *Room, shape int) {
	center := r.Bounds.Center()
	half := r.Bounds.Max.Sub(center)
	x, y := half.X*.46, half.Y*.46
	pairs := [][2]p.Vec2{
		{{X: -x, Y: -y}, {X: x, Y: -y}}, {{X: -x, Y: y}, {X: x, Y: y}},
		{{X: -x, Y: -y}, {X: x, Y: y}}, {{X: -x, Y: y}, {X: x, Y: -y}},
	}
	placed := false
	for i := 0; i < len(pairs); i++ {
		pair := pairs[(i+shape)%len(pairs)]
		a, b := center.Add(pair[0]), center.Add(pair[1])
		blocked := func(s Spawn) bool { return s.Position.Distance(a) < 1.9 || s.Position.Distance(b) < 1.9 }
		if slices.ContainsFunc(r.Spawns, blocked) || slices.ContainsFunc(r.partyPlan, blocked) {
			if placed {
				return
			}
			continue
		}
		l.Props = append(l.Props, Prop{Kind: Column, Position: a, Radius: .72}, Prop{Kind: Column, Position: b, Radius: .72})
		placed = true
		if shape != 0 || i != 0 {
			return
		}
	}
}
