package dungeon

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestExpeditionRegions(t *testing.T) {
	necros, lures, orders := 0, 0, map[Region]bool{}
	for seed := int64(1); seed <= 128; seed++ {
		g, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		d, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		copy, err := d.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		regions := map[Region]bool{}
		perSeed, lureCount := 0, 0
		depths := g.Layout.encounterDepths()
		for i, r := range d.Rooms {
			if r.Region < Fortress || r.Region > Chapel || copy.Room(r.ID).Region != r.Region || copy.Room(r.ID).Mimic {
				t.Fatalf("public map %d %s", seed, r.ID)
			}
			if depths[r.ID] == 3 && i >= 6 {
				orders[r.Region] = true
			}
			regions[r.Region] = true
			z, err := r.InitialDanger()
			if err != nil {
				t.Fatal(err)
			}
			if r.Mimic {
				if i < 6 || z.Band != Medium || r.Role != RoleCombat || len(r.Waves) != 0 || len(d.Neighbors(r.ID)) < 2 {
					t.Fatal("mimic replaces a reward", seed, r.ID)
				}
				lureCount++
			}
			for _, s := range r.Spawns {
				if s.Kind == p.Necromancer {
					perSeed++
					if i < 6 || z.Band != High || len(r.Spawns) < 2 || depths[r.ID] < 3 {
						t.Fatal(seed, r.ID, z)
					}
				}
			}
		}
		if len(regions) != 4 || lureCount > 1 || perSeed > 2 {
			t.Fatal(seed, regions, lureCount, perSeed)
		}
		necros += perSeed
		lures += lureCount
	}
	t.Log("128 mazes:", necros, "necromancers,", lures, "mimics")
	if len(orders) != 2 || necros < 128 || lures < 100 {
		t.Fatal(orders, necros, lures)
	}
}
