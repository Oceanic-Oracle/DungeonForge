package network

import (
	"context"
	p "dungeonforge/internal/protocol"
	"reflect"
	"testing"
	"time"
)

func TestSkillTimelineQUIC(t *testing.T) {
	server := NewServer("127.0.0.1:0", 42)
	room, err := server.prepareParty()
	if err != nil {
		t.Fatal(err)
	}
	for i, class := range []p.ClassID{p.Guardian, p.Ranger} {
		id := p.EntityID(70 + i)
		if err := room.world.AddPlayer(id, string(class), class); err != nil {
			t.Fatal(err)
		}
		hero := room.world.Players[id]
		hero.Skills[p.SlotE] = []p.SkillID{p.Avatar, p.Rain}[i]
		hero.Skills[p.SlotQ] = []p.SkillID{p.Cleave, p.PowerShot}[i]
		hero.Upgrades[p.Upgrade{Ability: p.Rain, Rarity: "Legendary"}] = true
		room.world.RemovePlayer(id)
	}
	room.id, room.limit, room.emptySince = 1, 3, time.Now()
	server.rooms[1] = room
	if err = server.Listen(); err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	go server.Serve(ctx)
	join := func(c p.ClassID) *Client {
		cl, err := Connect(ctx, server.Addr(), string(c), c)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(cl.Close)
		return cl
	}
	g, r := join(p.Guardian), join(p.Ranger)
	send := func(c *Client, a p.Action) {
		if err := c.SendAction(a); err != nil {
			t.Fatal(err)
		}
	}
	send(g, p.Action{Kind: p.ActionStart, Sequence: 1})
	waitSnapshot(t, g, func(s p.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	for _, cl := range []*Client{g, r} {
		send(cl, p.Action{Kind: p.ActionAbility, Sequence: 2, Slot: p.SlotE})
	}
	send(g, p.Action{Kind: p.ActionAbility, Sequence: 3, Slot: p.SlotQ})
	active := func(s p.Snapshot) bool {
		for _, hero := range s.Players {
			if hero.Class == p.Guardian && hero.AvatarUntil > float32(s.Tick)/30 {
				return true
			}
		}
		return false
	}
	both := func(s p.Snapshot) bool { return active(s) && len(s.Areas) == 2 }
	a, b := waitSnapshot(t, g, both), waitSnapshot(t, r, both)
	if !reflect.DeepEqual(a.Areas, b.Areas) {
		t.Fatal(a.Areas, b.Areas)
	}
	var rain p.Area
	for _, v := range a.Areas {
		if v.Skill == p.Rain {
			rain = v
		}
	}
	if rain.Owner != r.PlayerID() || rain.VolleyCount != 8 || !rain.StrongFinal {
		t.Fatal(rain)
	}
	for _, class := range []p.ClassID{p.Ranger, p.Guardian} {
		old, other := r, g
		if class == p.Guardian {
			old, other = g, r
		}
		old.Close()
		waitSnapshot(t, other, func(s p.Snapshot) bool { return len(s.Players) == 1 })
		back := join(class)
		if class == p.Ranger {
			r = back
		} else {
			g = back
		}
		waitSnapshot(t, back, func(s p.Snapshot) bool {
			if active(s) {
				for _, v := range s.Areas {
					if v.Skill == p.Rain && v.Owner == r.PlayerID() && v.CastTick == rain.CastTick && v.Until == rain.Until {
						return true
					}
				}
			}
			return false
		})
	}
}
