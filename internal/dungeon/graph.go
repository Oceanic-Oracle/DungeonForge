package dungeon

import (
	"dungeonforge/internal/protocol"
	"fmt"
)

// GraphLayout is a fixed fixture using the same rooms and encounters as other maps.
func GraphLayout() Layout {
	l := Layout{Doors: map[string]*Door{}}
	add := func(id protocol.RoomID, name string, x, y float32, role RoomRole, kinds ...protocol.EnemyKind) *Room {
		p := protocol.Vec2{X: x, Y: y}
		half := protocol.Vec2{X: 9, Y: 9}
		r := &Room{ID: id, Name: name, Role: role, Bounds: Rect{Min: p.Sub(half), Max: p.Add(half)}, State: RoomCleared, Visited: role == RoleStart}
		if r.Combat() {
			r.State = RoomIdle
		}
		for i, k := range kinds {
			offset := []protocol.Vec2{{}, {X: -3, Y: 1}, {X: 3, Y: 1}, {Y: -3}}[i]
			r.Spawns = append(r.Spawns, Spawn{Kind: k, Position: p.Add(offset)})
		}
		for _, dx := range []float32{-8, 8} {
			for _, dy := range []float32{-6, 6} {
				l.Props = append(l.Props, Prop{Kind: Brazier, Radius: .35, Position: p.Add(protocol.Vec2{X: dx, Y: dy})})
			}
		}
		l.Rooms = append(l.Rooms, r)
		return r
	}
	w, a, c := protocol.SkeletonWarrior, protocol.SkeletonArcher, protocol.SkeletonCleric
	start := add("s", "Приют", 0, 0, RoleStart)
	guard := add("a", "Караульная", 0, 26, RoleCombat, w, w, a, c)
	east := add("b", "Аркада", 26, 0, RoleCombat, w)
	gallery := add("c", "Галерея", 26, 26, RoleCombat, a)
	chapel := add("d", "Часовня", 26, 52, RoleCombat, w)
	rest := add("f", "Тихий источник", 0, 52, RoleRest)
	side := add("g", "Склеп", -26, 52, RoleCombat, w, a)
	final := add("h", "Ротонда", 0, 78, RoleFinal, w, a, c)
	l.Fountains = []Fountain{{ID: "fountain_1", Position: rest.Bounds.Center()}}
	l.Props = append(l.Props, Prop{Kind: Basin, Position: rest.Bounds.Center(), Radius: 1.28})
	link := l.link
	link(start, guard)
	link(guard, rest)
	link(start, east)
	link(east, gallery)
	link(gallery, chapel)
	link(chapel, rest)
	link(rest, side)
	link(rest, final)
	return l
}

func (l *Layout) link(u, v *Room) {
	p, q := u.Bounds.Center(), v.Bounds.Center()
	// Work in the frame of a north/south passage. The graph still owns
	// both endpoints, even when the passage is built in reverse order.
	horizontal := abs(q.X-p.X) > abs(q.Y-p.Y)
	axis := func(v protocol.Vec2) protocol.Vec2 {
		if horizontal {
			return protocol.Vec2{X: v.Y, Y: v.X}
		}
		return v
	}
	low, high := u.Bounds, v.Bounds
	p, q = axis(p), axis(q)
	if p.Y > q.Y {
		p, q = q, p
		low, high = high, low
	}
	start, end := axis(low.Max).Y, axis(high.Min).Y
	x := (p.X + q.X) / 2
	limit := (end - start) * .75
	shift := axis(protocol.Vec2{X: max(-limit, min(limit, q.X-p.X))})
	rect := Rect{Min: axis(protocol.Vec2{X: x - 2, Y: start}), Max: axis(protocol.Vec2{X: x + 2, Y: end}), ShiftX: shift.X, ShiftY: shift.Y}
	gate := func(r *Room) string {
		door, _ := opening(r.Bounds, rect)
		door.ID = fmt.Sprintf("%s/%s-%s", r.ID, u.ID, v.ID)
		l.Doors[door.ID] = &door
		r.DoorIDs = append(r.DoorIDs, door.ID)
		return door.ID
	}
	l.Transitions = append(l.Transitions, Transition{u.ID, v.ID, len(l.Corridors), gate(u), gate(v)})
	l.Corridors = append(l.Corridors, rect)
}
