package dungeon

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Protect public economy, topology and all v18 danger budgets even where
// the private encounter recipe changes. The accepted attempt is itself
// checked independently against the previous generation pipeline.
func TestCampaignRoleContracts(t *testing.T) {
	seeds := make([]int64, 128)
	for i := range seeds {
		seeds[i] = int64(i + 1)
	}
	seeds = append(seeds, 872589530)
	expected := []p.EnemyKind{p.Shieldbearer, p.CaveSpider, p.PossessedKnight, p.Gargoyle, p.BoneGolem}
	oldKinds, newKinds := [3]map[p.EnemyKind]bool{}, [3]map[p.EnemyKind]bool{}
	for i := range oldKinds {
		oldKinds[i] = map[p.EnemyKind]bool{}
		newKinds[i] = map[p.EnemyKind]bool{}
	}
	waves := map[p.EnemyKind]int{}
	ordinary := map[p.EnemyKind]int{}
	for _, seed := range seeds {
		old, err := generateMaze(seed, legacyRoleLayout)
		if err != nil {
			t.Fatal(err)
		}
		g, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		repeat, err := GenerateMaze(seed)
		if err != nil || !reflect.DeepEqual(g, repeat) || g.Attempt != old.Attempt || g.Fallback || old.Fallback {
			t.Fatal("attempt/repeated seed", seed, g.Attempt, old.Attempt, err)
		}
		a, b := (*Dungeon)(&old.Layout), (*Dungeon)(&g.Layout)
		if !reflect.DeepEqual(a.Public(), b.Public()) || a.MazeCurse(seed).ID != b.MazeCurse(seed).ID {
			t.Fatal("public map or secret changed", seed)
		}
		count := map[p.EnemyKind]int{}
		for i, r := range g.Layout.Rooms {
			o := old.Layout.Rooms[i]
			protected := i < 6 || o.Role != RoleCombat || o.Mimic || o == a.MazeCurse(seed) || slices.ContainsFunc(o.Spawns, func(s Spawn) bool { return s.Elite || s.Trait != "" || s.Kind == p.Necromancer })
			if o.ID != r.ID || o.Mimic != r.Mimic || len(r.Waves) != len(o.Waves) {
				t.Fatal(seed, r.ID, "room changed")
			}
			for party := 1; party <= p.MaxParty; party++ {
				if protected && !reflect.DeepEqual(o.PartySpawns(party), r.PartySpawns(party)) {
					t.Fatal(seed, r.ID, party, "protected roster changed")
				}
				za, e := r.PartyDanger(party)
				if e != nil {
					t.Fatal(e)
				}
				zb, e := o.PartyDanger(party)
				if e != nil {
					t.Fatal(e)
				}
				if za.Score != zb.Score || za.Band != zb.Band || len(za.Groups) != len(zb.Groups) {
					t.Fatal("room cost changed", seed, r.ID, party, za, zb)
				}
				for j, v := range za.Groups {
					if v.Total() != zb.Groups[j].Total() {
						t.Fatal("party tier repriced", seed, r.ID, party, j)
					}
				}
				for _, s := range o.PartySpawns(party) {
					oldKinds[party-1][s.Kind] = true
				}
				for _, s := range r.PartySpawns(party) {
					newKinds[party-1][s.Kind] = true
				}
				if len(r.Spawns) > 0 && slices.Contains(expected, r.Spawns[0].Kind) {
					k := r.Spawns[0].Kind
					members := r.PartySpawns(party)
					var kinds []p.EnemyKind
					for _, s := range members {
						kinds = append(kinds, s.Kind)
						if !b.CanOccupy(s.Position, config.Monsters[s.Kind].Radius) {
							t.Fatal("invalid footprint", seed, r.ID, s)
						}
					}
					if party == 1 {
						ordinary[k]++
						count[k]++
					}
					for _, kk := range kinds[1:] {
						if slices.Contains(expected, kk) || kk == p.Spearman || kk == p.Spirit || kk == p.SkeletonCleric || kk == p.Necromancer {
							t.Fatal("stacked role or control", seed, r.ID, kinds)
						}
					}
					if k == p.BoneGolem && (len(members)+2 > config.MazeWaveLimit(party) || min(r.Bounds.Max.X-r.Bounds.Min.X, r.Bounds.Max.Y-r.Bounds.Min.Y) < 20) {
						t.Fatal("no room for both summons", seed, r.ID, party)
					}
					if k == p.Gargoyle && !slices.Contains(b.CampaignGargoyleSeats(r), members[0].Position) {
						t.Fatal("unmarked statue seat", seed, r.ID, members[0])
					}
					if k == p.Shieldbearer && party == 1 && !validRoleGroup(r, party) {
						t.Fatal("unreadable solo shield gallery", seed, r.ID, kinds)
					}
					if k == p.Shieldbearer && !slices.Contains(kinds, p.SkeletonArcher) {
						t.Fatal("shield without protected shooter", seed, r.ID, kinds)
					}
					if k == p.Gargoyle && (!statueColonnadeRegion(r) || len(r.Waves) != 0) {
						t.Fatal("ambush without colonnade", seed, r.ID)
					}
				}
			}
			special := 0
			for j, w := range r.Waves {
				oldWave := o.Waves[j]
				if w.Interval != oldWave.Interval || w.Pause != oldWave.Pause || w.Count != oldWave.Count || !slices.Equal(w.Points, oldWave.Points) || j < 2 && !slices.Equal(w.Kinds, oldWave.Kinds) {
					t.Fatal("warmup/timing/points", seed, r.ID, j)
				}
				for n := 1; n <= 3; n++ {
					for _, k := range w.ForParty(n) {
						newKinds[n-1][k] = true
					}
					for _, k := range oldWave.ForParty(n) {
						oldKinds[n-1][k] = true
					}
				}
				if !slices.Equal(w.Kinds, oldWave.Kinds) {
					special++
					allowed := 0
					for _, k := range w.Kinds {
						if k == p.CaveSpider || k == p.PossessedKnight {
							waves[k]++
							allowed++
						}
						if k == p.Gargoyle || k == p.BoneGolem || k == p.Shieldbearer || k == p.Spearman || k == p.Spirit || k == p.SkeletonCleric {
							t.Fatal("contradictory wave", seed, r.ID, j, w.Kinds)
						}
					}
					if allowed != 1 {
						t.Fatal("unbudgeted changed row", r.ID, w.Kinds)
					}
				}
			}
			if special > 1 {
				t.Fatal("repeated special wave", seed, r.ID)
			}
		}
		for _, n := range count {
			if n > 1 {
				t.Fatal("repeated major formation", seed, count)
			}
		}
	}
	for i := range oldKinds {
		for k := range oldKinds[i] {
			if !newKinds[i][k] {
				t.Fatal("lost old monster", i, k)
			}
		}
		for _, k := range expected {
			if !newKinds[i][k] {
				t.Fatal("new monster unreachable", i, k)
			}
		}
	}
	for _, k := range expected {
		if ordinary[k] < 5 {
			t.Fatal("major role exceptionally rare", k, ordinary)
		}
	}
	if waves[p.PossessedKnight] < 20 || waves[p.CaveSpider] < 100 {
		t.Fatal("new wave variants did not appear", waves)
	}
	t.Logf("%d repeated seeds; old public maps, attempt, fork, curse, bosses, reward bands, party danger tuples and all points/cadences unchanged. Ordinary roles=%v special waves=%v", len(seeds), ordinary, waves)
}
func TestCampaignRoleWaveValidation(t *testing.T) {
	for _, bad := range [][]p.EnemyKind{{p.BoneGolem, rat, rat, W, rat, A, W}, {p.Gargoyle, rat, rat, W, rat, A, W}, {p.PossessedKnight, skull, rat, W, rat, A, W}, {p.CaveSpider, rat, rat, spear, rat, A, W}, {p.Shieldbearer, rat, rat, W, rat, A, W}} {
		if validMazeWavePack(bad) {
			t.Fatal(fmt.Sprintf("unapproved row validated %v", bad))
		}
	}
}
