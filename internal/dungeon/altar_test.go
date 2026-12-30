package dungeon

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func mazeAltars(d *Dungeon) (guarded *Room, ordinary []*Room) {
	for _, r := range d.Rooms {
		if r.Role != RoleAltar {
			continue
		}
		edges := d.Neighbors(r.ID)
		if len(edges) == 1 && d.Room(edges[0].To).Role == RoleMiniboss {
			guarded = r
		} else {
			ordinary = append(ordinary, r)
		}
	}
	return
}

func TestAltarGraph(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		mutate     func(*Dungeon)
	}{
		{"shared guard", "invalid altar guard", func(d *Dungeon) {
			_, rooms := mazeAltars(d)
			for i, e := range d.Transitions {
				if e.To == rooms[1].ID {
					d.Transitions[i].From = d.Neighbors(rooms[0].ID)[0].To
				}
			}
		}},
		{"bypass", "invalid altar entrance", func(d *Dungeon) {
			guarded, _ := mazeAltars(d)
			d.Transitions = append(d.Transitions, Transition{From: "m02", To: guarded.ID})
		}},
		{"weak guard", "invalid altar guard", func(d *Dungeon) {
			_, rooms := mazeAltars(d)
			g := d.Room(d.Neighbors(rooms[1].ID)[0].To)
			g.Spawns = d.Room("m03").Spawns
		}},
		{"required miniboss", "invalid Morgrave arena degree", func(d *Dungeon) {
			d.Transitions = append(d.Transitions, Transition{From: "morgrave", To: "m02"})
		}},
		{"missing miniboss", "invalid Morgrave encounter", func(d *Dungeon) {
			d.Room("morgrave").Spawns = nil
		}},
		{"extra boss", "invalid Morgrave encounter", func(d *Dungeon) {
			d.Room("morgrave").Spawns = append(d.Room("morgrave").Spawns, d.Room("morgrave").Spawns[0])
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
	// Keep the side-branch geometry but force the final encounter at the only
	// exit from the opening spring into the main grid.
	a, b := d.Room("m06"), (*Room)(nil)
	for _, r := range d.Rooms {
		if r.Role == RoleFinal {
			b = r
		}
	}
	if b == nil {
		t.Fatal("no final room")
	}
	a.Role, b.Role = b.Role, a.Role
	a.Spawns, b.Spawns = b.Spawns, a.Spawns
	for _, r := range []*Room{a, b} {
		for i := range r.Spawns {
			r.Spawns[i].Position = r.Bounds.Center().Add(slots[i])
		}
	}
	a.Spawns[0].Position = a.Bounds.Center()
	if _, err := CheckMaze(l); err == nil || !strings.Contains(err.Error(), "Morgrave bypass/required branch") {
		t.Fatal(err)
	}
}

func TestAltarOrders(t *testing.T) {
	for _, seed := range []int64{15, 42, 912, 2178, -1} {
		g, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(seed, err)
		}
		d, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		guarded, ordinary := mazeAltars(d)
		if guarded == nil || len(ordinary) != 2 {
			t.Fatal(seed, "altar graph")
		}
		var final protocol.RoomID
		for _, r := range d.Rooms {
			if r.Role == RoleFinal {
				final = r.ID
			}
		}
		ids := []protocol.RoomID{guarded.ID, ordinary[0].ID, ordinary[1].ID}
		for _, first := range ids {
			for _, second := range ids {
				if second == first {
					continue
				}
				order := []protocol.RoomID{first, second}
				for _, third := range ids {
					if third != first && third != second {
						order = append(order, third)
					}
				}
				start := d.FindRoom(d.Start)
				cleared := false
				for _, target := range append(order, final) {
					// Model actual visit ordering: an uncleared Morgrave is admitted only
					// when heading to its own altar for the first time, never used to enter
					// either other altar or the final arena.
					routeClearsGuard := target == guarded.ID
					q := []protocol.RoomID{start}
					seen := map[protocol.RoomID]bool{start: true}
					for i := 0; i < len(q); i++ {
						for _, e := range d.Neighbors(q[i]) {
							role := d.Room(e.To).Role
							if seen[e.To] || e.To != target && (role == RoleFinal || role == RoleAltar) || role == RoleMiniboss && !cleared && !routeClearsGuard {
								continue
							}
							seen[e.To] = true
							q = append(q, e.To)
						}
					}
					if !seen[target] {
						t.Fatal(seed, order, target)
					}
					cleared = cleared || routeClearsGuard
					start = target
				}
			}
		}
	}
}

func TestMinibossGate(t *testing.T) {
	for _, seed := range []int64{15, 42, 123, 789, -100} {
		g, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(seed, err)
		}
		d, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		mini := d.Room("morgrave")
		altar, _ := mazeAltars(d)
		entrance := d.Neighbors(altar.ID)[0]
		gate := d.Doors[entrance.Entry]
		// Before/after the encounter both gate directions pass; during it neither
		// the center nor off-center lanes can cross. A death does not create
		// another route, and resetting the room leaves the same physical gate.
		for _, closed := range []bool{false, true, false, true, false} {
			d.SetRoomDoors(mini, closed)
			for _, tangent := range []float32{-1.25, 0, 1.25} {
				for _, side := range []float32{-1, 1} {
					at := gate.Position.Add(gate.Inward.Perp().Mul(tangent))
					start := at.Add(gate.Inward.Mul(2 * side))
					target := at.Add(gate.Inward.Mul(-2 * side))
					end := d.Move(start, target.Sub(start), config.PlayerRadius)
					if closed {
						if end.Sub(at).Dot(gate.Inward)*side <= 0 || d.LineClear(start, target) {
							t.Fatal(seed, "closed miniboss gate leaks", end)
						}
					} else if end.Distance(target) > .02 {
						t.Fatal(seed, "miniboss gate cannot reopen", end, target)
					}
				}
			}
		}
		m := d.Public()
		for _, room := range m.Rooms {
			if room.Role == RoleMiniboss || room.Role == RoleFinal {
				t.Fatal("private boss role leaked before discovery")
			}
		}
	}
}

// Exhaustive acceptance batch, opt in using DF_ALTAR_AUDIT=1; each generated
// graph has already passed CheckMaze's geometry and blocker-removal proof.
// The separate audit counts encounter/altar placement in the resulting layout,
// including retries, rather than assuming a generator candidate is valid.
func TestGuardedAltar10000(t *testing.T) {
	if os.Getenv("DF_ALTAR_AUDIT") == "" {
		t.Skip("10000 seeded mazes; set DF_ALTAR_AUDIT=1")
	}
	const n = 10000
	workers := min(8, runtime.GOMAXPROCS(0))
	type report struct {
		visited, retries, fallbacks      int
		branches                         [3]int
		minRooms, maxRooms               int
		maxLights, maxProps, maxMapBytes int
		err                              error
	}
	results := make(chan report, workers)
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			out := report{minRooms: maxRooms}
			defer func() { results <- out }()
			for seed := int64(worker + 1); seed <= n; seed += int64(workers) {
				g, err := GenerateMaze(seed)
				if err != nil {
					out.err = fmt.Errorf("seed %d: %w", seed, err)
					return
				}
				out.visited++
				out.retries += g.Attempt
				if g.Fallback {
					out.fallbacks++
				}
				out.minRooms = min(out.minRooms, len(g.Layout.Rooms))
				out.maxRooms = max(out.maxRooms, len(g.Layout.Rooms))
				d := (*Dungeon)(&g.Layout)
				lights := 0
				for _, p := range d.Props {
					if p.Kind == Brazier {
						lights++
					}
				}
				raw, err := json.Marshal(d.Public())
				if err != nil {
					out.err = err
					return
				}
				if lights > MaxTorches || len(d.Props) > 512 || len(raw) >= protocol.MaxFrameSize {
					out.err = fmt.Errorf("seed %d: render or wire capacity exceeded", seed)
					return
				}
				out.maxLights = max(out.maxLights, lights)
				out.maxProps = max(out.maxProps, len(d.Props))
				out.maxMapBytes = max(out.maxMapBytes, len(raw))
				a, others := mazeAltars(d)
				if a == nil || len(others) != 2 || len(d.Neighbors("morgrave")) != 2 {
					out.err = fmt.Errorf("seed %d: invalid altar topology", seed)
					return
				}
				switch a.ID {
				case "altar1":
					out.branches[0]++
				case "altar2":
					out.branches[1]++
				case "altar3":
					out.branches[2]++
				default:
					out.err = fmt.Errorf("seed %d: unexpected altar ID %s", seed, a.ID)
					return
				}
				morgrave, lich, arena, final := 0, 0, 0, 0
				for _, r := range d.Rooms {
					if r.Role == RoleMiniboss {
						arena++
					}
					if r.Role == RoleFinal {
						final++
					}
					for _, s := range r.Spawns {
						if s.Kind == protocol.Morgrave {
							morgrave++
						}
						if s.Kind == protocol.Lich {
							lich++
						}
					}
				}
				if morgrave != 1 || lich != 1 || arena != 1 || final != 1 {
					out.err = fmt.Errorf("seed %d: boss counts %d %d %d %d", seed, morgrave, lich, arena, final)
					return
				}
			}
		}(worker)
	}
	wg.Wait()
	close(results)
	total := report{minRooms: maxRooms}
	for r := range results {
		if r.err != nil {
			t.Fatal(r.err)
		}
		total.visited += r.visited
		total.retries += r.retries
		total.fallbacks += r.fallbacks
		total.minRooms = min(total.minRooms, r.minRooms)
		total.maxRooms = max(total.maxRooms, r.maxRooms)
		total.maxLights = max(total.maxLights, r.maxLights)
		total.maxProps = max(total.maxProps, r.maxProps)
		total.maxMapBytes = max(total.maxMapBytes, r.maxMapBytes)
		for i := range total.branches {
			total.branches[i] += r.branches[i]
		}
	}
	if total.visited != n || total.fallbacks != 0 || total.branches[0] < n/10 || total.branches[1] < n/10 || total.branches[2] < n/10 {
		t.Fatal(total)
	}
	t.Logf("%d seeds: guarded altar1/2/3 = %v; rooms %d..%d; retries %d; fallbacks %d; other altars independent and geometric Lich route intact (runtime key seal separate)", total.visited, total.branches, total.minRooms, total.maxRooms, total.retries, total.fallbacks)
	t.Logf("largest generated render/map workload: %d torches (capacity %d), %d props (capacity 512), %d bytes JSON map (frame limit %d)", total.maxLights, MaxTorches, total.maxProps, total.maxMapBytes, protocol.MaxFrameSize)
}
