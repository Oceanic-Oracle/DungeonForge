package simulation

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestReconnectPreservesFountainAndPendingUpgrade(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	name := p.Name
	p.Position = w.Dungeon.Fountains[0].Position
	if err := w.ActivateFountain(p.ID); err != nil {
		t.Fatal(err)
	}
	w.RemovePlayer(p.ID)
	if err := w.AddPlayer(2, name, protocol.Cleric); err != nil {
		t.Fatal(err)
	}
	restored := w.Players[2]
	if !restored.FountainUsed || restored.Level != 2 || !restored.PendingUpgrade {
		t.Fatalf("progress lost: %+v", restored)
	}
	if err := w.ChooseUpgrade(2, 3); err != nil {
		t.Fatal(err)
	}
	if err := w.ActivateFountain(2); err == nil {
		t.Fatal("reconnect granted fountain twice")
	}
}
