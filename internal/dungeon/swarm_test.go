package dungeon

import (
	"dungeonforge/internal/protocol"
	"reflect"
	"testing"
)

func TestPrivateSwarmLayout(t *testing.T) {
	before := StandardLayout()
	l, err := SwarmLayout()
	if err != nil {
		t.Fatal(err)
	}
	d, err := l.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Public(), Standard().Public()) || !reflect.DeepEqual(before, StandardLayout()) {
		t.Fatal("changed public map or Standard")
	}
	spawns := l.Rooms[1].Spawns
	if len(spawns) != 5 || spawns[4].Kind != protocol.ExplodingSkull {
		t.Fatal(spawns)
	}
	for _, s := range spawns[:4] {
		if s.Kind != protocol.BoneRat {
			t.Fatal(s)
		}
	}
	l.Rooms[1].Spawns = before.Rooms[1].Spawns
	if !reflect.DeepEqual(l, before) {
		t.Fatal("changed another room")
	}
}
