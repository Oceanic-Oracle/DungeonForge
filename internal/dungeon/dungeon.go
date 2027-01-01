package dungeon

import (
	"fmt"
	"math"

	"dungeonforge/internal/protocol"
)

const (
	RoomIdle    = "idle"
	RoomActive  = "active"
	RoomCleared = "cleared"
)

// Min and Max describe a straight floor before the lateral displacement
// between its two ends. Only a passage may have one nonzero shift. Its
// midpoint and threshold widths stay fixed under this shear.
type Rect struct {
	Min, Max protocol.Vec2
	ShiftX   float32 `json:",omitempty"`
	ShiftY   float32 `json:",omitempty"`
}

func (r Rect) Shear() protocol.Vec2 {
	if r.ShiftX != 0 {
		return protocol.Vec2{X: r.ShiftX / (r.Max.Y - r.Min.Y)}
	}
	if r.ShiftY != 0 {
		return protocol.Vec2{Y: r.ShiftY / (r.Max.X - r.Min.X)}
	}
	return protocol.Vec2{}
}

func (r Rect) Project(p protocol.Vec2) protocol.Vec2 {
	s, d := r.Shear(), p.Sub(r.Center())
	return protocol.Vec2{X: p.X + s.X*d.Y, Y: p.Y + s.Y*d.X}
}

func (r Rect) Envelope() Rect {
	d := protocol.Vec2{X: abs(r.ShiftX) * .5, Y: abs(r.ShiftY) * .5}
	return Rect{Min: r.Min.Sub(d), Max: r.Max.Add(d)}
}

func (r Rect) Contains(p protocol.Vec2) bool {
	if r.ShiftX != 0 {
		p.X -= r.Shear().X * (p.Y - r.Center().Y)
	} else if r.ShiftY != 0 {
		p.Y -= r.Shear().Y * (p.X - r.Center().X)
	}
	return p.X >= r.Min.X && p.X <= r.Max.X && p.Y >= r.Min.Y && p.Y <= r.Max.Y
}
func (r Rect) Center() protocol.Vec2 {
	return protocol.Vec2{X: (r.Min.X + r.Max.X) / 2, Y: (r.Min.Y + r.Max.Y) / 2}
}

type Spawn struct {
	Trait    protocol.Trait `json:",omitempty"`
	Kind     protocol.EnemyKind
	Position protocol.Vec2
	Elite    bool
}

type Room struct {
	Portal    int     `json:",omitempty"`
	Mimic     bool    // Private bonus encounter, never part of the guaranteed chest roll.
	partyPlan []Spawn // shared duo/trio roster, never sent in PublicMap
	duoCount  int
	Visited   bool
	ID        protocol.RoomID
	Name      string
	Region    Region `json:",omitempty"`
	Bounds    Rect
	State     string
	Role      RoomRole
	Spawns    []Spawn
	Waves     []Wave `json:",omitempty"`
	DoorIDs   []string
}

type Door struct {
	Inward       protocol.Vec2 `json:"-"`
	PassageSlope protocol.Vec2 `json:"-"`
	ID           string
	Position     protocol.Vec2
	Width        float32
	Closed       bool
	rewardLocked bool
	bossLocked   bool
	keyLocked    bool
}

type Fountain struct {
	ID       string
	Position protocol.Vec2
	Active   bool
}

type Dungeon struct {
	maze            bool
	training        bool
	bossPrepared    bool
	cryptUnlocked   bool
	bossAccessCount int
	bossAccess      [2]bossApproach
	Transitions     []Transition
	Props           []Prop
	Rooms           []*Room
	Corridors       []Rect
	Doors           map[string]*Door
	Fountains       []Fountain
	Start           protocol.Vec2
}

func (d *Dungeon) IsMaze() bool { return d.maze }

func buildStandard() *Dungeon {
	d := &Dungeon{Doors: make(map[string]*Door)}
	// Place rooms in travel order. Spawn coordinates are offsets from the room center.
	addRoom := func(id protocol.RoomID, name string, halfWidth, halfDepth float32) *Room {
		y := float32(-6)
		if n := len(d.Rooms); n > 0 {
			end := d.Rooms[n-1].Bounds.Max.Y
			y = end + 8
			d.Corridors = append(d.Corridors, Rect{Min: protocol.Vec2{X: -2, Y: end}, Max: protocol.Vec2{X: 2, Y: y}})
		}
		r := &Room{ID: id, Name: name, State: RoomCleared, Bounds: Rect{Min: protocol.Vec2{X: -halfWidth, Y: y}, Max: protocol.Vec2{X: halfWidth, Y: y + 2*halfDepth}}}
		d.Rooms = append(d.Rooms, r)
		return r
	}
	start := addRoom("start", "Приют", 8, 6)
	start.Role = RoleStart
	start.Visited = true
	start.DoorIDs = []string{"start_out"}
	d.addDoor("start_out", start.Bounds.Max.Y, false)
	battle := func(role RoomRole, id protocol.RoomID, name string, width, depth float32, spawns ...Spawn) {
		r := addRoom(id, name, width, depth)
		r.State = RoomIdle
		r.Role = role
		r.Spawns = spawns
		for i := range spawns {
			spawns[i].Position = spawns[i].Position.Add(r.Bounds.Center())
		}
		in, out := string(id)+"_in", string(id)+"_out"
		r.DoorIDs = []string{in}
		d.addDoor(in, r.Bounds.Min.Y, false)
		n := len(d.Fountains) + 1
		var pos protocol.Vec2
		if r.Role == RoleFinal {
			pos = protocol.Vec2{X: 5, Y: r.Bounds.Max.Y - 3}
		} else {
			d.addDoor(out, r.Bounds.Max.Y, true)
			r.DoorIDs = append(r.DoorIDs, out)
			spring := protocol.RoomID("fountain")
			if n > 1 {
				spring = protocol.RoomID(fmt.Sprintf("fountain_%d", n))
			}
			rest := addRoom(spring, "Тихий источник", 7, 6)
			rest.Role = RoleRest
			pos = rest.Bounds.Center()
		}
		d.Fountains = append(d.Fountains, Fountain{ID: fmt.Sprintf("fountain_%d", n), Position: pos})
	}
	warrior, archer, cleric := protocol.SkeletonWarrior, protocol.SkeletonArcher, protocol.SkeletonCleric
	mob := func(kind protocol.EnemyKind, x, y float32) Spawn {
		return Spawn{Kind: kind, Position: protocol.Vec2{X: x, Y: y}}
	}
	elite := func(kind protocol.EnemyKind, x, y float32) Spawn { s := mob(kind, x, y); s.Elite = true; return s }
	battle(RoleCombat, "warrior", "Караульная", 9, 8, mob(warrior, 0, 2))
	battle(RoleCombat, "archer", "Стрельбище", 10, 9, mob(archer, 0, 4))
	battle(RoleCombat, "cleric", "Часовня", 9, 8, mob(cleric, 0, 3))
	battle(RoleCombat, "hall", "Зал костей", 9, 8, mob(warrior, -3, 1), mob(warrior, 3, 3), mob(archer, 0, 5))
	battle(RoleCombat, "gallery", "Галерея стрел", 10, 9, mob(warrior, -2, -2), mob(warrior, 2, 0), mob(archer, -5, 4), mob(archer, 5, 5), mob(cleric, 0, 6))
	battle(RoleCombat, "crypt", "Склеп", 10, 9, mob(warrior, -4, -2), mob(warrior, 4, 0), mob(archer, -5, 5), mob(archer, 5, 5), mob(cleric, 0, 6))
	battle(RoleFinal, "throne", "Тронный зал", 12, 11, elite(warrior, -5, -3), elite(warrior, 5, -3), elite(archer, -6, 5), elite(archer, 6, 5), elite(archer, 0, 7), elite(cleric, 0, 2))
	// Bind each opening while the standard template is still in travel order.
	for i, c := range d.Corridors {
		from, to := d.Rooms[i], d.Rooms[i+1]
		edge := Transition{From: from.ID, To: to.ID, Corridor: i}
		for _, id := range from.DoorIDs {
			if d.Doors[id].Position.Y == c.Min.Y {
				edge.Exit = id
			}
		}
		for _, id := range to.DoorIDs {
			if d.Doors[id].Position.Y == c.Max.Y {
				edge.Entry = id
			}
		}
		d.Transitions = append(d.Transitions, edge)
	}
	d.placeProps()
	if err := d.validateRoute(); err != nil {
		panic(err)
	}
	return d
}

func (d *Dungeon) addDoor(id string, y float32, closed bool) {
	d.Doors[id] = &Door{ID: id, Position: protocol.Vec2{X: 0, Y: y}, Width: 4, Closed: closed}
}

func (d *Dungeon) Room(id protocol.RoomID) *Room {
	for _, r := range d.Rooms {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func (d *Dungeon) Lit(pos protocol.Vec2) bool {
	room := d.Room(d.FindRoom(pos))
	return room == nil || room.Visited
}

func (d *Dungeon) FindRoom(p protocol.Vec2) protocol.RoomID {
	for _, r := range d.Rooms {
		if r.Bounds.Contains(p) {
			return r.ID
		}
	}
	return ""
}

func (d *Dungeon) pointBlocked(p protocol.Vec2) bool {
	for _, door := range d.Doors {
		if door.Blocked() && abs(p.Sub(door.Position).Dot(door.Inward.Perp())) <= door.Width/2 && abs(p.Sub(door.Position).Dot(door.Inward)) <= .22 {
			return true
		}
	}
	return false
}

func (d *Dungeon) pointOnFloor(p protocol.Vec2) bool {
	for _, r := range d.Rooms {
		if r.Bounds.Contains(p) {
			return true
		}
	}
	for _, r := range d.Corridors {
		if r.Contains(p) {
			return true
		}
	}
	return false
}

func (d *Dungeon) CanOccupy(p protocol.Vec2, radius float32) bool {
	for _, prop := range d.Props {
		if prop.Overlaps(p, radius) {
			return false
		}
	}
	points := []protocol.Vec2{p, {X: p.X + radius, Y: p.Y}, {X: p.X - radius, Y: p.Y}, {X: p.X, Y: p.Y + radius}, {X: p.X, Y: p.Y - radius}}
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi/2 + math.Pi/4
		points = append(points, protocol.Vec2{X: p.X + radius*float32(math.Cos(a)), Y: p.Y + radius*float32(math.Sin(a))})
	}
	for _, point := range points {
		if !d.pointOnFloor(point) || d.pointBlocked(point) {
			return false
		}
	}
	return true
}

func (d *Dungeon) Move(from, delta protocol.Vec2, radius float32) protocol.Vec2 {
	steps := int(math.Ceil(float64(delta.Length() / .12)))
	if steps < 1 {
		steps = 1
	}
	step := delta.Mul(1 / float32(steps))
	p := from
	for i := 0; i < steps; i++ {
		next := p.Add(step)
		if d.CanOccupy(next, radius) {
			p = next
			continue
		}
		xOnly := p.Add(protocol.Vec2{X: step.X})
		if d.CanOccupy(xOnly, radius) {
			p = xOnly
			continue
		}
		yOnly := p.Add(protocol.Vec2{Y: step.Y})
		if d.CanOccupy(yOnly, radius) {
			p = yOnly
		}
	}
	return p
}

func (d *Dungeon) LineClear(a, b protocol.Vec2) bool {
	delta := b.Sub(a)
	// Solid columns also stop ranged attacks. Test the segment itself,
	// including grazing hits that fall between the floor samples.
	for i := range d.Props {
		prop := &d.Props[i]
		if prop.Kind != Column && prop.Kind != GargoyleEffigy {
			continue
		}
		t := float32(0)
		if lengthSq := delta.Dot(delta); lengthSq > 0 {
			t = max(0, min(1, prop.Position.Sub(a).Dot(delta)/lengthSq))
		}
		if prop.Overlaps(a.Add(delta.Mul(t)), 0) {
			return false
		}
	}
	steps := int(math.Ceil(float64(delta.Length() / .12)))
	if steps < 1 {
		return !d.pointBlocked(a) && d.pointOnFloor(a)
	}
	for i := 0; i <= steps; i++ {
		p := a.Add(delta.Mul(float32(i) / float32(steps)))
		if !d.pointOnFloor(p) || d.pointBlocked(p) {
			return false
		}
	}
	return true
}

func (d *Dungeon) SetRoomDoors(room *Room, closed bool) {
	for _, door := range d.RoomDoors(room) {
		door.Closed = closed
	}
}
