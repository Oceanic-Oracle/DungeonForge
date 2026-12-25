package dungeon

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestTrainingLayout(t *testing.T) {
	d, err := TrainingLayout(15).NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.Public().Encode(); err != nil {
		t.Fatal(err)
	}
	if len(d.Neighbors("hub")) != 4 {
		t.Fatal("exits")
	}
	for id, kind := range map[protocol.RoomID]protocol.EnemyKind{"warrior": protocol.SkeletonWarrior, "archer": protocol.SkeletonArcher, "cleric": protocol.SkeletonCleric, "rat": protocol.BoneRat, "skull": protocol.ExplodingSkull, "king": protocol.Morgrave, "lich": protocol.Lich} {
		sp := d.Room(id).Spawns
		if len(sp) != 1 || sp[0].Kind != kind || sp[0].Elite {
			t.Fatal(id)
		}
	}
	for id, trait := range map[protocol.RoomID]protocol.Trait{"trail": protocol.BurningTrail, "thunder": protocol.ThunderMark, "command": protocol.Commander} {
		if sp := d.Room(id).Spawns[0]; !sp.Elite || sp.Trait != trait {
			t.Fatal(id)
		}
	}
	fights := 0
	for _, r := range d.Rooms {
		if r.Combat() {
			fights++
			if len(d.Neighbors(r.ID)) != 1 {
				t.Fatal(r.ID)
			}
		}
	}
	if fights != 17 || d.Room("lich").Role != RoleFinal || d.Neighbors("lich")[0].To != "spring1" {
		t.Fatal(fights)
	}
}
