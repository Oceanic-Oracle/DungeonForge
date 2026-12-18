package dungeon

import (
	"strings"
	"testing"
)

func TestInvalidRoute(t *testing.T) {
	for name, change := range map[string]func(*Layout){
		"duplicate room":     func(l *Layout) { l.Rooms[2].ID = l.Rooms[0].ID },
		"duplicate door":     func(l *Layout) { l.Rooms[1].DoorIDs[1] = l.Rooms[1].DoorIDs[0] },
		"duplicate fountain": func(l *Layout) { l.Fountains[1].ID = l.Fountains[0].ID },
		"missing room":       func(l *Layout) { l.Transitions[1].To = "unknown" },
		"missing door":       func(l *Layout) { l.Transitions[0].Entry = "unknown" },
		"wrong endpoint":     func(l *Layout) { l.Transitions[0].Entry = "warrior_out" },
		"missing corridor":   func(l *Layout) { l.Transitions[0].Corridor = -1 },
		"unreachable":        func(l *Layout) { l.Transitions[1].To = l.Transitions[0].From },
		"nil room":           func(l *Layout) { l.Rooms[0] = nil },
		"nil door":           func(l *Layout) { l.Doors["start_out"] = nil },
		"duplicate final":    func(l *Layout) { l.Rooms[1].Role = RoleFinal },
	} {
		t.Run(name, func(t *testing.T) {
			l := StandardLayout()
			change(&l)
			if d, err := l.NewDungeon(); d != nil || err == nil || err.Error() == "" || (name == "unreachable" && !strings.Contains(err.Error(), name)) {
				t.Fatalf("expected rejection, got %v", err)
			}
		})
	}
}
