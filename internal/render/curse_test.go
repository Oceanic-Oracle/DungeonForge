package render

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestDealCloses(t *testing.T) {
	p := protocol.PlayerState{RoomID: "second", Deal: protocol.Deal{Token: 5}}
	s := protocol.Snapshot{Curse: protocol.Curse{Room: p.RoomID, Open: true}}
	if !DealOpen(s, p, 5) || DealOpen(s, p, 6) {
		t.Fatal("token")
	}
	p.Position.X = 10
	if DealOpen(s, p, 5) {
		t.Fatal("left fountain")
	}
	p.Position.X = 0
	s.Curse = protocol.Curse{}
	if DealOpen(s, p, 5) {
		t.Fatal("combat started")
	}
}

func TestDealModalPriority(t *testing.T) {
	p := protocol.PlayerState{RoomID: "a", Deal: protocol.Deal{Token: 44}}
	s := protocol.Snapshot{Curse: protocol.Curse{Room: p.RoomID, Open: true}}
	if !DealOpen(s, p, 44) || DealOpen(s, p, 0) || !DealOpen(s, p, 44) {
		t.Fatal("leave and reopen")
	}
	p.Relics = &protocol.Relics{OfferToken: 77}
	if DealOpen(s, p, 44) || NearCurse(s, p) {
		t.Fatal("chest has priority")
	}
	p.Relics = nil
	p.Deal.Token = 45
	if DealOpen(s, p, 44) {
		t.Fatal("stale confirmation")
	}
}
