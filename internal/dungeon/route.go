package dungeon

import (
	"fmt"
	"slices"
	"strings"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

// Role determines the start and final encounter. Start is the spawn point.
// Fountain ownership follows its position, including the final room's fountain.
type RoomRole string

const (
	RoleStart  RoomRole = "start"
	RoleCombat RoomRole = "combat"
	RoleRest   RoomRole = "rest"
	RoleAltar  RoomRole = "altar"
	RoleFinal  RoomRole = "final"
	// A private maze-side boss room. It clears like any ordinary battle.
	RoleMiniboss RoomRole = "miniboss"
)

func (r *Room) Combat() bool {
	return r.Role == RoleCombat || r.Role == RoleFinal || r.Role == RoleMiniboss
}

// Transition is traversable in either direction. Empty Exit or Entry denotes a doorless opening
// at the From or To end of the indexed corridor, respectively.
type Transition struct {
	From, To    protocol.RoomID
	Corridor    int
	Exit, Entry string
}

// Validate and order the graph without changing room storage.
func (d *Dungeon) validateRoute() error { return d.validateGraph(false) }
func (d *Dungeon) validateGraph(public bool) error {
	rooms := make(map[protocol.RoomID]*Room)
	owners := make(map[string]protocol.RoomID)
	var start, final *Room
	for i, r := range d.Rooms {
		if r == nil {
			return fmt.Errorf("missing room at index %d", i)
		}
		if r.ID == "" || rooms[r.ID] != nil {
			return fmt.Errorf("empty or duplicate room ID %q", r.ID)
		}
		rooms[r.ID] = r
		switch r.Role {
		case RoleStart:
			if start != nil {
				return fmt.Errorf("multiple start rooms")
			}
			start = r
		case RoleFinal:
			if final != nil {
				return fmt.Errorf("multiple final rooms")
			}
			final = r
		case RoleRest, RoleCombat, RoleAltar, RoleMiniboss:
		default:
			return fmt.Errorf("room %q: unknown role %q", r.ID, r.Role)
		}
		for _, id := range r.DoorIDs {
			if id == "" || d.Doors[id] == nil || d.Doors[id].ID != id || owners[id] != "" {
				return fmt.Errorf("room %q: missing, inconsistent or duplicate door %q", r.ID, id)
			}
			owners[id] = r.ID
		}
	}
	if start == nil || !start.Bounds.Contains(d.Start) {
		return fmt.Errorf("missing start room or spawn outside start")
	}
	if final == nil && !(public && len(d.Rooms) >= MinMazeRooms && len(d.Transitions) >= len(d.Rooms)) {
		return fmt.Errorf("missing final room")
	}
	if len(owners) != len(d.Doors) {
		return fmt.Errorf("door without room")
	}
	fountains := make(map[string]bool)
	for _, f := range d.Fountains {
		r := rooms[d.FindRoom(f.Position)]
		if f.ID == "" || fountains[f.ID] || r == nil || (r.Role != RoleRest && r.Role != RoleFinal) {
			return fmt.Errorf("invalid or duplicate fountain %q or invalid location", f.ID)
		}
		fountains[f.ID] = true
	}
	if len(d.Corridors) != len(d.Transitions) {
		return fmt.Errorf("unmatched corridors")
	}
	for _, e := range d.Transitions {
		if rooms[e.From] == nil || rooms[e.To] == nil || e.From == e.To {
			return fmt.Errorf("invalid endpoints %q %q", e.From, e.To)
		}
	}
	// Canonical breadth-first order also preserves legacy linear hashes.
	ordered := []Transition{}
	seen := map[protocol.RoomID]bool{start.ID: true}
	queue := []*Room{start}
	used := map[int]bool{}
	for i := 0; i < len(queue); i++ {
		r := queue[i]
		edges := d.Neighbors(r.ID)
		slices.SortFunc(edges, func(a, b Transition) int { return strings.Compare(string(a.To), string(b.To)) })
		for _, e := range edges {
			if used[e.Corridor] {
				continue
			}
			used[e.Corridor] = true
			ordered = append(ordered, e)
			if !seen[e.To] {
				seen[e.To] = true
				queue = append(queue, rooms[e.To])
			}
		}
	}
	if len(queue) != len(rooms) || len(ordered) != len(d.Transitions) {
		return fmt.Errorf("unreachable room or repeated corridor")
	}
	for i, r := range queue {
		if !validRect(r.Bounds) || r.Bounds.ShiftX != 0 || r.Bounds.ShiftY != 0 || r.Combat() && (r.Bounds.Max.X-r.Bounds.Min.X < 4 || r.Bounds.Max.Y-r.Bounds.Min.Y < 4) {
			return fmt.Errorf("invalid room bounds %s", r.ID)
		}
		for _, q := range queue[:i] {
			if touches(r.Bounds, q.Bounds) {
				return fmt.Errorf("touching rooms")
			}
		}
	}
	for i, e := range ordered {
		if e.Corridor < 0 || e.Corridor >= len(d.Corridors) {
			return fmt.Errorf("invalid corridor")
		}
		c := d.Corridors[e.Corridor]
		if !validRect(c) || !validRect(c.Envelope()) || c.ShiftX != 0 && c.ShiftY != 0 || c.Shear().Dot(c.Shear()) > 1 {
			return fmt.Errorf("invalid corridor bounds")
		}
		for _, other := range ordered[:i] {
			if touches(c.Envelope(), d.Corridors[other.Corridor].Envelope()) {
				return fmt.Errorf("crossing corridors")
			}
		}
		for _, r := range queue {
			if r.ID != e.From && r.ID != e.To && touches(c.Envelope(), r.Bounds) {
				return fmt.Errorf("unexpected opening")
			}
		}
		a, ok := opening(rooms[e.From].Bounds, c)
		b, ok2 := opening(rooms[e.To].Bounds, c)
		if !ok || !ok2 || a.Inward != b.Inward.Mul(-1) {
			return fmt.Errorf("bad passage %d", e.Corridor)
		}
		for _, end := range []struct {
			id   string
			r    *Room
			gate Door
		}{{e.Exit, rooms[e.From], a}, {e.Entry, rooms[e.To], b}} {
			if end.id == "" && end.r.Role == RoleRest {
				continue
			}
			door := d.Doors[end.id]
			if door == nil || owners[end.id] != end.r.ID || door.Position != end.gate.Position || door.Width != end.gate.Width {
				return fmt.Errorf("invalid door %q", end.id)
			}
			door.Inward = end.gate.Inward
			door.PassageSlope = end.gate.PassageSlope
			delete(owners, end.id)
		}
	}
	if len(owners) > 0 {
		return fmt.Errorf("unused door")
	}
	d.Transitions = ordered
	return d.validatePassages()
}

func validRect(b Rect) bool {
	return b.Max.X-b.Min.X >= 2 && b.Max.Y-b.Min.Y >= 2 && b.Min.X >= -4096 && b.Min.Y >= -4096 && b.Max.X <= 4096 && b.Max.Y <= 4096
}
func touches(a, b Rect) bool {
	return a.Min.X <= b.Max.X && a.Max.X >= b.Min.X && a.Min.Y <= b.Max.Y && a.Max.Y >= b.Min.Y
}

// Opening returns the actual threshold, including legacy doorless passages.
func (d *Dungeon) Opening(e Transition) Door {
	g, _ := opening(d.Room(e.From).Bounds, d.Corridors[e.Corridor])
	return g
}
func opening(b, c Rect) (Door, bool) {
	p := c.Center()
	var n protocol.Vec2
	w := c.Max.X - c.Min.X
	switch {
	case c.ShiftY == 0 && (b.Max.Y == c.Min.Y || b.Min.Y == c.Max.Y):
		if b.Max.Y == c.Min.Y {
			p.Y = c.Min.Y
			n.Y = -1
		} else if b.Min.Y == c.Max.Y {
			p.Y = c.Max.Y
			n.Y = 1
		}
	case c.ShiftX == 0 && (b.Max.X == c.Min.X || b.Min.X == c.Max.X):
		w = c.Max.Y - c.Min.Y
		if b.Max.X == c.Min.X {
			p.X = c.Min.X
			n.X = -1
		} else if b.Min.X == c.Max.X {
			p.X = c.Max.X
			n.X = 1
		}
	}
	p = c.Project(p)
	side := n.Perp().Mul(w / 2)
	return Door{Position: p, Width: w, Inward: n, PassageSlope: c.Shear()}, n != (protocol.Vec2{}) && b.Contains(p.Add(side)) && b.Contains(p.Sub(side))
}

// Neighbors orients each incident edge away from id.
func (d *Dungeon) Neighbors(id protocol.RoomID) []Transition {
	var out []Transition
	for _, e := range d.Transitions {
		if e.To == id {
			e.From, e.To = e.To, e.From
			e.Exit, e.Entry = e.Entry, e.Exit
		}
		if e.From == id {
			out = append(out, e)
		}
	}
	return out
}

func (d *Dungeon) AllRooms() []*Room {
	var out []*Room
	for _, r := range d.Rooms {
		if r.Role == RoleStart {
			out = append(out, r)
			break
		}
	}
	seen := map[protocol.RoomID]bool{}
	if len(out) > 0 {
		seen[out[0].ID] = true
	}
	for i := 0; i < len(out); i++ {
		for _, e := range d.Neighbors(out[i].ID) {
			if !seen[e.To] {
				out = append(out, d.Room(e.To))
				seen[e.To] = true
			}
		}
	}
	return out
}

// Route is only defined for a chain from start to final.
func (d *Dungeon) Route() []*Room {
	rooms := d.AllRooms()
	if len(rooms) != len(d.Transitions)+1 || rooms[len(rooms)-1].Role != RoleFinal {
		return nil
	}
	for i, r := range rooms {
		if len(d.Neighbors(r.ID)) != 2-btoi(i == 0 || i == len(rooms)-1) {
			return nil
		}
	}
	return rooms
}
func (d *Dungeon) StartExits() []*Door {
	for _, r := range d.Rooms {
		if r.Role == RoleStart {
			return d.RoomDoors(r)
		}
	}
	return nil
}

// RewardThreshold covers the last metre of the incoming corridor and
// heroes who were already inside the idle room when a choice appeared.
func (d *Dungeon) RewardThreshold(pos protocol.Vec2) *Door {
	var nearest *Door
	for _, r := range d.Rooms {
		for _, id := range r.DoorIDs {
			door := d.Doors[id]
			if !door.rewardLocked {
				continue
			}
			delta := pos.Sub(door.Position)
			depth := delta.Dot(door.Inward)
			if depth <= -EntryClearance {
				continue
			}
			if r.Bounds.Contains(pos) || depth <= 0 && abs(delta.Dot(door.Inward.Perp())) <= door.Width/2 {
				if nearest == nil || pos.Distance(door.Position) < pos.Distance(nearest.Position) {
					nearest = door
				}
			}
		}
	}
	return nearest
}
func abs(x float32) float32 { return max(x, -x) }
func (door *Door) Near(p protocol.Vec2) bool {
	v := p.Sub(door.Position)
	return abs(v.Dot(door.Inward)) < EntryClearance && abs(v.Dot(door.Inward.Perp())) <= door.Width/2+config.PlayerRadius
}

const EntryClearance float32 = 1

func (d *Dungeon) SetStartLocked(locked bool) {
	for _, door := range d.StartExits() {
		door.Closed = locked
	}
}

// Reward locks are independent of lobby and encounter locks.
func (door *Door) Blocked() bool {
	return door.Closed || door.rewardLocked || door.bossLocked || door.keyLocked
}

func (d *Dungeon) SetRewardLocks(waiting bool) {
	for _, r := range d.Rooms {
		for _, id := range r.DoorIDs {
			d.Doors[id].rewardLocked = waiting && r.Combat() && r.State == RoomIdle
		}
	}
}

func (d *Dungeon) IsExit(id string) bool {
	for _, e := range d.Transitions {
		if e.Exit != "" && e.Exit == id {
			return true
		}
	}
	return false
}

// RoomDoors returns incident doors in canonical transition order.
func (d *Dungeon) RoomDoors(r *Room) []*Door {
	doors := make([]*Door, 0, len(r.DoorIDs))
	for _, e := range d.Transitions {
		if e.To == r.ID && e.Entry != "" {
			doors = append(doors, d.Doors[e.Entry])
		}
		if e.From == r.ID && e.Exit != "" {
			doors = append(doors, d.Doors[e.Exit])
		}
	}
	return doors
}

func (d *Dungeon) Horizontal(c Rect) bool {
	for _, e := range d.Transitions {
		if d.Corridors[e.Corridor] == c {
			g, _ := opening(d.Room(e.From).Bounds, c)
			return g.Inward.X != 0
		}
	}
	return false
}
