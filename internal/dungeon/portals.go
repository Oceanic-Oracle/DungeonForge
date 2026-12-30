package dungeon

import p "dungeonforge/internal/protocol"

// Select the trio with the greatest minimum walking distance. Resolve ties
// by total distance and finally by the stable generation order of springs.
func (l *Layout) placePortals() {
	var springs []*Room
	for _, r := range l.Rooms {
		if r.Role == RoleRest {
			springs = append(springs, r)
		}
	}
	var sites [3]*Room
	best, total := 0, 0
	dist := make([]map[p.RoomID]int, len(springs))
	for i, a := range springs {
		dist[i] = l.walkDistances(a.ID)
		for j, b := range springs[:i] {
			for _, c := range springs[:j] {
				x, y, z := dist[i][b.ID], dist[i][c.ID], dist[j][c.ID]
				near, sum := min(x, y, z), x+y+z
				if near > best || near == best && sum > total {
					best, total = near, sum
					sites = [3]*Room{c, b, a}
				}
			}
		}
	}
	for i, r := range sites {
		if r != nil {
			r.Portal = i + 1
		}
	}
}

// Both peers derive the wall mount from public geometry. Center it on a
// solid north wall. Beside a doorway, pick the side clear of the brazier
// or cage, which can be close to the opening in the smallest halls.
func (d *Dungeon) PortalWall(r *Room) p.Vec2 {
	at := p.Vec2{X: r.Bounds.Center().X, Y: r.Bounds.Min.Y + .4}
	for _, id := range r.DoorIDs {
		g := d.Doors[id]
		if g == nil || g.Position.Y != r.Bounds.Min.Y {
			continue
		}
		gap := g.Width*.5 + 2.35
		at.X = g.Position.X + gap
		landing := at.Add(p.Vec2{Y: 1.55})
		for _, prop := range d.Props {
			if prop.Overlaps(landing, 1.65) {
				at.X = g.Position.X - gap
				break
			}
		}
		break
	}
	return at
}

// Arrive just inside the room, in front of the upright gate.
func (d *Dungeon) PortalPosition(r *Room) p.Vec2 {
	return d.PortalWall(r).Add(p.Vec2{Y: 1.55})
}
