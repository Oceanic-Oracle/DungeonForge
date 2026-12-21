package network

import (
	"context"
	p "dungeonforge/internal/protocol"
	"reflect"
	"testing"
	"time"
)

func TestPartyLightPulsesQUIC(t *testing.T) {
	server := NewServer("127.0.0.1:0", 42)
	room, err := server.prepareParty()
	if err != nil {
		t.Fatal(err)
	}
	if err = room.world.AddPlayer(70, "cleric", p.Cleric); err != nil {
		t.Fatal(err)
	}
	h := room.world.Players[70]
	h.Skills[p.SlotQ], h.Skills[p.SlotE] = p.Wave, p.Sanctuary
	h.Upgrades[p.Upgrade{Ability: p.Sanctuary, Rarity: "Legendary"}] = true
	room.world.RemovePlayer(70)
	room.id, room.limit, room.emptySince = 1, 3, time.Now()
	server.rooms[1] = room
	if err = server.Listen(); err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	go server.Serve(ctx)
	var clients []*Client
	for _, class := range []p.ClassID{p.Cleric, p.Ranger, p.Guardian} {
		c, err := Connect(ctx, server.Addr(), string(class), class)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		clients = append(clients, c)
	}
	send := func(a p.Action) {
		if err := clients[0].SendAction(a); err != nil {
			t.Fatal(err)
		}
	}
	send(p.Action{Kind: p.ActionStart, Sequence: 1})
	waitSnapshot(t, clients[0], func(s p.Snapshot) bool { return len(s.Players) == 3 && s.WaitingHost == 0 })
	send(p.Action{Kind: p.ActionAbility, Sequence: 2, Slot: p.SlotQ})
	send(p.Action{Kind: p.ActionAbility, Sequence: 3, Slot: p.SlotE})
	var first []p.LightPulse
	for _, c := range clients {
		s := waitSnapshot(t, c, func(s p.Snapshot) bool { return len(s.LightPulses) == 2 })
		if first == nil {
			first = s.LightPulses
		}
		if !reflect.DeepEqual(s.LightPulses, first) || first[0].Skill != p.Wave || first[0].Owner != clients[0].PlayerID() || !first[1].Grant || len(first[1].Allies) != 3 {
			t.Fatal(s.LightPulses)
		}
	}
}
