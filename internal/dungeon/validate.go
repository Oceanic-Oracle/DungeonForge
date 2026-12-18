package dungeon

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
)

// The chain has disjoint Y intervals by validateRoute and positive extents.
// Prove a continuous walk along the central aisle, detouring around each basin.
// Only the current room and its two adjacent corridors intersect this sweep.
func validateCandidate(l Layout, standard bool) error {
	d, err := l.NewDungeon()
	if err != nil {
		return err
	}
	if _, err = d.Public().Install(); err != nil {
		return err
	}
	for _, p := range d.Props {
		if d.FindRoom(p.Position) == "" {
			return fmt.Errorf("corridor obstructed")
		}
	}
	route := d.Route()
	if len(route) != 2*len(encounters)+2 || len(d.Fountains) != len(encounters)+btoi(standard) {
		return fmt.Errorf("wrong route length")
	}
	const radius = config.PlayerRadius
	for i, r := range route {
		b := r.Bounds
		if b.Center().X != 0 || b.Max.X < 6 || b.Max.Y-b.Min.Y < 10 {
			return fmt.Errorf("undersized room %s", r.ID)
		}
		if i > 0 && i < len(route)-1 && ((i%2 == 1 && r.Role != RoleCombat) || (i%2 == 0 && r.Role != RoleRest)) {
			return fmt.Errorf("role %s", r.ID)
		}
		if r.Combat() && r.State != RoomIdle || !r.Combat() && r.State != RoomCleared {
			return fmt.Errorf("wrong initial state %s", r.ID)
		}
		for _, door := range d.RoomDoors(r) {
			if door.Closed != (r.Combat() && d.IsExit(door.ID)) {
				return fmt.Errorf("wrong lock %s", door.ID)
			}
		}
		if r.Combat() != (len(r.Spawns) > 0) {
			return fmt.Errorf("empty encounter %s", r.ID)
		}
		local := Dungeon{Rooms: []*Room{r}}
		for _, p := range d.Props {
			if !b.Contains(p.Position) {
				continue
			}
			if !standard {
				extent := max(p.Radius, p.Half.Length())
				if p.Position.X-extent < b.Min.X || p.Position.X+extent > b.Max.X || p.Position.Y-extent < b.Min.Y || p.Position.Y+extent > b.Max.Y {
					return fmt.Errorf("prop outside %s", r.ID)
				}
				for _, q := range local.Props {
					if q.Overlaps(p.Position, extent) {
						return fmt.Errorf("prop collision %s", r.ID)
					}
				}
			}
			local.Props = append(local.Props, p)
		}
		for j, s := range r.Spawns {
			def, ok := config.Monsters[s.Kind]
			if !ok || !b.Contains(s.Position) || s.Position.Y < b.Min.Y+4 || !local.CanOccupy(s.Position, def.Radius) {
				return fmt.Errorf("unsafe spawn %s", r.ID)
			}
			for _, other := range r.Spawns[:j] {
				if s.Position.Distance(other.Position) < def.Radius+config.Monsters[other.Kind].Radius {
					return fmt.Errorf("stacked enemies %s", r.ID)
				}
			}
		}
		for _, x := range []float32{-1.5, 0, 1.5} {
			if !local.CanOccupy(protocol.Vec2{X: x, Y: b.Min.Y + 2}, radius) {
				return fmt.Errorf("gather %s", r.ID)
			}
		}
		pos := d.Start
		if i > 0 {
			c := d.Corridors[d.Transitions[i-1].Corridor]
			if c.Min.X != -passageHalfWidth || c.Max.X != passageHalfWidth || c.Max.Y-c.Min.Y != passageLength {
				return fmt.Errorf("passage %s", r.ID)
			}
			local.Corridors = append(local.Corridors, c)
			pos = c.Center()
		}
		end := b.Center()
		if i < len(route)-1 {
			c := d.Corridors[d.Transitions[i].Corridor]
			local.Corridors = append(local.Corridors, c)
			end = c.Center()
		}
		for _, door := range d.RoomDoors(r) {
			local.Doors = map[string]*Door{door.ID: door}
			door.Closed = true
			for _, x := range []float32{-1.4, 0, 1.4} {
				a := door.Position.Add(protocol.Vec2{X: x, Y: -1.5})
				if local.Move(a, protocol.Vec2{Y: 3}, radius).Y >= door.Position.Y || local.LineClear(a, a.Add(protocol.Vec2{Y: 3})) {
					return fmt.Errorf("gate leak %s", door.ID)
				}
			}
			door.Closed = false
		}
		local.Doors = nil
		path := []protocol.Vec2{}
		if r.Role == RoleRest {
			f := d.Fountains[i/2-1]
			if f.Position != b.Center() || f.ID != fmt.Sprintf("fountain_%d", i/2) {
				return fmt.Errorf("fountain %s", r.ID)
			}
			for _, v := range []protocol.Vec2{{X: -2}, {X: 2}, {Y: 2}, {Y: -2}} {
				if !local.CanOccupy(f.Position.Add(v), radius) {
					return fmt.Errorf("revive %s", r.ID)
				}
			}
			for _, v := range []protocol.Vec2{{Y: -2}, {X: 2.5, Y: -2}, {X: 2.5, Y: 2}, {Y: 2}} {
				path = append(path, f.Position.Add(v))
			}
		}
		for _, to := range append(path, end) {
			if local.Move(pos, to.Sub(pos), radius).Distance(to) > .02 {
				return fmt.Errorf("blocked path %s", r.ID)
			}
			pos = to
		}
	}
	return nil
}
func btoi(v bool) int {
	if v {
		return 1
	}
	return 0
}
