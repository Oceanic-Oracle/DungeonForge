package dungeon

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestCompactRuns(t *testing.T) {
	fallbacks := 0
	var minDrop, maxDrop, teleSteps int = 100, 0, 0
	for i := 0; i <= 256; i++ {
		seed := int64(i)
		if i == 0 {
			seed = 872589530
		}
		g, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		if g.Fallback {
			fallbacks++
		}
		d, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		m, err := d.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		chests, bonus := 0, 0
		var waveRooms [3]int
		var sites [3]*Room
		for _, r := range d.Rooms {
			z, err := r.InitialDanger()
			if err != nil {
				t.Fatal(err)
			}
			if r.Role == RoleCombat && z.Band == High {
				chests++
			}
			if n := len(r.Waves); n > 0 {
				if n < 7 || n > 9 || z.Band != High || r.Mimic {
					t.Fatal("invalid horde", seed, r.ID, n, z.Band)
				}
				waveRooms[n-7]++
				for j, wave := range r.Waves {
					if wave.Interval < 180 || wave.Interval > 270 || wave.Pause < 20 || wave.Pause > 40 {
						t.Fatal("wave timing", seed, r.ID, j)
					}
					if j < 2 && (wave.Kinds[1] != rat || wave.Kinds[2] != rat) {
						t.Fatal("overloaded opening", seed, r.ID, j)
					}
				}
			}
			if r.Mimic {
				bonus++
			}
			if r.Portal == 0 {
				continue
			}
			if d.PortalWall(r).Y-r.Bounds.Min.Y > 1 || d.PortalWall(r).Distance(d.PortalPosition(r)) > config.InteractionRange || m.PortalPosition(m.Room(r.ID)) != d.PortalPosition(r) {
				t.Fatal("portal offset", seed, r.ID)
			}
			for _, edge := range d.Neighbors(r.ID) {
				g := d.Opening(edge)
				if g.Inward.Y > 0 && g.Position.Distance(d.PortalWall(r)) < g.Width*.5+1.85 {
					t.Fatal("portal overlaps doorway", seed, r.ID)
				}
			}
			if r.Role != RoleRest || !d.CanOccupy(d.PortalPosition(r), config.PlayerRadius) || m.Room(r.ID).Portal != r.Portal {
				t.Fatal(seed, "portal", r.ID)
			}
			sites[r.Portal-1] = r
		}
		if waveRooms != [3]int{2, 2, 2} {
			t.Fatal("missing wave tier", seed, waveRooms)
		}
		if chests < 11 || chests > 12 || bonus > 1 {
			t.Fatal(seed, chests, bonus)
		}
		// At most one rank-II mimic drop and two bonus shards. Even if every
		// other find is converted, three max-rank slots must remain out of reach.
		if chests+bonus-3+2*bonus >= (6-bonus)*config.RelicUpgradeCost {
			t.Fatal("excess shards", seed)
		}
		minDrop, maxDrop = min(minDrop, chests+bonus), max(maxDrop, chests+bonus)
		for j, r := range sites {
			if r == nil {
				t.Fatal(seed, "missing portal", j)
			}
		}
		for j, r := range sites {
			walk := g.Layout.walkDistances(r.ID)[sites[(j+1)%3].ID]
			if walk < 2 {
				t.Fatal(seed, "adjacent portals", r.ID)
			}
			if i == 0 {
				teleSteps += walk
				t.Log("portal", j+1, r.ID, "walking distance", walk)
			}
		}
		if i == 0 {
			z, _ := CheckMaze(g.Layout)
			t.Log(seed, "rooms", len(d.Rooms), "fountains", len(d.Fountains), "chests", chests+bonus, "final distance", z.Distance, "portal loop", teleSteps)
		}
	}
	t.Log("257 maps, chests", minDrop, maxDrop, "fallbacks", fallbacks)
	if fallbacks != 0 {
		t.Fatal(fallbacks)
	}
}

func TestGroundFootprints(t *testing.T) {
	r := Room{Role: RoleCombat, Bounds: Rect{Min: protocol.Vec2{X: -10, Y: -10}, Max: protocol.Vec2{X: 10, Y: 10}}}
	for region, at := range map[Region]protocol.Vec2{Fortress: {Y: 2}, Catacombs: {X: -3.7}, Cistern: {X: 2.92, Y: 1.31}, Chapel: {X: 3}} {
		r.Region = region
		if r.GroundAt(at) != region || r.GroundAt(protocol.Vec2{X: 7, Y: 7}) != 0 {
			t.Fatal(region)
		}
	}
	r.Role = RoleRest
	if r.GroundAt(protocol.Vec2{}) != 0 {
		t.Fatal("effect without an inlay")
	}
}
