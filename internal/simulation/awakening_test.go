package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestAwakeningOrders(t *testing.T) {
	old := config.Passives
	defer func() { config.Passives = old }()
	g, err := d.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	rooms := []p.RoomID{"altar1", "altar2", "altar3"}
	for _, i := range []int{0, 1, 2} {
		for _, j := range []int{0, 1, 2} {
			if i == j {
				continue
			}
			for _, swap := range []bool{false, true} {
				w := layoutWorld(t, 15, g.Layout)
				if err := w.AddPlayer(1, "Mira", p.Ranger); err != nil {
					t.Fatal(err)
				}
				h := w.Players[1]
				w.EnableCurse(true)
				w.curse.Open = true // A distant fountain is not a conflicting modal.
				visit := func(id p.RoomID) *p.Awakening {
					clearedAltarGuardFixture(t, w, w.Dungeon.Room(id))
					h.RoomID = id
					h.Position = w.Dungeon.Room(id).Bounds.Center()
					return w.awakeningFor(h)
				}
				config.Passives = nil
				if visit(rooms[i]) != nil || w.awaken(h, p.AwakeningChoice{}) == nil {
					t.Fatal("empty catalog")
				}
				config.Passives = map[p.ClassID][]p.PassiveID{p.Ranger: {"alpha", "beta", "gamma", "delta"}}
				var seq uint32
				apply := func(c p.AwakeningChoice) error {
					seq++
					return w.ApplyAction(1, p.Action{Kind: p.ActionAwaken, Awakening: c, Sequence: seq})
				}
				for n, k := range []int{i, j, 3 - i - j} {
					a := visit(rooms[k])
					if a == nil || a.Offer.Revision != n || a.Options[0].ID == a.Options[1].ID || a.Options[1].ID == a.Options[2].ID || a.Options[0].ID == a.Options[2].ID {
						t.Fatal(a)
					}
					c := a.Offer
					option := a.Options[0]
					if swap && n == 2 {
						option = a.Options[1]
					}
					c.ID = option.ID
					h.Position.X += 3
					if apply(c) == nil || *visit(rooms[k]) != *a {
						t.Fatal("distance or reroll")
					}
					for _, change := range []func(*p.AwakeningChoice){func(v *p.AwakeningChoice) { v.Hero++ }, func(v *p.AwakeningChoice) { v.Class = p.Cleric }, func(v *p.AwakeningChoice) { v.ID = "invalid" }, func(v *p.AwakeningChoice) { v.Revision++ }, func(v *p.AwakeningChoice) { v.Room = "" }} {
						bad := c
						change(&bad)
						if apply(bad) == nil {
							t.Fatal(bad)
						}
					}
					h.Dead = true
					if apply(c) == nil {
						t.Fatal("dead")
					}
					h.Dead = false
					h.Offer.Token = 1
					if apply(c) == nil {
						t.Fatal("conflict")
					}
					h.Offer.Token = 0
					room := w.Dungeon.Room("m01")
					room.State = d.RoomActive
					if apply(c) == nil {
						t.Fatal("fight")
					}
					room.State = d.RoomCleared
					resources, checkpoint := h.Resources, w.Checkpoint
					prev := a.Current
					if apply(c) != nil || apply(c) == nil || resources != h.Resources || checkpoint != w.Checkpoint || h.awakening.Current != option {
						t.Fatal("claim", a)
					}
					if swap && n == 2 {
						if option.Level != n+1 || option.ID == prev.ID {
							t.Fatal(option)
						}
					} else if option.Level != n+1 || n > 0 && option.ID != prev.ID {
						t.Fatal(option)
					}
				}
			}
		}
	}
}
