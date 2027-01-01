package dungeon

import (
	"cmp"
	"reflect"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Check every authored replacement against the exact old prefix cost,
// including the normal pair/support bonuses (not merely raw base points).
func TestMazeWaveProfileBudgets(t *testing.T) {
	if len(mazePackVariants) != len(mazePacks) {
		t.Fatal("recipe/variant index mismatch")
	}
	for recipe, original := range mazePacks {
		want := mazeWaveDanger(original)
		for profile, variant := range mazePackVariants[recipe] {
			if variant == nil {
				continue
			}
			if len(variant) != config.MazeWaveLimit(p.MaxParty) {
				t.Fatalf("recipe %d profile %d: invalid roster length", recipe, profile)
			}
			if got := mazeWaveDanger(variant); got != want {
				t.Fatalf("recipe %d profile %d: danger %v, want %v", recipe, profile, got, want)
			}
			if !validMazeWavePack(variant) {
				t.Fatalf("recipe %d profile %d: validator rejects variant", recipe, profile)
			}
			counts := map[p.EnemyKind]int{}
			for _, k := range variant {
				counts[k]++
				switch k {
				case rat, skull, spear, p.Spirit, p.Ghoul, W, A, C:
				default:
					t.Fatalf("unexpected horde enemy %q", k)
				}
			}
			if counts[spear]+counts[p.Spirit] > 1 || counts[C] > 1 ||
				counts[W] > 2 || counts[A] > 2 || counts[p.Ghoul] > 2 || counts[skull] > 1 {
				t.Fatalf("recipe %d profile %d: crowd/support caps %v", recipe, profile, counts)
			}
			// The danger score stays identical. Keep the authored alternatives
			// from also quietly adding a large extra tank to a player prefix.
			for party := 1; party <= p.MaxParty; party++ {
				hp := func(kinds []p.EnemyKind) float32 {
					var sum float32
					for _, k := range kinds[:config.MazeWaveLimit(party)] {
						sum += config.Monsters[k].MaxHP
					}
					return sum
				}
				if got, before := hp(variant), hp(original); got > before+35 {
					t.Fatalf("recipe %d profile %d party %d: extra raw HP %.0f", recipe, profile, party, got-before)
				}
			}
		}
	}
}

// Reproduce the v18 selection independently. The selected recipe multiset
// and exact RNG sequence remain fixed, even while the roles/cadence change.
func legacyMazeSelection(seed int64, attempt int, room p.RoomID) []int {
	rng := stream(seed, attempt, 18, "maze/waves/"+string(room))
	order := rng.Perm(len(mazePacks))
	for i := 0; i < 2; i++ {
		for j := i; j < len(order); j++ {
			if mazePacks[order[j]][1] == rat && mazePacks[order[j]][2] == rat {
				order[i], order[j] = order[j], order[i]
				break
			}
		}
	}
	return order
}

func TestMazeWaveProfileCadence(t *testing.T) {
	for seed := int64(-512); seed <= 512; seed++ {
		for n := config.MazeMinWaves; n <= config.MazeMaxWaves; n++ {
			// Thousands of differing samples; this runs without generating map
			// geometry, so it remains cheap in the ordinary test suite.
			selected := legacyMazeSelection(seed, 0, "m14")[:n]
			packs := composeMazeWaves(selected)
			before, after := map[[p.MaxParty]int]int{}, map[[p.MaxParty]int]int{}
			for _, recipe := range selected {
				before[mazeWaveDanger(mazePacks[recipe])]++
			}
			for i, pack := range packs {
				after[mazeWaveDanger(pack)]++
				if !validMazeWavePack(pack) {
					t.Fatal(seed, n, i, "invalid composed pack")
				}
				if i < 2 && !slices.Equal(pack, mazePacks[selected[i]]) {
					t.Fatal(seed, n, i, "changed warm-up")
				}
				for _, old := range packs[:i] {
					if slices.Equal(old, pack) {
						t.Fatal(seed, n, i, "repeated formation")
					}
				}
			}
			if !reflect.DeepEqual(before, after) {
				t.Fatalf("seed %d waves %d: changed recipe budgets %v vs %v", seed, n, before, after)
			}
			bestFinal := 0
			for i := 2; i < n; i++ {
				bestFinal = max(bestFinal, mazeWaveDanger(mazePacks[selected[i]])[0])
			}
			if mazeWaveDanger(packs[n-1])[0] != bestFinal {
				t.Fatal(seed, n, "final wave lost the strongest solo recipe")
			}
			var wantSoloSupport, gotSoloSupport, gotRanged, gotMelee, breath bool
			supportWaves := 0
			soloKinds := map[[3]p.EnemyKind]bool{}
			for i, pack := range packs[2:] {
				solo := [3]p.EnemyKind(pack[:3])
				slices.Sort(solo[:])
				soloKinds[solo] = true
				gotRanged = gotRanged || slices.Contains(pack[:3], A) || slices.Contains(pack[:3], p.Spirit)
				if slices.Contains(pack, C) {
					supportWaves++
				}
				gotSoloSupport = gotSoloSupport || slices.Contains(pack[:3], C)
				gotMelee = gotMelee || (!slices.Contains(pack[:3], A) && !slices.Contains(pack[:3], p.Spirit) &&
					!slices.Contains(pack[:3], C) && (slices.Contains(pack[:3], W) || slices.Contains(pack[:3], p.Ghoul) || slices.Contains(pack[:3], spear)))
				if variant := mazeWavePack(selected[i+2], waveSupport); variant != nil {
					wantSoloSupport = wantSoloSupport || slices.Contains(variant[:3], C)
				}
				// A pressure peak followed by a breather, before escalation
				// into the final mixed pack. Compare the full budget ordering
				// including ties so identical solo scores still count.
				if i > 0 && i < len(packs)-3 {
					a, b := mazeWaveDanger(packs[i+1]), mazeWaveDanger(pack)
					if cmp.Compare(a[0], b[0]) > 0 || a[0] == b[0] && a[1]+a[2] > b[1]+b[2] {
						breath = true
					}
				}
			}
			if supportWaves != 1 || gotSoloSupport != wantSoloSupport || !gotRanged || !gotMelee || !breath || len(soloKinds) < 3 {
				t.Fatal(seed, n, "profile/cadence coverage", supportWaves, gotSoloSupport, wantSoloSupport, gotRanged, gotMelee, breath, len(soloKinds))
			}
		}
	}
}

func TestMazeWaveTimingAndSpawnStability(t *testing.T) {
	for seed := int64(1); seed <= 32; seed++ {
		g, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		d, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, room := range d.Rooms {
			if len(room.Waves) == 0 {
				continue
			}
			count++
			rng := stream(g.Seed, g.Attempt, 18, "maze/waves/"+string(room.ID))
			_ = rng.Perm(len(mazePacks)) // The legacy roster permutation consumed these draws.
			var points []p.Vec2
			for y := -4; y <= 4; y += 2 {
				for x := -4; x <= 4; x += 2 {
					pos := room.Bounds.Center().Add(p.Vec2{X: float32(x), Y: float32(y)})
					if d.CanOccupy(pos, config.MazeWaveRadius()) {
						points = append(points, pos)
					}
				}
			}
			for i, wave := range room.Waves {
				expected := slices.Clone(points)
				rng.Shuffle(len(expected), func(i, j int) { expected[i], expected[j] = expected[j], expected[i] })
				interval := uint64(config.MazeMinInterval + rng.IntN(config.MazeMaxInterval-config.MazeMinInterval+1))
				pause := uint64(config.MazeMinPause + rng.IntN(config.MazeMaxPause-config.MazeMinPause+1))
				if !slices.Equal(expected, wave.Points) || interval != wave.Interval || pause != wave.Pause {
					t.Fatal(seed, room.ID, i, "changed baseline spawn/timing draws")
				}
				for party := 1; party <= p.MaxParty; party++ {
					if len(wave.ForParty(party)) != config.MazeWaveLimit(party) {
						t.Fatal(seed, room.ID, i, party, "changed party wave size")
					}
				}
			}
		}
		if count != config.MazeHordes {
			t.Fatal(seed, "changed horde count", count)
		}
	}
}
