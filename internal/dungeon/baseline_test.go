package dungeon

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"

	"dungeonforge/internal/protocol"
)

func TestStandardBaseline(t *testing.T) {
	d := Standard()
	if len(d.Rooms) != 14 || len(d.Corridors) != 13 || len(d.Doors) != 14 || len(d.Fountains) != 7 {
		t.Fatal("standard map counts changed")
	}
	// encoding/json sorts string map keys. Include nested state and every collider.
	// Project roles back onto the exact pre-transition schema.
	type oldRoom struct {
		Visited bool
		ID      protocol.RoomID
		Name    string
		Bounds  Rect
		State   string
		Final   bool
		Spawns  []Spawn
		DoorIDs []string
	}
	var rooms []oldRoom
	for _, r := range d.Rooms {
		rooms = append(rooms, oldRoom{r.Visited, r.ID, r.Name, r.Bounds, r.State, r.Role == RoleFinal, r.Spawns, r.DoorIDs})
	}
	data, err := json.Marshal(struct {
		Props     []Prop
		Rooms     []oldRoom
		Corridors []Rect
		Doors     map[string]*Door
		Fountains []Fountain
		Start     protocol.Vec2
	}{d.Props, rooms, d.Corridors, d.Doors, d.Fountains, d.Start})
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != "873d80560403f04e98f7ae1c05dddb56423269c0f41ed4ba125c5f38d1708d42" {
		t.Fatalf("standard map changed: %s", got)
	}
}
