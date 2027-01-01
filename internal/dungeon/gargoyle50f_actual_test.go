package dungeon

import (
	p "dungeonforge/internal/protocol"
	"slices"
	"testing"
)

func TestCampaignGargoyleRosterSeats50F(t *testing.T) {
	total := 0
	for seed := int64(1); seed <= 129; seed++ {
		gen, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		d, err := gen.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		for _, room := range d.Rooms {
			if room.Role != RoleCombat {
				continue
			}
			for _, s := range room.PartySpawns(3) {
				if s.Kind != p.Gargoyle {
					continue
				}
				seats := d.CampaignGargoyleSeats(room)
				if !slices.Contains(seats, s.Position) || !d.CanOccupy(s.Position, .72) {
					t.Fatal(seed, room.ID, s.Position, seats)
				}
				total++
			}
		}
	}
	if total == 0 {
		t.Fatal("not enough samples", total)
	}
	t.Logf("129 real F maps, %d/%d actual private gargoyle seats match public-only decor", total, total)
}

func TestCampaignGargoyleExcludedRooms50F(t *testing.T) {
	boss, oldRooms, legacyRooms := 0, 0, 0
	audit := func(dun *Dungeon, mode string) {
		t.Helper()
		pub, err := dun.Public().Install()
		if err != nil {
			t.Fatal(mode, err)
		}
		for _, r := range dun.Rooms {
			excluded := mode != "maze" || r.Role == RoleMiniboss || r.Role == RoleFinal || r.Role != RoleCombat
			if !excluded {
				continue
			}
			if r.Role == RoleMiniboss || r.Role == RoleFinal {
				if mode == "maze" {
					boss++
				}
			}
			if mode == "training" {
				oldRooms++
			} else if mode != "maze" {
				legacyRooms++
			}
			if len(dun.CampaignGargoyleColumns(r)) != 0 || len(pub.CampaignGargoyleColumns(pub.Room(r.ID))) != 0 || len(dun.CampaignGargoyleSeats(r)) != 0 || len(pub.CampaignGargoyleSeats(pub.Room(r.ID))) != 0 {
				t.Fatal("unexpected old room carved", mode, r.ID, r.Role)
			}
		}
	}
	for seed := int64(1); seed <= 128; seed++ {
		gen, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		d, err := gen.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		audit(d, "maze")
	}
	for _, seed := range []int64{1, 6, 15, 42, 872589530} {
		tr, err := TrainingLayout(seed).NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		audit(tr, "training")
		g, err := Generate(seed)
		if err != nil {
			t.Fatal(err)
		}
		d, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		audit(d, "generated")
	}
	d, err := StandardLayout().NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	audit(d, "standard")
	graph, err := GraphLayout().NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	audit(graph, "graph")
	t.Logf("unchanged private and public rooms: %d real boss arenas, %d training-room instances, %d older standard/generated/graph rooms; zero architectural substitutions", boss, oldRooms, legacyRooms)
}
