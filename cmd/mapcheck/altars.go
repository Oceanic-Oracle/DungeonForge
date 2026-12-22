package main

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"fmt"
	"slices"
)

type mazeTotals struct {
	combats, high, springs int
	distance, extra        []int
}

// The boss is a destination only. Reverse BFS from it gives the remaining
// distance after a detour without allowing an early visit on the way out.
func paths(d *dungeon.Dungeon, root protocol.RoomID) (map[protocol.RoomID]int, map[protocol.RoomID]protocol.RoomID) {
	q := []protocol.RoomID{root}
	dist := map[protocol.RoomID]int{root: 0}
	prev := map[protocol.RoomID]protocol.RoomID{}
	for i := 0; i < len(q); i++ {
		id := q[i]
		if id != root && d.Room(id).Role == dungeon.RoleFinal {
			continue
		}
		for _, e := range d.Neighbors(id) {
			if _, seen := dist[e.To]; !seen {
				dist[e.To] = dist[id] + 1
				prev[e.To] = id
				q = append(q, e.To)
			}
		}
	}
	return dist, prev
}
func (m *mazeTotals) add(d *dungeon.Dungeon, show bool) {
	var end protocol.RoomID
	m.springs += len(d.Fountains)
	for _, r := range d.Rooms {
		switch r.Role {
		case dungeon.RoleFinal:
			end = r.ID
		case dungeon.RoleCombat:
			m.combats++
			if danger, _ := r.InitialDanger(); danger.Band == dungeon.High {
				m.high++
			}
		}
	}
	from, prev := paths(d, d.FindRoom(d.Start))
	to, _ := paths(d, end)
	for _, r := range d.Rooms {
		if r.Role == dungeon.RoleAltar {
			m.distance = append(m.distance, from[r.ID])
			m.extra = append(m.extra, from[r.ID]+to[r.ID]-from[end])
			if show {
				fmt.Printf("%s center=%v guard/chest=%s extra=%d\n", r.ID, r.Bounds.Center(), prev[r.ID], from[r.ID]+to[r.ID]-from[end])
			}
		} else if r.ID != end {
			continue
		}
		if show {
			var route []protocol.RoomID
			for id := r.ID; id != ""; id = prev[id] {
				route = append(route, id)
			}
			slices.Reverse(route)
			fmt.Println(route)
		}
	}
}
func summary(v []int) string {
	if len(v) == 0 {
		return "empty"
	}
	sum := 0
	for _, n := range v {
		sum += n
	}
	return fmt.Sprintf("%d..%d mean=%.3f", slices.Min(v), slices.Max(v), float64(sum)/float64(len(v)))
}
