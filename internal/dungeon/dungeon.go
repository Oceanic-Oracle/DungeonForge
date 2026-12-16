package dungeon

import (
	"math"

	"dungeonforge/internal/protocol"
)

const (
	RoomIdle    = "idle"
	RoomActive  = "active"
	RoomCleared = "cleared"
)

type Rect struct{ Min, Max protocol.Vec2 }

func (r Rect) Contains(p protocol.Vec2) bool {
	return p.X >= r.Min.X && p.X <= r.Max.X && p.Y >= r.Min.Y && p.Y <= r.Max.Y
}
func (r Rect) Center() protocol.Vec2 {
	return protocol.Vec2{X: (r.Min.X + r.Max.X) / 2, Y: (r.Min.Y + r.Max.Y) / 2}
}

type Spawn struct {
	Kind     protocol.EnemyKind
	Position protocol.Vec2
	Elite    bool
}

type Room struct {
	ID      protocol.RoomID
	Name    string
	Bounds  Rect
	State   string
	Final   bool
	Spawns  []Spawn
	DoorIDs []string
}

type Door struct {
	ID       string
	Position protocol.Vec2
	Width    float32
	Closed   bool
}

type Fountain struct {
	ID       string
	Position protocol.Vec2
	Active   bool
}

type Dungeon struct {
	Props     []Prop
	Rooms     []*Room
	Corridors []Rect
	Doors     map[string]*Door
	Fountains []Fountain
	Start     protocol.Vec2
}

func Standard() *Dungeon {
	d := &Dungeon{Doors: make(map[string]*Door), Start: protocol.Vec2{X: 0, Y: 0}}
	d.Rooms = []*Room{
		{ID: "start", DoorIDs: []string{"start_out"}, Name: "Приют", Bounds: Rect{Min: protocol.Vec2{X: -8, Y: -6}, Max: protocol.Vec2{X: 8, Y: 6}}, State: RoomCleared},
		{ID: "hall", Name: "Зал костей", Bounds: Rect{Min: protocol.Vec2{X: -9, Y: 14}, Max: protocol.Vec2{X: 9, Y: 30}}, DoorIDs: []string{"hall_in", "hall_out"}, Spawns: []Spawn{
			{Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{X: -3, Y: 23}}, {Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{X: 3, Y: 25}}, {Kind: protocol.SkeletonArcher, Position: protocol.Vec2{X: 0, Y: 27}},
		}},
		{ID: "fountain", Name: "Тихий источник", Bounds: Rect{Min: protocol.Vec2{X: -7, Y: 38}, Max: protocol.Vec2{X: 7, Y: 50}}, State: RoomCleared},
		{ID: "gallery", Name: "Галерея стрел", Bounds: Rect{Min: protocol.Vec2{X: -10, Y: 58}, Max: protocol.Vec2{X: 10, Y: 76}}, DoorIDs: []string{"gallery_in", "gallery_out"}, Spawns: []Spawn{
			{Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{X: -2, Y: 65}}, {Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{X: 2, Y: 67}}, {Kind: protocol.SkeletonArcher, Position: protocol.Vec2{X: -5, Y: 71}}, {Kind: protocol.SkeletonArcher, Position: protocol.Vec2{X: 5, Y: 72}}, {Kind: protocol.SkeletonCleric, Position: protocol.Vec2{X: 0, Y: 73}},
		}},
		{ID: "crypt", Name: "Склеп", Bounds: Rect{Min: protocol.Vec2{X: -10, Y: 84}, Max: protocol.Vec2{X: 10, Y: 102}}, DoorIDs: []string{"crypt_in", "crypt_out"}, Spawns: []Spawn{
			{Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{X: -4, Y: 91}}, {Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{X: 4, Y: 93}}, {Kind: protocol.SkeletonArcher, Position: protocol.Vec2{X: -5, Y: 98}}, {Kind: protocol.SkeletonArcher, Position: protocol.Vec2{X: 5, Y: 98}}, {Kind: protocol.SkeletonCleric, Position: protocol.Vec2{X: 0, Y: 99}},
		}},
		{ID: "throne", Name: "Тронный зал", Bounds: Rect{Min: protocol.Vec2{X: -12, Y: 110}, Max: protocol.Vec2{X: 12, Y: 132}}, Final: true, DoorIDs: []string{"throne_in"}, Spawns: []Spawn{
			{Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{X: -5, Y: 118}, Elite: true}, {Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{X: 5, Y: 118}, Elite: true}, {Kind: protocol.SkeletonArcher, Position: protocol.Vec2{X: -6, Y: 126}, Elite: true}, {Kind: protocol.SkeletonArcher, Position: protocol.Vec2{X: 6, Y: 126}, Elite: true}, {Kind: protocol.SkeletonArcher, Position: protocol.Vec2{X: 0, Y: 128}, Elite: true}, {Kind: protocol.SkeletonCleric, Position: protocol.Vec2{X: 0, Y: 123}, Elite: true},
		}},
	}
	d.Corridors = []Rect{
		{Min: protocol.Vec2{X: -2, Y: 6}, Max: protocol.Vec2{X: 2, Y: 14}},
		{Min: protocol.Vec2{X: -2, Y: 30}, Max: protocol.Vec2{X: 2, Y: 38}},
		{Min: protocol.Vec2{X: -2, Y: 50}, Max: protocol.Vec2{X: 2, Y: 58}},
		{Min: protocol.Vec2{X: -2, Y: 76}, Max: protocol.Vec2{X: 2, Y: 84}},
		{Min: protocol.Vec2{X: -2, Y: 102}, Max: protocol.Vec2{X: 2, Y: 110}},
	}
	for _, r := range d.Rooms {
		if r.State == "" {
			r.State = RoomIdle
		}
	}
	d.addDoor("start_out", 6, false)
	d.addDoor("hall_in", 14, false)
	d.addDoor("hall_out", 30, true)
	d.addDoor("gallery_in", 58, false)
	d.addDoor("gallery_out", 76, true)
	d.addDoor("crypt_in", 84, false)
	d.addDoor("crypt_out", 102, true)
	d.addDoor("throne_in", 110, false)
	d.Fountains = []Fountain{{ID: "fountain_1", Position: protocol.Vec2{X: 0, Y: 44}}}
	d.placeProps()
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
		if door.Closed && math.Abs(float64(p.X-door.Position.X)) <= float64(door.Width/2) && math.Abs(float64(p.Y-door.Position.Y)) <= .22 {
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
	for _, id := range room.DoorIDs {
		d.Doors[id].Closed = closed
	}
}
