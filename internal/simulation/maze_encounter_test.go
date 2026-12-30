package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"os"
	"testing"
)

func TestMazeEncounterAudit(t *testing.T) {
	if os.Getenv("DF_SWARM_AUDIT") == "" {
		t.Skip("10000 seeds")
	}
	var hordes, single, bad, retries, fallback, chests, shards, canBuy, packs int
	bands := map[d.DangerBand]int{}
	for seed := int64(1); seed <= 10000; seed++ {
		g, err := d.GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		retries += len(g.Rejections)
		if g.Fallback {
			fallback++
		}
		var bag p.Relics
		bought := false
		maze, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range maze.AllRooms() {
			if r.Role != d.RoleCombat {
				continue
			}
			danger, err := r.InitialDanger()
			if err != nil {
				t.Fatal(err)
			}
			if danger.Horde {
				hordes++
			} else {
				bands[danger.Band]++
				if len(r.Spawns) == 1 {
					single++
				}
				w, a, c := 0, 0, 0
				for _, s := range r.Spawns {
					switch s.Kind {
					case p.SkeletonWarrior:
						w++
					case p.SkeletonArcher:
						a++
					case p.SkeletonCleric:
						c++
					}
				}
				if w >= 2 && a > 0 {
					packs++
				}
				// Patrols can be a single warrior or archer. Priests still
				// require an escort, and two warriors plus an archer are High.
				if c > 0 && len(r.Spawns) == 1 || w >= 2 && a > 0 && danger.Band != d.High {
					bad++
				}
			}
			if danger.Band == d.High {
				chests++
				receiveRelic(&bag, rollRelic(seed, r.ID), -1)
				if bag.Shards >= config.RelicUpgradeCost {
					for _, rank := range bag.Best {
						if rank > 0 && rank < 3 {
							bought = true
						}
					}
				}
			}
		}
		if bought {
			canBuy++
		}
		if bad != 0 || hordes != config.MazeHordes*int(seed) || packs > bands[d.High] {
			t.Fatal(seed, bad, single, hordes, packs)
		}
		shards += bag.Shards
		if seed == 100 || seed == 10000 {
			t.Log(seed, bands, "hordes", hordes, "single", single, "packs", packs, "bad", bad, "retries", retries, "fallback", fallback, "chests", chests, "shards", shards, "affordable", canBuy)
		}
	}
}
