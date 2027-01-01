package dungeon

import (
	p "dungeonforge/internal/protocol"
	"reflect"
	"testing"
)

// Rendering-only relief geometry preserves the exact collision and sight
// map. The server and reinstalled public map must select the same carvings
// and candidate seats, even if private spawn data has been changed.
func TestCampaignGargoyleGeometryOnly50F(t *testing.T) {
	var rooms, statues, seats, remains int
	for seed := int64(1); seed <= 128; seed++ {
		gen, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		d, err := gen.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		raw, hash, err := d.Public().Encode()
		if err != nil {
			t.Fatal(err)
		}
		pub, err := DecodeMap(raw)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range d.Rooms {
			cols := d.CampaignGargoyleColumns(r)
			pts := d.CampaignGargoyleSeats(r)
			publicCols := pub.CampaignGargoyleColumns(pub.Room(r.ID))
			publicPts := pub.CampaignGargoyleSeats(pub.Room(r.ID))
			if !reflect.DeepEqual(cols, publicCols) || !reflect.DeepEqual(pts, publicPts) {
				t.Fatal(seed, r.ID, cols, publicCols, pts, publicPts)
			}
			if len(cols) == 0 {
				continue
			}
			rooms++
			statues += len(cols)
			seats += len(pts)
			for _, at := range pts {
				if !d.CanOccupy(at, .72) || !pub.CanOccupy(at, .72) {
					t.Fatal(seed, r.ID, "unreachable actor", at)
				}
				if d.FindRoom(at) != r.ID || pub.FindRoom(at) != r.ID {
					t.Fatal("outside room", at)
				}
			}
			for _, pr := range cols {
				if d.CanOccupy(pr.Position, .55) || pub.CanOccupy(pr.Position, .55) || d.LineClear(pr.Position.Add(p.Vec2{X: -1.5}), pr.Position.Add(p.Vec2{X: 1.5})) {
					t.Fatal("invisible collider revision", seed, r.ID, pr)
				}
			}
			r.Spawns = []Spawn{{Kind: p.Gargoyle, Position: r.Bounds.Center()}}
			if !reflect.DeepEqual(cols, d.CampaignGargoyleColumns(r)) || !reflect.DeepEqual(pts, d.CampaignGargoyleSeats(r)) {
				t.Fatal("roster leaked into architecture", seed, r.ID)
			}
		}
		for _, p := range d.Props {
			if p.Kind == Column && !d.CampaignGargoyleColumn(p) {
				remains++
			}
		}
		r2, h2, err := d.Public().Encode()
		if err != nil || hash != h2 || !reflect.DeepEqual(raw, r2) {
			t.Fatal("public map changed", seed)
		}
	}
	if rooms < 100 || statues < 100 || seats < 20 || remains < 100 {
		t.Fatal(rooms, statues, seats, remains)
	}
	t.Logf("128 maps: %d colonnaded halls; %d carved columns, %d unchanged columns, %d free marked seats; public bytes identical; no spawn dependence", rooms, statues, remains, seats)
}
