package dungeon

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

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

const portalArrivalOffset = float32(1.55)

// A north-wall portal is placed beside the first north opening, if any.
func (d *Dungeon) portalNorthDoor(r *Room) *Door {
	for _, id := range r.DoorIDs {
		g := d.Doors[id]
		if g != nil && g.Position.Y == r.Bounds.Min.Y {
			return g
		}
	}
	return nil
}

// Historical preferred mount. Its
// opposite-side fallback avoided a prop but did not check room side walls.
func (d *Dungeon) referencePortalWall(r *Room) p.Vec2 {
	at := p.Vec2{X: r.Bounds.Center().X, Y: r.Bounds.Min.Y + .4}
	if g := d.portalNorthDoor(r); g != nil {
		gap := g.Width*.5 + 2.35
		at.X = g.Position.X + gap
		landing := at.Add(p.Vec2{Y: portalArrivalOffset})
		for _, prop := range d.Props {
			if prop.Overlaps(landing, 1.65) {
				at.X = g.Position.X - gap
				break
			}
		}
	}
	return at
}

// The full hero footprint must fit in the room and clear props/doorway.
// This is derived from static public geometry rather than CanOccupy: the
// latter also observes mutable door/reward/boss locks. A portal's visual
// mount and arrival point must never shift as those locks change or differ
// between peers receiving snapshots at different times.
func (d *Dungeon) staticPortalMountSafe(r *Room, wall p.Vec2) bool {
	at, b, rad := wall.Add(p.Vec2{Y: portalArrivalOffset}), r.Bounds, config.PlayerRadius
	if at.X-rad < b.Min.X || at.X+rad > b.Max.X || at.Y-rad < b.Min.Y || at.Y+rad > b.Max.Y {
		return false
	}
	for _, prop := range d.Props {
		if prop.Overlaps(at, rad) {
			return false
		}
	}
	for _, id := range r.DoorIDs {
		if g := d.Doors[id]; g != nil && g.Position.Y == b.Min.Y && g.Position.Distance(wall) < g.Width*.5+1.85 {
			return false
		}
	}
	return true
}

// Both peers derive the same wall mount and arrival point. Keep the old
// preferred mount exactly whenever it is safe; otherwise try the opposite
// authored side, then a deterministic nearby position on the north wall.
// This repairs an invalid arrival without changing portal IDs, room geometry,
// generator RNG/selection or the transmitted public map.
func (d *Dungeon) PortalWall(r *Room) p.Vec2 {
	preferred := d.referencePortalWall(r)
	if d.staticPortalMountSafe(r, preferred) {
		return preferred
	}
	if g := d.portalNorthDoor(r); g != nil {
		other := preferred
		gap := g.Width*.5 + 2.35
		if preferred.X > g.Position.X {
			other.X = g.Position.X - gap
		} else {
			other.X = g.Position.X + gap
		}
		if d.staticPortalMountSafe(r, other) {
			return other
		}
	}
	// An unusual/custom room may obstruct both authored mounts. Search
	// the usable wall, preferring the closest legal place to the original.
	// Leave the historical point if no safe mount exists: the server checks
	// the actual arrival before changing a hero's position.
	lo, hi := r.Bounds.Min.X+config.PlayerRadius, r.Bounds.Max.X-config.PlayerRadius
	best, distance := preferred, float32(1e9)
	consider := func(x float32) {
		at := p.Vec2{X: x, Y: preferred.Y}
		if gap := abs(x - preferred.X); gap < distance && d.staticPortalMountSafe(r, at) {
			best, distance = at, gap
		}
	}
	if lo <= hi {
		consider(max(lo, min(hi, preferred.X)))
		for x := lo; x <= hi; x += .125 {
			consider(x)
		}
		consider(hi)
	}
	return best
}

// Arrive just inside the room, in front of the upright gate.
func (d *Dungeon) PortalPosition(r *Room) p.Vec2 {
	return d.PortalWall(r).Add(p.Vec2{Y: portalArrivalOffset})
}
