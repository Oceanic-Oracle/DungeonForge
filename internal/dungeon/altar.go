package dungeon

import (
	"dungeonforge/internal/protocol"
	"fmt"
	"slices"
)

const altarCount = 3

// Keep the v5 encounters and stable room IDs. Reserve the original curse
// candidate and trim only ordinary combat leaves when near the wire limit.
func (l *Layout) addAltars(seed int64) {
	d := (*Dungeon)(l)
	reserved := d.MazeCurse(seed)
	for len(l.Rooms) > maxRooms-altarCount {
		var leaf *Room
		for _, r := range l.Rooms {
			if r != reserved && r.Role == RoleCombat && len(r.Waves) == 0 && len(d.Neighbors(r.ID)) == 1 && !slices.ContainsFunc(r.Spawns, func(s Spawn) bool { return s.Trait != "" }) {
				leaf = r
			}
		}
		if leaf == nil {
			return
		} // CheckMaze rejects the attempt.
		l.Rooms = slices.DeleteFunc(l.Rooms, func(r *Room) bool { return r == leaf })
		l.Props = slices.DeleteFunc(l.Props, func(p Prop) bool { return leaf.Bounds.Contains(p.Position) })
		edges := l.Transitions
		l.Transitions = nil
		l.Corridors = nil
		clear(l.Doors)
		for _, r := range l.Rooms {
			r.DoorIDs = nil
		}
		for _, e := range edges {
			if e.From != leaf.ID && e.To != leaf.ID {
				l.link(d.Room(e.From), d.Room(e.To))
			}
		}
	}
	type site struct {
		guard *Room
		pos   protocol.Vec2
	}
	var sites []site
	for _, r := range l.Rooms[6:] {
		danger, err := r.InitialDanger()
		if r == reserved || r.Role != RoleCombat || err != nil || danger.Band != High {
			continue
		}
		for _, v := range steps {
			dir := protocol.Vec2{X: float32(v.x), Y: float32(v.y)}
			pos := r.Bounds.Center().Add(dir.Mul(30))
			if peripheral(l.Rooms, pos, dir) {
				sites = append(sites, site{r, pos})
			}
		}
	}
	// Maximize the smallest pairwise separation. Stable iteration breaks ties.
	best := float32(0)
	var chosen [altarCount]site
	for i, a := range sites {
		for j, b := range sites[:i] {
			if a.guard == b.guard {
				continue
			}
			for _, c := range sites[:j] {
				if c.guard == a.guard || c.guard == b.guard {
					continue
				}
				gap := min(a.pos.Distance(b.pos), a.pos.Distance(c.pos), b.pos.Distance(c.pos))
				if gap > best {
					chosen = [altarCount]site{a, b, c}
					best = gap
				}
			}
		}
	}
	if best < 90 {
		return
	}
	half := protocol.Vec2{X: 10, Y: 10}
	for i, s := range chosen {
		r := &Room{ID: protocol.RoomID(fmt.Sprintf("altar%d", i+1)), Name: "Алтарь пробуждения", Role: RoleAltar, State: RoomCleared, Bounds: Rect{s.pos.Sub(half), s.pos.Add(half)}}
		l.Rooms = append(l.Rooms, r)
		l.link(s.guard, r)
	}
}

// The outward ray from the guard must be empty in the underlying grid.
func peripheral(rooms []*Room, pos, dir protocol.Vec2) bool {
	for _, r := range rooms {
		delta := r.Bounds.Center().Sub(pos)
		if r.Role != RoleAltar && delta.Dot(dir.Perp()) == 0 && delta.Dot(dir) >= 0 {
			return false
		}
	}
	return true
}

func checkAltars(d *Dungeon) error {
	guards := map[protocol.RoomID]bool{}
	var positions []protocol.Vec2
	for _, r := range d.Rooms {
		if r.Role != RoleAltar {
			continue
		}
		edges := d.Neighbors(r.ID)
		if len(edges) != 1 || edges[0].Entry == "" || r.State != RoomCleared {
			return fmt.Errorf("invalid altar entrance %s", r.ID)
		}
		g := d.Room(edges[0].To)
		danger, err := g.InitialDanger()
		if g.Role != RoleCombat || err != nil || danger.Band != High || guards[g.ID] {
			return fmt.Errorf("invalid altar guard %s", g.ID)
		}
		guards[g.ID] = true
		p := r.Bounds.Center()
		delta := p.Sub(g.Bounds.Center())
		if delta.Length() != 30 || delta.X*delta.Y != 0 || !peripheral(d.Rooms, p, delta.Normalize()) {
			return fmt.Errorf("interior altar %s", r.ID)
		}
		for _, q := range positions {
			if p.Distance(q) < 90 {
				return fmt.Errorf("clustered altars")
			}
		}
		positions = append(positions, p)
	}
	if len(positions) != altarCount {
		return fmt.Errorf("altar count %d", len(positions))
	}
	return nil
}
