package dungeon

import (
	"bytes"
	"reflect"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestHordePlan(t *testing.T) {
	lengths := map[int]bool{}
	kinds := map[p.EnemyKind]bool{}
	for seed := int64(1); seed <= 100; seed++ {
		g, err := Generate(seed)
		if err != nil {
			t.Fatal(err)
		}
		d, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		data, _, err := d.Public().Encode()
		if err != nil || bytes.Contains(data, []byte("Waves")) {
			t.Fatal("public plan", err)
		}
		found := false
		for i, r := range d.Rooms {
			if len(r.Waves) == 0 {
				continue
			}
			found = true
			lengths[len(r.Waves)] = true
			var replay Room
			replay.Bounds = r.Bounds
			planWaves(&replay, seed, g.Attempt, "horde-points")
			if !reflect.DeepEqual(r.Waves, replay.Waves) {
				t.Fatal("replay", seed)
			}
			for party := 1; party <= p.MaxParty; party++ {
				cost, cc := 0, 0
				for _, w := range r.Waves {
					if w.Interval < 360 || w.Interval > 600 || w.Pause < 60 || w.Pause > 120 {
						t.Fatal(w)
					}
					for _, k := range w.ForParty(party) {
						kinds[k] = true
						v, _ := config.DangerBase(k)
						cost += v
						if k == p.Spirit || k == p.Spearman {
							cc++
						}
					}
				}
				if cost != config.HordeBudget(party) || cc > 1 {
					t.Fatal(seed, party, cost, cc)
				}
			}
			r.Waves[0].Points[0] = r.Waves[0].Points[1]
			if _, err := Layout(*d).NewDungeon(); err == nil {
				t.Fatal("overlap accepted")
			}
			r.Waves[0].Kinds[0] = ""
			if !reflect.DeepEqual(g.Layout.Rooms[i].Waves, replay.Waves) {
				t.Fatal("shared plan")
			}
		}
		if !found {
			t.Fatal(seed, "missing horde")
		}
	}
	if len(lengths) != 4 || len(kinds) != 5 {
		t.Fatal(lengths, kinds)
	}
}
