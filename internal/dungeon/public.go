package dungeon

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"dungeonforge/internal/protocol"
)

const SchemaVersion = 2
const MaxTorches = 96

// Four cardinal neighbors per room, two endpoints per edge and at most
// one gate per endpoint. The wire bounds also cover layouts with cycles.
const maxRooms = 70
const maxCorridors = 4 * maxRooms / 2
const maxDoors = 2 * maxCorridors

// PublicMap is the wire schema. Runtime flags and encounter plans never enter it.
// Edges and their corridors use breadth-first order. Prop order controls flame phases.
type PublicMap struct {
	Schema      int
	Start       protocol.Vec2
	Rooms       []PublicRoom
	Transitions []Transition
	Corridors   []Rect
	Doors       []PublicDoor
	Fountains   []PublicFountain
	Props       []Prop
}
type PublicRoom struct {
	Portal int `json:",omitempty"`
	ID     protocol.RoomID
	Name   string
	Role   RoomRole
	Bounds Rect
	Region Region `json:",omitempty"`
}
type PublicDoor struct {
	ID       string
	Position protocol.Vec2
	Width    float32
}
type PublicFountain struct {
	ID       string
	Position protocol.Vec2
}

func (d *Dungeon) Public() PublicMap {
	m := PublicMap{Schema: SchemaVersion, Start: d.Start, Props: slices.Clone(d.Props)}
	for _, r := range d.AllRooms() {
		role := r.Role
		if d.maze && (role == RoleFinal || role == RoleMiniboss) {
			role = RoleCombat
		}
		m.Rooms = append(m.Rooms, PublicRoom{ID: r.ID, Name: r.Name, Role: role, Bounds: r.Bounds, Region: r.Region, Portal: r.Portal})
	}
	for i, e := range d.Transitions {
		m.Corridors = append(m.Corridors, d.Corridors[e.Corridor])
		e.Corridor = i
		m.Transitions = append(m.Transitions, e)
	}
	for _, door := range d.Doors {
		m.Doors = append(m.Doors, PublicDoor{door.ID, door.Position, door.Width})
	}
	slices.SortFunc(m.Doors, func(a, b PublicDoor) int { return strings.Compare(a.ID, b.ID) })
	for _, f := range d.Fountains {
		m.Fountains = append(m.Fountains, PublicFountain{f.ID, f.Position})
	}
	slices.SortFunc(m.Fountains, func(a, b PublicFountain) int { return strings.Compare(a.ID, b.ID) })
	return m
}

func (m PublicMap) Encode() ([]byte, [32]byte, error) {
	if _, err := m.Install(); err != nil {
		return nil, [32]byte{}, err
	}
	data, err := json.Marshal(m)
	return data, sha256.Sum256(data), err
}

func DecodeMap(data []byte) (*Dungeon, error) {
	var m PublicMap
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	d, err := m.Install()
	if err != nil {
		return nil, err
	}
	canonical, err := json.Marshal(d.Public())
	if err != nil || !bytes.Equal(data, canonical) {
		return nil, fmt.Errorf("noncanonical map")
	}
	return d, nil
}

func (m PublicMap) Install() (*Dungeon, error) {
	if m.Schema != SchemaVersion || len(m.Rooms) > maxRooms || len(m.Corridors) > maxCorridors || len(m.Transitions) != len(m.Corridors) || len(m.Doors) > maxDoors || len(m.Props) > 512 || len(m.Fountains) > 64 {
		return nil, fmt.Errorf("invalid map schema or size")
	}
	valid := func(id string) bool { return len(id) > 0 && len(id) <= 128 && utf8.ValidString(id) }
	point := func(p protocol.Vec2) bool { return p.X >= -4096 && p.X <= 4096 && p.Y >= -4096 && p.Y <= 4096 }
	bounds := func(b Rect) bool {
		v := b.Max.Sub(b.Min)
		return point(b.Min) && point(b.Max) && v.X >= 2 && v.X <= 64 && v.Y >= 2 && v.Y <= 64
	}
	d := &Dungeon{Start: m.Start, Doors: make(map[string]*Door), Props: slices.Clone(m.Props), Transitions: slices.Clone(m.Transitions), Corridors: slices.Clone(m.Corridors)}
	var portals [4]bool
	for _, r := range m.Rooms {
		if r.Portal != 0 {
			if r.Portal < 1 || r.Portal > 3 || portals[r.Portal] || r.Role != RoleRest {
				return nil, fmt.Errorf("invalid portal in %q", r.ID)
			}
			portals[r.Portal] = true
		}
		if r.Region > Chapel || !valid(string(r.ID)) || len(r.Name) > 256 || !utf8.ValidString(r.Name) || !bounds(r.Bounds) {
			return nil, fmt.Errorf("invalid room %q", r.ID)
		}
		room := &Room{ID: r.ID, Name: r.Name, Role: r.Role, Bounds: r.Bounds, Region: r.Region, Portal: r.Portal}
		for _, e := range m.Transitions {
			if e.To == r.ID && e.Entry != "" {
				room.DoorIDs = append(room.DoorIDs, e.Entry)
			}
			if e.From == r.ID && e.Exit != "" {
				room.DoorIDs = append(room.DoorIDs, e.Exit)
			}
		}
		d.Rooms = append(d.Rooms, room)
	}
	for _, door := range m.Doors {
		if !valid(door.ID) || d.Doors[door.ID] != nil {
			return nil, fmt.Errorf("invalid door %q", door.ID)
		}
		d.Doors[door.ID] = &Door{ID: door.ID, Position: door.Position, Width: door.Width}
	}
	for _, f := range m.Fountains {
		if !valid(f.ID) {
			return nil, fmt.Errorf("invalid fountain")
		}
		d.Fountains = append(d.Fountains, Fountain{ID: f.ID, Position: f.Position})
	}
	if err := d.validateGraph(true); err != nil {
		return nil, err
	}
	for _, e := range d.Transitions {
		c := d.Corridors[e.Corridor]
		if !bounds(c) {
			return nil, fmt.Errorf("invalid opening %d", e.Corridor)
		}
	}
	lights := 0
	for _, p := range d.Props {
		if p.Kind == Brazier {
			lights++
		}
		round := p.Radius > 0 && p.Radius <= 8 && p.Half == (protocol.Vec2{})
		box := p.Radius == 0 && p.Half.X > 0 && p.Half.Y > 0 && p.Half.X <= 8 && p.Half.Y <= 8
		if lights > MaxTorches || p.Kind > GargoyleDais || (p.Kind == Column || p.Kind == GargoyleEffigy || p.Kind == GargoyleDais) && !round || !d.pointOnFloor(p.Position) || (!round && !box) || p.Yaw < -360 || p.Yaw > 360 {
			return nil, fmt.Errorf("invalid prop at %v", p.Position)
		}
	}
	if !d.CanOccupy(d.Start, .55) {
		return nil, fmt.Errorf("blocked start")
	}
	return d, nil
}
