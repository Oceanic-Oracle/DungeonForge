package dungeon

import (
	"reflect"
	"slices"
	"testing"

	"dungeonforge/internal/protocol"
)

// Check the resulting campaign (not just the table), including retry/altar
// selection and optional combat leaves. Only early heavy groups get a cap.
func TestCampaignSpearPatrols(t *testing.T) {
	var solo, mixed, pairs, ordinary, retries, fallbacks int
	for seed := int64(1); seed <= 128; seed++ {
		g, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(seed, err)
		}
		retries += g.Attempt
		if g.Fallback {
			fallbacks++
		}
		legacy := mazeBase(seed, g.Attempt, seed)
		legacy.addAltars(seed, g.Attempt)
		d := (*Dungeon)(&legacy)
		depths := g.Layout.encounterDepths()
		for _, room := range g.Layout.Rooms {
			if room.Role != RoleCombat || len(room.Waves) > 0 {
				continue
			}
			ordinary++
			old := d.Room(room.ID)
			newCost, err := room.InitialDanger()
			if err != nil {
				t.Fatal(err)
			}
			oldCost, err := old.InitialDanger()
			want := oldCost.Score
			if room.ID != "m01" && depths[room.ID] <= 2 && want >= 16 && !slices.ContainsFunc(old.Spawns, func(s Spawn) bool { return s.Trait != "" }) {
				want = 16 + 2*btoi(old.Spawns[0].Elite)
			}
			if err != nil || want != newCost.Score {
				t.Fatalf("seed %d room %s: want %d, got %v, err %v", seed, room.ID, want, newCost, err)
			}
			count := 0
			for _, s := range room.Spawns {
				if s.Kind == spear {
					count++
				}
			}
			switch {
			case count == 0:
			case count == 1 && len(room.Spawns) == 1:
				solo++
			case count == 1 && len(room.Spawns) > 1:
				mixed++
			case count == 2 && len(room.Spawns) == 2:
				pairs++
			default:
				t.Fatal(seed, room.ID, "unexpected spear formation", room.Spawns)
			}
		}
	}
	t.Logf("%d ordinary fights, 128 seeds: solo spear %d, mixed with one spear %d, two spears %d. Retries %d, fallbacks %d", ordinary, solo, mixed, pairs, retries, fallbacks)
	if solo < 10 || mixed <= pairs || pairs < 10 || fallbacks != 0 {
		t.Fatal("missing or degenerate patrol mix")
	}
}

func TestPatrolsUseRoomLocalSeed(t *testing.T) {
	a, b := mazeBase(19, 0, 19), mazeBase(19, 0, 19)
	// Reorder the independent post-opening branches. An order-based RNG
	// would create different groups in already-known room IDs.
	slices.Reverse(b.Rooms[6:])
	a.placeSpearPatrols(19, 0)
	b.placeSpearPatrols(19, 0)
	for _, room := range a.Rooms {
		if !reflect.DeepEqual(room.Spawns, (*Dungeon)(&b).Room(room.ID).Spawns) {
			t.Fatal("patrol depended on iteration order", room.ID)
		}
	}
	// The validator allows the new solo scout only, not arbitrary solo
	// reductions of the existing curated encounters.
	g, err := GenerateMaze(19)
	if err != nil {
		t.Fatal(err)
	}
	for _, room := range g.Layout.Rooms {
		if room.Role == RoleCombat && len(room.Waves) == 0 {
			room.Spawns = []Spawn{{Kind: protocol.Spirit, Position: room.Bounds.Center()}}
			break
		}
	}
	if _, err := CheckMaze(g.Layout); err == nil {
		t.Fatal("accepted lone spirit as a scout")
	}
}
