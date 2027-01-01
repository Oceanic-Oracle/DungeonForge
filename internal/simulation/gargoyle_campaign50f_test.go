package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"math"
	"testing"
)

func TestCampaignGargoylePedestalWalkingAndArrow50F(t *testing.T) {
	gen, err := d.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWorldWithLayout(15, gen.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Scout", p.Ranger); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	room := w.Dungeon.Room("m19")
	cols := w.Dungeon.CampaignGargoyleColumns(room)
	if len(cols) != 2 {
		t.Fatal("missing paired plinth")
	}
	room.Visited = true
	room.State = d.RoomCleared
	w.Dungeon.SetRoomDoors(room, false)
	// Normal movement and arrow update, actual existing column collision. No
	// additional colliders or effects are registered for the carved sculpture.
	var seq uint32
	walk, shots := 0, 0
	for _, c := range cols {
		for i := range 8 {
			angle := float64(i) * math.Pi / 4
			axis := p.Vec2{X: float32(math.Sin(angle)), Y: float32(math.Cos(angle))}
			from := c.Position.Add(axis.Mul(2.15))
			if !w.Dungeon.CanOccupy(from, config.PlayerRadius) {
				t.Fatal("approach occupied", from)
			}
			h.Position = from
			h.RoomID = room.ID
			for range 24 {
				seq++
				if err = w.ApplyInput(1, p.Input{Sequence: seq, Move: axis.Mul(-1), Aim: axis.Mul(-1)}); err != nil {
					t.Fatal(err)
				}
				w.Step(config.FixedDelta)
			}
			gap := h.Position.Distance(c.Position)
			if gap < c.Radius+config.PlayerRadius-.002 || gap > c.Radius+config.PlayerRadius+.40 {
				t.Fatal("walk did not reach actual footprint", i, gap)
			}
			walk++
			for _, offset := range []float32{0, .3, .6, .69} {
				at := from.Add(axis.Perp().Mul(offset))
				projectile := w.spawnProjectile(p.Arrow, 1, false, at, axis.Mul(-1), 19, 15, .07, 2)
				if projectile.Height != .65 {
					t.Fatal("unexpected standard arrow height")
				}
				for range 14 {
					w.updateProjectiles(config.FixedDelta)
					if w.Projectiles[projectile.ID] == nil {
						break
					}
				}
				if w.Projectiles[projectile.ID] != nil || projectile.Position.Sub(c.Position).Dot(axis) < -.10 {
					t.Fatal("arrow crossed solid sculpture", c.Position, projectile.Position, offset)
				}
				shots++
			}
		}
	}
	t.Logf("%d actual input approaches and %d standard arrow paths from 8 directions, original collider remains opaque/private and physically blocks", walk, shots)
}
