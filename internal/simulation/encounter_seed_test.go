package simulation

import (
	"slices"
	"testing"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Check the normal on-entry trigger before the first AI tick (which legitimately
// reacts to player position). Include different names, classes, entity IDs,
// combat RNG histories and reverse exploration of the same selected rooms.
func TestCampaignRoomEntrySeedOrder(t *testing.T) {
	for _, seed := range []int64{1, 15, -718} {
		g, err := dungeon.GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		for ci, class := range []p.ClassID{p.Ranger, p.Cleric, p.Guardian} {
			w := layoutWorld(t, seed, g.Layout)
			id := p.EntityID(7 + ci*11)
			if err := w.AddPlayer(id, string(class), class); err != nil {
				t.Fatal(err)
			}
			hero := w.Players[id]
			rooms := slices.Clone(w.Dungeon.AllRooms())
			if ci != 0 {
				slices.Reverse(rooms)
			}
			checked := 0
			for _, r := range rooms {
				if r.Role != dungeon.RoleCombat || len(r.Waves) != 0 {
					continue
				}
				// Skip travel and previous HP grind, but activate this unvisited
				// room and instantiate its mobs using the normal game path.
				hero.RoomID, hero.Position = r.ID, r.Bounds.Center()
				for n := 0; n < ci+1; n++ {
					w.rng.Int63()
					w.newID()
				}
				w.updateRoomActivation()
				if r.State != dungeon.RoomActive {
					t.Fatal(seed, class, r.ID, "did not activate")
				}
				plan := (*dungeon.Dungeon)(&g.Layout).Room(r.ID).Spawns
				// newID is deliberately *different* across these cases, but
				// ascending allocation order is the authored spawn order.
				enemies := w.Snapshot().Enemies
				if len(enemies) != len(plan) {
					t.Fatal(seed, class, r.ID, len(enemies), len(plan))
				}
				for i, mob := range enemies {
					if mob.Kind != plan[i].Kind || mob.RoomID != r.ID || mob.Position != plan[i].Position ||
						w.Enemies[mob.ID].trait != plan[i].Trait || w.Enemies[mob.ID].Elite != plan[i].Elite {
						t.Fatal(seed, class, r.ID, "wrong initial actor", mob, plan[i])
					}
					w.Enemies[mob.ID].Dead = true
				}
				r.State = dungeon.RoomCleared
				checked++
			}
			if checked < 20 {
				t.Fatal("too few ordinary encounters exercised", checked)
			}
		}
	}
}
