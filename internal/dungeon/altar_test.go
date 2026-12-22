package dungeon

import (
	"dungeonforge/internal/protocol"
	"strings"
	"testing"
)

func TestAltarGraph(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		mutate     func(*Dungeon)
	}{
		{"shared guard", "invalid altar guard", func(d *Dungeon) {
			for i, e := range d.Transitions {
				if e.To == "altar3" {
					d.Transitions[i].From = d.Neighbors("altar1")[0].To
				}
			}
		}},
		{"bypass", "invalid altar entrance", func(d *Dungeon) {
			d.Transitions = append(d.Transitions, Transition{From: "m02", To: "altar2"})
		}},
		{"weak guard", "invalid altar guard", func(d *Dungeon) {
			g := d.Room(d.Neighbors("altar3")[0].To)
			g.Spawns = d.Room("m03").Spawns
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := mazeLayout(15, 0, 15)
			d := (*Dungeon)(&l)
			tc.mutate(d)
			if err := checkAltars(d); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatal(err)
			}
			if _, err := CheckMaze(l); err == nil {
				t.Fatal("invalid layout accepted")
			}
		})
	}
}

func TestAltarBehindFinal(t *testing.T) {
	l := mazeLayout(15, 0, 15)
	d := (*Dungeon)(&l)
	// Keep geometry and all three guards intact. The only exit from the
	// opening spring into the main grid now goes through the boss.
	a, b := d.Room("m06"), d.Room("m64")
	a.Role, b.Role = b.Role, a.Role
	a.Spawns, b.Spawns = b.Spawns, a.Spawns
	for _, r := range []*Room{a, b} {
		for i := range r.Spawns {
			r.Spawns[i].Position = r.Bounds.Center().Add(slots[i])
		}
	}
	a.Spawns[0].Position = a.Bounds.Center()
	if _, err := CheckMaze(l); err == nil || !strings.Contains(err.Error(), "reachable=") {
		t.Fatal(err)
	}
}

func TestAltarOrders(t *testing.T) {
	l := mazeLayout(15, 0, 15)
	d := (*Dungeon)(&l)
	ids := []protocol.RoomID{"altar1", "altar2", "altar3"}
	for _, first := range ids {
		for _, second := range ids {
			if first == second {
				continue
			}
			order := []protocol.RoomID{first, second}
			for _, third := range ids {
				if third != first && third != second {
					order = append(order, third)
				}
			}
			start := d.FindRoom(d.Start)
			for _, target := range append(order, "m64") {
				q := []protocol.RoomID{start}
				seen := map[protocol.RoomID]bool{start: true}
				for i := 0; i < len(q); i++ {
					for _, e := range d.Neighbors(q[i]) {
						role := d.Room(e.To).Role
						if seen[e.To] || e.To != target && (role == RoleFinal || role == RoleAltar) {
							continue
						}
						seen[e.To] = true
						q = append(q, e.To)
					}
				}
				if !seen[target] {
					t.Fatal(order, target)
				}
				start = target
			}
		}
	}
}
