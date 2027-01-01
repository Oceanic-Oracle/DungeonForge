package dungeon

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Captured on 402a826 (v13), before party planning. Includes every public
// room/fountain/prop/door, as well as each solo position, trait, and wave.
func TestPartyPlanKeepsV13Seeds(t *testing.T) {
	for _, tc := range []struct {
		seed           int64
		geometry, solo string
	}{
		{15, "2daecc9e95923e5a438420a7b31e5157bbbcd8ce25cab27084ca42ee880f98fe", "f228f3baa3cb24cc7912cb8de959d38b9c89aef0048b08271475e23045bc6483"},
		{42, "7c270e2cebd1dbb84f4b07d5311e7b56bef050ebd4a2bf2b1fd922ceaa71b104", "2522421ce5e54756c307b60ad1c4fe4a0b1f40519623c22f572274add91977c6"},
	} {
		l := finishPatrol(buildMazeBase(tc.seed, 0, tc.seed, true), tc.seed, 0)
		l.placePartyEncounters(tc.seed, 0)
		d := (*Dungeon)(&l)
		_, hash, err := d.Public().Encode()
		if err != nil || fmt.Sprintf("%x", hash) != tc.geometry {
			t.Fatal(tc.seed, "changed geometry", hash, err)
		}
		type plan struct {
			ID     p.RoomID
			Spawns []Spawn
			Waves  [][]p.EnemyKind
		}
		var plans []plan
		for _, r := range d.Rooms {
			a := plan{ID: r.ID, Spawns: r.PartySpawns(1)}
			for _, v := range r.Waves {
				a.Waves = append(a.Waves, v.ForParty(1))
			}
			plans = append(plans, a)
		}
		raw, err := json.Marshal(plans)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != tc.solo {
			t.Fatal(tc.seed, "changed solo encounter")
		}
	}
}

func TestPartyEncounterBudgets(t *testing.T) {
	var totals, actors [3]int
	var tierTotals [3][3]int
	var tierPeaks [3]int
	rooms, maxTrio := 0, 0
	for seed := int64(1); seed <= 128; seed++ {
		g, err := GenerateMaze(seed)
		if err != nil || g.Fallback {
			t.Fatal(seed, err, g.Rejections)
		}
		depths := g.Layout.encounterDepths()
		if seed == 15 && depths["m12"] != 4 {
			t.Fatal("m12 must remain in the early ramp", depths["m12"])
		}
		for i, r := range g.Layout.Rooms {
			if len(r.Waves) > 0 {
				for _, wave := range r.Waves {
					last := 0
					for n, count := range []int{3, 5, 7} {
						kinds := wave.ForParty(n + 1)
						sum, cc := 0, 0
						for _, k := range kinds {
							points, ok := config.DangerBase(k)
							if !ok {
								t.Fatal(seed, r.ID, k)
							}
							sum += points
							if k == p.Spearman || k == p.Spirit {
								cc++
							}
						}
						if len(kinds) != count || sum < last+5 || cc > 1 {
							t.Fatal(seed, r.ID, n, kinds, sum, cc)
						}
						last = sum
					}
				}
				continue
			}
			if i < 6 || r.Role != RoleCombat {
				if !slices.Equal(r.Spawns, r.PartySpawns(3)) {
					t.Fatal("modified opening or boss", seed, r.ID)
				}
				continue
			}
			rooms++
			base, err := r.PartyDanger(1)
			if err != nil {
				t.Fatal(err)
			}
			depth, found := depths[r.ID]
			if !found || depth < 1 {
				t.Fatal("disconnected scaled room", seed, r.ID)
			}
			tier := 2
			switch {
			case depth <= 4:
				tier = 0
			case depth <= 7:
				tier = 1
			}
			pct := [3][3]int{{100, 130, 160}, {100, 145, 180}, {100, 155, 190}}[tier]
			for n, scale := range pct {
				expected := (scale*base.Score + 50) / 100
				z, err := r.PartyDanger(n + 1)
				plan := r.PartySpawns(n + 1)
				// Only a full trio formation can stop short of the target.
				missing := expected - z.Score
				// A compact, more expensive replacement may inherit an existing
				// shortfall. Verify the ORIGINAL full formation on this very seed
				// instead of inferring its cap from the new actor count.
				originalAtCap := len(plan) == 10
				if !originalAtCap && n == 2 && missing > 0 && len(plan) > 0 && campaignRole(plan[0].Kind) {
					old, genErr := generateMaze(seed, legacyRoleLayout)
					if genErr != nil {
						t.Fatal(genErr)
					}
					previous := (*Dungeon)(&old.Layout).Room(r.ID)
					original, priceErr := previous.PartyDanger(3)
					originalAtCap = priceErr == nil && len(previous.PartySpawns(3)) == 10 && original.Score == z.Score
				}
				if err != nil || missing != 0 && (n != 2 || !originalAtCap || missing < 0 || missing > 7) {
					t.Fatal(seed, r.ID, n, z.Score, expected, err)
				}
				actorKinds := map[p.EnemyKind]int{}
				for _, s := range plan {
					actorKinds[s.Kind]++
				}
				baseArchers := 0
				for _, s := range r.Spawns {
					if s.Kind == p.SkeletonArcher {
						baseArchers++
					}
				}
				if actorKinds[p.SkeletonArcher] != baseArchers {
					t.Fatal("archer spam", seed, r.ID)
				}
				if n == 2 && !slices.Equal(r.PartySpawns(2), plan[:len(r.PartySpawns(2))]) {
					t.Fatal("trio lost duo roster")
				}
				if n == 2 && len(actorKinds) < 2 && !(actorKinds[p.BoneRat] > 0 && base.Score <= 4 && tier <= 1) {
					t.Fatal("no mixed role", seed, r.ID, plan)
				}
				totals[n] += z.Score
				tierTotals[tier][n] += z.Score
				actors[n] += len(plan)
				if n == 2 {
					maxTrio = max(maxTrio, len(plan))
					tierPeaks[tier] = max(tierPeaks[tier], len(plan))
				}
			}
		}
	}
	t.Logf("%d ordinary post-opening rooms; aggregate threat=%v, actor counts=%v; max trio=%d; tier budgets=%v tier max trio=%v", rooms, totals, actors, maxTrio, tierTotals, tierPeaks)
	if tierPeaks[0] > 9 || tierPeaks[1] > 10 || tierPeaks[2] > 10 {
		t.Fatal("crowded reinforcement tier", tierPeaks)
	}
	for _, scores := range tierTotals {
		if scores[0] == 0 || scores[1] == 0 || scores[2] == 0 {
			t.Fatal("missing ramp band", tierTotals)
		}
	}
}
