package dungeon

import (
	"math"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestCampaignBossArenaArchitectureAndClearPaths47a(t *testing.T) {
	for _, seed := range []int64{1, 15, 42, 99, 121, 201, 999, 7201} {
		g, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(seed, err)
		}
		d, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		view, err := d.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, room := range d.Rooms {
			kind := BossArenaTheme(room)
			if kind == "" {
				continue
			}
			count++
			if room.Bounds.Max.Sub(room.Bounds.Min) != (p.Vec2{X: 24, Y: 24}) {
				t.Fatal(seed, "wrong boss arena dimensions", room.Bounds)
			}
			c := room.Bounds.Center()
			want := SoulObelisk
			if kind == p.Morgrave {
				want = KnightMemorial
			}
			themed := 0
			for _, prop := range d.Props {
				if room.Bounds.Contains(prop.Position) && prop.Kind == want {
					themed++
					if prop.Position.Distance(c) < 12 {
						t.Fatal(seed, "theme prop obstructed fighting floor", prop)
					}
				}
			}
			if themed != 4 {
				t.Fatal(seed, "wrong thematic architecture count", kind, themed)
			}
			// The complete central fighting floor, boss-sized actors and
			// the full Reap reach must remain clear of decorative collision.
			for x := -8; x <= 8; x++ {
				for y := -8; y <= 8; y++ {
					q := c.Add(p.Vec2{X: float32(x), Y: float32(y)})
					if !d.CanOccupy(q, max(config.LichGraspRadius, config.Monsters[kind].Radius)) {
						t.Fatal(seed, "blocked central floor", kind, q)
					}
				}
			}
			for i := 0; i < 32; i++ {
				angle := float64(i) * 2 * math.Pi / 32
				dir := p.Vec2{X: float32(math.Cos(angle)), Y: float32(math.Sin(angle))}
				if got := d.GroundReach(room.ID, c, dir, config.LichReapRadius); got < config.LichReapRadius-.01 {
					t.Fatal(seed, "decor blocked central attack path", kind, got)
				}
			}
			for _, edge := range d.Neighbors(room.ID) {
				gate := d.Doors[edge.Exit]
				if view.DoorTheme(edge.Exit) != kind || view.DoorTheme(edge.Entry) != "" {
					t.Fatal(seed, "wrong themed threshold")
				}
				for _, offset := range []float32{-1.2, 0, 1.2} {
					q := gate.Position.Add(gate.Inward.Mul(1.7)).Add(gate.Inward.Perp().Mul(offset))
					if !d.CanOccupy(q, config.PlayerRadius) || d.Move(q, c.Sub(q), config.PlayerRadius).Distance(c) > .02 {
						t.Fatal(seed, "unsafe boss approach", kind, q)
					}
				}
			}
			if view.Room(room.ID).Role == RoleFinal || view.Room(room.ID).Role == RoleMiniboss {
				t.Fatal("undiscovered boss role leaked")
			}
		}
		if count != 2 {
			t.Fatal(seed, "missing distinct two arenas", count)
		}
	}
	training, err := TrainingLayout(15).NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	training.SetCampaignBossLocks()
	for _, id := range []p.RoomID{"king", "lich"} {
		room := training.Room(id)
		if !training.CampaignBossReady(room) {
			t.Fatal("training boss artificially gated", id)
		}
		for _, gate := range training.RoomDoors(room) {
			if gate.BossSealed() {
				t.Fatal("training gate sealed", id)
			}
		}
	}
}
