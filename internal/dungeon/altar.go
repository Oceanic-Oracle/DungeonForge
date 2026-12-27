package dungeon

import (
	"dungeonforge/internal/protocol"
	"fmt"
	"slices"
)

const altarCount = 3

// Keep the v5 encounters and stable room IDs. Reserve the original curse
// candidate and trim only ordinary combat leaves when near the wire limit.
// The v11 route needs four extra rooms (three altars and one arena).
func (l *Layout) addAltars(seed int64, attempt int) {
	d := (*Dungeon)(l)
	reserved := d.MazeCurse(seed)
	for len(l.Rooms) > maxRooms-altarCount-1 {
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
	// Keep the three original altar sites when possible. A separate stream
	// selects one outward extension; only the chosen altar changes position.
	// Validate the final position, not merely the intermediate arena.
	candidates := make([]int, 0, altarCount)
	for i, site := range chosen {
		outer := site.pos.Add(site.pos.Sub(site.guard.Bounds.Center()))
		clear := true
		for j, other := range chosen {
			if i != j && outer.Distance(other.pos) < 90 {
				clear = false
				break
			}
		}
		if clear {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return
	}
	selected := candidates[stream(seed, attempt, mazeMorgravePlacementVersion, "maze/morgrave-altar").IntN(len(candidates))]
	half := protocol.Vec2{X: 10, Y: 10}
	for i, s := range chosen {
		if i == selected {
			// The empty peripheral site receives a full-size, separate combat
			// arena. Both exits are ordinary battle gates; no special lock
			// logic or inventory prerequisite is introduced.
			arenaHalf := protocol.Vec2{X: 12, Y: 12}
			arena := &Room{ID: "morgrave", Name: "Зал костей", Role: RoleMiniboss, State: RoomIdle, Bounds: Rect{Min: s.pos.Sub(arenaHalf), Max: s.pos.Add(arenaHalf)}, Spawns: []Spawn{{Kind: protocol.Morgrave, Position: s.pos}}}
			l.Rooms = append(l.Rooms, arena)
			l.link(s.guard, arena)
			for _, corner := range []protocol.Vec2{{X: -10, Y: -10}, {X: 10, Y: 10}} {
				l.Props = append(l.Props, Prop{Kind: Brazier, Position: s.pos.Add(corner), Radius: .35})
			}
			s.pos = s.pos.Add(s.pos.Sub(s.guard.Bounds.Center()))
			s.guard = arena
		}
		r := &Room{ID: protocol.RoomID(fmt.Sprintf("altar%d", i+1)), Name: "Алтарь пробуждения", Role: RoleAltar, State: RoomCleared, Bounds: Rect{Min: s.pos.Sub(half), Max: s.pos.Add(half)}}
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

// A reachability proof on the authoritative graph, with one optional blocked
// vertex. As in CheckMaze, do not expand the final encounter: entering it can
// end the run and must not be required to reach another altar.
func reachableBeforeFinal(d *Dungeon, blocked protocol.RoomID) map[protocol.RoomID]bool {
	start := d.FindRoom(d.Start)
	seen := map[protocol.RoomID]bool{start: true}
	q := []protocol.RoomID{start}
	for i := 0; i < len(q); i++ {
		if d.Room(q[i]).Role == RoleFinal {
			continue
		}
		for _, e := range d.Neighbors(q[i]) {
			if e.To != blocked && !seen[e.To] {
				seen[e.To] = true
				q = append(q, e.To)
			}
		}
	}
	return seen
}

func checkAltars(d *Dungeon) error {
	// Validate the single miniboss's degree and its inbound guard separately
	// from ordinary altar guardians. No altar can share the arena, nor can
	// it be an articulation point on any other branch.
	var mini, final *Room
	for _, r := range d.Rooms {
		switch r.Role {
		case RoleMiniboss:
			if mini != nil || !matchesGroup(r, []protocol.EnemyKind{protocol.Morgrave}) || r.Spawns[0].Elite || r.Spawns[0].Position != r.Bounds.Center() {
				return fmt.Errorf("invalid Morgrave encounter %s", r.ID)
			}
			mini = r
		case RoleFinal:
			final = r
		}
	}
	if mini == nil || final == nil || len(d.Neighbors(mini.ID)) != 2 {
		return fmt.Errorf("invalid Morgrave arena degree")
	}
	if mini.Bounds.Max.Sub(mini.Bounds.Min) != (protocol.Vec2{X: 24, Y: 24}) {
		return fmt.Errorf("invalid Morgrave arena size")
	}
	guards := map[protocol.RoomID]bool{}
	var positions []protocol.Vec2
	var guarded *Room
	for _, r := range d.Rooms {
		if r.Role != RoleAltar {
			continue
		}
		edges := d.Neighbors(r.ID)
		if len(edges) != 1 || edges[0].Entry == "" || edges[0].Exit == "" || r.State != RoomCleared || len(r.Waves)+len(r.Spawns) != 0 || r.Bounds.Max.Sub(r.Bounds.Min) != (protocol.Vec2{X: 20, Y: 20}) {
			return fmt.Errorf("invalid altar entrance %s", r.ID)
		}
		g := d.Room(edges[0].To)
		if g == nil || guards[g.ID] {
			return fmt.Errorf("invalid altar guard %s", r.ID)
		}
		if g == mini {
			if guarded != nil {
				return fmt.Errorf("shared Morgrave guard")
			}
			guarded = r
			// Require an initially open physical gate; TestMinibossGate
			// exercises actual closure in both directions. Geometric
			// validation guarantees no other floor touches its corridor.
			gate := d.Doors[edges[0].Entry]
			if gate == nil || gate.Blocked() {
				return fmt.Errorf("invalid Morgrave exit gate")
			}
			// Gate must belong to the arena side, never just the altar wall.
			if !slices.Contains(mini.DoorIDs, gate.ID) {
				return fmt.Errorf("Morgrave gate owner")
			}
		} else {
			danger, err := g.InitialDanger()
			if g.Role != RoleCombat || err != nil || danger.Band != High {
				return fmt.Errorf("invalid altar guard %s", g.ID)
			}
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
	if len(positions) != altarCount || guarded == nil {
		return fmt.Errorf("altar count %d (missing guarded altar: %t)", len(positions), guarded == nil)
	}
	// Both arms of the arena must be one grid step on a single outward ray.
	// Inbound guard is an ordinary heavy encounter, not an altar or boss.
	for _, e := range d.Neighbors(mini.ID) {
		if e.To == guarded.ID {
			continue
		}
		inbound := d.Room(e.To)
		if inbound == nil {
			return fmt.Errorf("missing Morgrave approach")
		}
		danger, err := inbound.InitialDanger()
		dir := guarded.Bounds.Center().Sub(mini.Bounds.Center())
		if e.Entry == "" || e.Exit == "" || inbound.Role != RoleCombat || err != nil || danger.Band != High || mini.Bounds.Center().Sub(inbound.Bounds.Center()) != dir || guards[inbound.ID] {
			return fmt.Errorf("invalid Morgrave approach %s", inbound.ID)
		}
		if !peripheral(d.Rooms, guarded.Bounds.Center(), dir.Normalize()) {
			return fmt.Errorf("interior Morgrave branch")
		}
	}
	// Removing only the arena may isolate precisely one leaf (the altar).
	// In particular, the other altars and the geometric route to the Lich
	// stay intact; the runtime crypt key, not graph topology, gates entry.
	bypass := reachableBeforeFinal(d, mini.ID)
	for _, r := range d.Rooms {
		want := r != mini && r != guarded
		if bypass[r.ID] != want {
			return fmt.Errorf("Morgrave bypass/required branch: %s reachable=%t want=%t", r.ID, bypass[r.ID], want)
		}
	}
	return nil
}
