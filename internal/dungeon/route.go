package dungeon

import (
	"fmt"

	"dungeonforge/internal/protocol"
)

// Role determines the start and final encounter. Start is the spawn point.
// Fountain ownership follows its position, including the final room's fountain.
type RoomRole string

const (
	RoleStart  RoomRole = "start"
	RoleCombat RoomRole = "combat"
	RoleRest   RoomRole = "rest"
	RoleFinal  RoomRole = "final"
)

func (r *Room) Combat() bool { return r.Role == RoleCombat || r.Role == RoleFinal }

// Transition follows +Y. Empty Exit or Entry denotes a doorless opening
// at the From or To end of the indexed corridor, respectively.
type Transition struct {
	From, To    protocol.RoomID
	Corridor    int
	Exit, Entry string
}

// Validate and order the linear chain without changing room storage.
func (d *Dungeon) validateRoute() error {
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
		case RoleRest, RoleCombat:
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
	if final == nil {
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
	next := make(map[protocol.RoomID]Transition)
	for _, e := range d.Transitions {
		if rooms[e.From] == nil || rooms[e.To] == nil {
			return fmt.Errorf("transition %q -> %q references unknown room", e.From, e.To)
		}
		if _, ok := next[e.From]; ok {
			return fmt.Errorf("multiple successors of %q", e.From)
		}
		next[e.From] = e
	}
	ordered := make([]Transition, 0, len(next))
	for id := start.ID; id != final.ID; {
		e, ok := next[id]
		if !ok {
			return fmt.Errorf("final room %q unreachable from %q", final.ID, id)
		}
		delete(next, id)
		ordered = append(ordered, e)
		id = e.To
	}
	if len(next) != 0 || len(ordered)+1 != len(rooms) || len(ordered) != len(d.Corridors) {
		return fmt.Errorf("rooms, transitions and corridors must form one chain")
	}
	used := make(map[int]bool)
	for _, e := range ordered {
		if e.Corridor < 0 || e.Corridor >= len(d.Corridors) || used[e.Corridor] {
			return fmt.Errorf("invalid or repeated corridor %d", e.Corridor)
		}
		used[e.Corridor] = true
		c := d.Corridors[e.Corridor]
		from, to := rooms[e.From], rooms[e.To]
		if c.Min.Y != from.Bounds.Max.Y || c.Max.Y != to.Bounds.Min.Y || c.Max.Y <= c.Min.Y {
			return fmt.Errorf("corridor %d does not connect %q to %q", e.Corridor, e.From, e.To)
		}
		check := func(id string, room *Room, y float32, required bool) error {
			if id == "" && !required {
				return nil
			}
			door := d.Doors[id]
			if door == nil || owners[id] != room.ID || door.Position.Y != y || door.Position.X != c.Center().X || door.Width != c.Max.X-c.Min.X || door.Width <= 0 {
				return fmt.Errorf("invalid door %q at room %q on corridor %d", id, room.ID, e.Corridor)
			}
			delete(owners, id)
			return nil
		}
		if err := check(e.Exit, from, c.Min.Y, from.Role == RoleStart || from.Combat()); err != nil {
			return err
		}
		if err := check(e.Entry, to, c.Max.Y, to.Combat()); err != nil {
			return err
		}
	}
	if len(owners) != 0 {
		return fmt.Errorf("room door without transition")
	}
	d.Transitions = ordered
	return nil
}

func (d *Dungeon) Route() []*Room {
	route := make([]*Room, 0, len(d.Rooms))
	for i, e := range d.Transitions {
		if i == 0 {
			route = append(route, d.Room(e.From))
		}
		route = append(route, d.Room(e.To))
	}
	return route
}

func (d *Dungeon) StartExits() []*Door {
	var exits []*Door
	for _, e := range d.Transitions {
		if d.Room(e.From).Role == RoleStart && e.Exit != "" {
			exits = append(exits, d.Doors[e.Exit])
		}
	}
	return exits
}

func (d *Dungeon) CombatEntry(r *Room) *Door {
	if r.Combat() {
		for _, e := range d.Transitions {
			if e.To == r.ID {
				return d.Doors[e.Entry]
			}
		}
	}
	return nil
}

// RewardThreshold covers the last metre of the incoming corridor and
// heroes who were already inside the idle room when a choice appeared.
func (d *Dungeon) RewardThreshold(pos protocol.Vec2) *Door {
	for _, e := range d.Transitions {
		door := d.Doors[e.Entry]
		if door == nil || !door.rewardLocked || pos.Y <= door.Position.Y-EntryClearance {
			continue
		}
		if d.Corridors[e.Corridor].Contains(pos) || d.Room(e.To).Bounds.Contains(pos) {
			return door
		}
	}
	return nil
}

const EntryClearance float32 = 1

func (d *Dungeon) SetStartLocked(locked bool) {
	for _, door := range d.StartExits() {
		door.Closed = locked
	}
}

// Reward locks are independent of lobby and encounter locks.
func (door *Door) Blocked() bool { return door.Closed || door.rewardLocked }

func (d *Dungeon) SetRewardLocks(waiting bool) {
	for _, e := range d.Transitions {
		if e.Entry == "" {
			continue
		}
		r := d.Room(e.To)
		d.Doors[e.Entry].rewardLocked = waiting && r.Combat() && r.State == RoomIdle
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

// RoomDoors returns entry then exit, regardless of DoorIDs storage order.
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
