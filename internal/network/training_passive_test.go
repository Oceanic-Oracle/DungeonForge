package network

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestTrainingPassiveQUIC(t *testing.T) {
	server := NewServer("127.0.0.1:0", p.TrainingSeed)
	server.UseMaze(false)
	_, ctx, _, pause := partyTestClock(t, server, false)
	client, err := Connect(ctx, server.Addr(), "Hero", p.Ranger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	if client.Run.Mode != "training" || client.Map.Room("altar") == nil || client.Map.Room("altar").Role != dungeon.RoleAltar || client.Map.Neighbors("altar")[0].To != "spring2" {
		t.Fatal("training map")
	}
	var seq uint32
	send := func(a p.Action) {
		t.Helper()
		seq++
		a.Sequence = seq
		if err := client.SendAction(a); err != nil {
			t.Fatal(err)
		}
	}
	read := func(epoch uint64, current p.Passive, offer bool) p.Awakening {
		t.Helper()
		s := waitSnapshot(t, client, func(s p.Snapshot) bool {
			if s.WaitingHost != 0 || s.Training.Epoch != epoch || len(s.Players) != 1 {
				return false
			}
			a := s.Players[0].Awakening
			if a == nil {
				return current.ID == "" && !offer
			}
			return a.Current == current && (a.Offer.Room == "altar") == offer
		})
		if a := s.Players[0].Awakening; a != nil {
			return *a
		}
		return p.Awakening{}
	}
	visit := func() {
		pause(client, func(l *party) {
			w := l.world
			w.Players[client.PlayerID()].Position = w.Dungeon.Room("altar").Bounds.Center()
		})
	}
	send(p.Action{Kind: p.ActionStart})
	read(1, p.Passive{}, false)
	v := p.Passive{ID: config.Rhythm, Level: 2}
	send(p.Action{Kind: p.ActionTraining, Command: "passive", Epoch: 1, Passive: v})
	if a := read(1, v, false); a.Charges != 0 || a.ChargeLimit != config.RhythmPeriod {
		t.Fatal("missing initial rhythm counter over QUIC", a)
	}
	visit()
	a := read(1, v, true)
	if a.Options[0].ID != v.ID || a.Options[0].Level != 3 {
		t.Fatal(a)
	}
	choice := a.Offer
	choice.ID = v.ID
	request := p.Action{Kind: p.ActionAwaken, Awakening: choice, Epoch: 1}
	send(request)
	send(request)
	v.Level = 3
	read(1, v, false)
	send(p.Action{Kind: p.ActionTraining, Command: "center", Epoch: 1})
	read(2, v, false)
	send(p.Action{Kind: p.ActionTraining, Command: "unpassive", Epoch: 1})
	visit()
	b := read(2, v, true)
	if b.Offer.Revision == a.Offer.Revision {
		t.Fatal("old offer")
	}
	for _, opt := range b.Options {
		if opt.ID == v.ID || opt.Level != 3 {
			t.Fatal(b)
		}
	}
	send(p.Action{Kind: p.ActionTraining, Command: "center", Epoch: 2})
	read(3, v, false)
	send(p.Action{Kind: p.ActionTraining, Command: "unpassive", Epoch: 3})
	read(3, p.Passive{}, false)
}
