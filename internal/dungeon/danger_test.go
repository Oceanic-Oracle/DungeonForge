package dungeon

import (
	"dungeonforge/internal/config"
	"reflect"
	"slices"
	"testing"

	"dungeonforge/internal/protocol"
)

func TestInitialDanger(t *testing.T) {
	w, a, c := Spawn{Kind: W}, Spawn{Kind: A}, Spawn{Kind: C}
	rat, skull := Spawn{Kind: protocol.BoneRat}, Spawn{Kind: protocol.ExplodingSkull}
	for _, tc := range []struct {
		name   string
		spawns []Spawn
		score  int
		band   DangerBand
	}{
		{"empty", nil, 0, ""},
		{"one", []Spawn{rat}, 1, Low},
		{"archer", []Spawn{a}, 5, Low},
		{"six", []Spawn{skull, skull}, 6, Low},
		{"seven", []Spawn{w, skull}, 7, Medium},
		{"warriors", []Spawn{w, w}, 8, Medium},
		{"fifteen", []Spawn{a, a, a}, 15, Medium},
		{"sixteen", []Spawn{w, w, w, w}, 16, High},
		{"formation", []Spawn{w, w, a}, 16, High},
		{"heavy", []Spawn{w, w, a, c}, 21, High},
		{"solo cleric", []Spawn{c}, 4, Low},
		{"once each", []Spawn{w, w, a, a, c, c}, 30, High},
		{"elite per carrier", []Spawn{{Kind: A, Elite: true}, {Kind: A, Elite: true}}, 16, High},
		{"trait only", []Spawn{{Kind: W, Trait: protocol.Commander}}, 7, Medium},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Room{Role: RoleCombat, Spawns: tc.spawns}
			got, err := r.InitialDanger()
			if err != nil || got.Score != tc.score || got.Band != tc.band || got.Horde {
				t.Fatal(got, err)
			}
			slices.Reverse(r.Spawns)
			r.Role = RoleFinal
			r.ID = "other"
			r.Name = "changed"
			again, err := r.InitialDanger()
			if err != nil || !reflect.DeepEqual(got, again) {
				t.Fatal(again, err)
			}
		})
	}
	for _, role := range []RoomRole{RoleStart, RoleRest} {
		r := Room{Role: role}
		got, err := r.InitialDanger()
		if err != nil || !reflect.DeepEqual(got, Danger{}) {
			t.Fatal(got, err)
		}
	}
	r := Room{Role: RoleCombat, Spawns: []Spawn{{Kind: W, Elite: true, Trait: protocol.BurningTrail}, a, c}}
	got, err := r.InitialDanger()
	if err != nil || got.Groups[0] != (GroupDanger{Base: 13, Pair: 2, Support: 2, Elite: 2, Trait: 3}) {
		t.Fatal(got, err)
	}
	for _, r := range []Room{
		{Role: RoleCombat, Spawns: []Spawn{{Kind: "unknown"}}},
		{Role: RoleCombat, Waves: []Wave{{Kinds: []protocol.EnemyKind{"unknown"}}}},
	} {
		if _, err := r.InitialDanger(); err == nil {
			t.Fatal("unknown enemy accepted")
		}
	}
}

func TestWaveDanger(t *testing.T) {
	wave := func(k ...protocol.EnemyKind) Wave { return Wave{Kinds: k, Points: make([]protocol.Vec2, 40)} }
	for _, tc := range []struct {
		waves  []Wave
		scores []int
		total  int
	}{
		{[]Wave{wave(waveKinds(config.HordeWaves[0])...), wave(waveKinds(config.HordeWaves[1])...), wave(waveKinds(config.HordeWaves[2])...)}, []int{4, 8, 12}, 15},
		{[]Wave{wave(A), wave(A), wave(protocol.BoneRat)}, []int{5, 5, 1}, 7},
		{[]Wave{wave(W, A, C), wave(C), wave(A)}, []int{17, 4, 5}, 20},
	} {
		r := Room{Role: RoleCombat, Waves: tc.waves}
		for range 2 {
			d, err := r.InitialDanger()
			if err != nil || !d.Horde || d.Score != tc.total || len(d.Groups) != len(tc.scores) {
				t.Fatal(d, err)
			}
			for i, g := range d.Groups {
				if g.Total() != tc.scores[i] {
					t.Fatal(d)
				}
			}
			slices.Reverse(r.Waves)
			slices.Reverse(tc.scores)
		}
	}
}
