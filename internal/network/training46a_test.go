package network

import (
	"testing"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Exercise the actual on-wire training entry point, including all 48 owned
// upgrades in a maxed class snapshot (40 active + 4 basic + 4 dash).
func Test46ATrainingExpandedCatalogQUIC(t *testing.T) {
	s, ctx, _, _ := mazeClockWithSeedPolicy(t, true)
	dial := func() *Lobby {
		t.Helper()
		l, e := Dial(ctx, s.Addr())
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(l.Close)
		return l
	}
	l := dial()
	info, e := l.Request(ctx, p.MessageCreate, "tester", p.LobbyInfo{Limit: 1, HasSeed: true, Seed: p.TrainingSeed}, p.Guardian)
	if e != nil {
		t.Fatal(e)
	}
	c, e := l.Join(ctx, "tester", p.Guardian)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(c.Close)
	var seq uint32
	var epoch uint64
	send := func(a p.Action) {
		t.Helper()
		seq++
		a.Sequence = seq
		a.Epoch = epoch
		if e := c.SendAction(a); e != nil {
			t.Fatal(e)
		}
	}
	send(p.Action{Kind: p.ActionStart})
	read := func(class p.ClassID, pred func(p.PlayerState) bool) p.PlayerState {
		t.Helper()
		var local p.PlayerState
		waitSnapshot(t, c, func(s p.Snapshot) bool {
			if s.WaitingHost != 0 || s.Training.Epoch == 0 {
				return false
			}
			for _, h := range s.Players {
				if h.ID == c.PlayerID() && h.Class == class && pred(h) {
					epoch = s.Training.Epoch
					local = h
					return true
				}
			}
			return false
		})
		return local
	}
	read(p.Guardian, func(p.PlayerState) bool { return true })
	for _, cl := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		if cl != p.Guardian {
			send(p.Action{Kind: p.ActionTraining, Command: "class", Class: cl})
			read(cl, func(h p.PlayerState) bool { return len(h.Upgrades) == 0 && len(h.Skills) == 0 })
		}
		ids := config.UpgradeableSkills[cl]
		// All six new items are selectable, including the last off-screen row.
		for _, id := range ids[4:] {
			send(p.Action{Kind: p.ActionTraining, Command: "bind", Slot: p.SlotQ, Upgrade: p.Upgrade{Ability: id}})
			read(cl, func(h p.PlayerState) bool { return h.Skills[p.SlotQ] == id })
		}
		// Foreign class rejects must not mutate bindings; the following valid
		// ordered command is a processing barrier, not a check against stale data.
		alien := p.ShieldBash
		if cl == p.Guardian {
			alien = p.HareTurn
		}
		send(p.Action{Kind: p.ActionTraining, Command: "bind", Slot: p.SlotQ, Upgrade: p.Upgrade{Ability: alien}})
		send(p.Action{Kind: p.ActionTraining, Command: "toggle", Upgrade: p.Upgrade{Ability: alien, Rarity: "Legendary"}})
		last := ids[len(ids)-1]
		send(p.Action{Kind: p.ActionTraining, Command: "bind", Slot: p.SlotE, Upgrade: p.Upgrade{Ability: ids[4]}})
		after := read(cl, func(h p.PlayerState) bool { return h.Skills[p.SlotE] == ids[4] })
		if after.Skills[p.SlotQ] != last || len(after.Upgrades) != 0 {
			t.Fatal("cross-class command changed state", cl, after.Skills, after.Upgrades)
		}
		send(p.Action{Kind: p.ActionTraining, Command: "max"})
		h := read(cl, func(h p.PlayerState) bool { return len(h.Upgrades) > 0 })
		if h.Skills[p.SlotQ] != last || len(h.Upgrades) != 48 || h.Upgrades[p.Upgrade{Ability: alien, Rarity: "Legendary"}] {
			t.Fatal(cl, h.Skills, len(h.Upgrades))
		}
		for _, id := range append([]p.SkillID{p.BasicAttack, p.Dash}, ids...) {
			for _, rar := range config.UpgradeRarities {
				if !h.Upgrades[p.Upgrade{Ability: id, Rarity: rar}] {
					t.Fatal(cl, id, rar)
				}
			}
		}
	}
	run := c.Run.RunID
	c.Close()
	l = dial()
	join := p.LobbyInfo{ID: info.Lobby.ID}
	for i := 0; i < 60; i++ {
		_, e = l.Request(ctx, p.MessageEnter, "tester", join, "")
		if e == nil {
			break
		}
		time.Sleep(time.Second / 30)
	}
	if e != nil {
		t.Fatal(e)
	}
	// Training keeps the original join class in the roster, independently of
	// the class selected later on the polygon.
	c, e = l.Join(ctx, "tester", p.Guardian)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(c.Close)
	if c.Run.RunID != run {
		t.Fatal("different run")
	}
	last := config.UpgradeableSkills[p.Cleric][9]
	read(p.Cleric, func(h p.PlayerState) bool { return h.Skills[p.SlotQ] == last && len(h.Upgrades) == 48 })
}

// Observe simultaneous casts through every peer's normal private QUIC
// snapshot, not an FX test rig. Only the starting loadouts are fixtures: the
// fountain tests separately cover authoritative acquisition and claiming.
func Test46APartyCastsReachEveryPeerQUIC(t *testing.T) {
	classes := []p.ClassID{p.Guardian, p.Ranger, p.Cleric}
	ids := []p.SkillID{p.LastBastion, p.FletchingWind, p.PilgrimOil}
	for _, size := range []int{1, 2, 3} {
		t.Run(string(rune('0'+size)), func(t *testing.T) {
			_, _, join, pause := mazeClock(t)
			var clients []*Client
			for i := 0; i < size; i++ {
				clients = append(clients, join(classes[i]))
			}
			host := clients[0]
			send := func(c *Client, a p.Action) {
				t.Helper()
				if err := c.SendAction(a); err != nil {
					t.Fatal(err)
				}
			}
			send(host, p.Action{Kind: p.ActionStart, Sequence: 1})
			waitSnapshot(t, host, func(s p.Snapshot) bool { return s.WaitingHost == 0 && len(s.Players) == size })
			finishOpeningQUIC(t, clients...)
			pause(host, func(room *party) {
				for i, c := range clients {
					h := room.world.Players[c.PlayerID()]
					h.Skills[p.SlotQ] = ids[i]
				}
			})
			for _, c := range clients {
				send(c, p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, Sequence: 2})
				send(c, p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, Sequence: 3})
			}
			for _, viewer := range clients {
				waitSnapshot(t, viewer, func(s p.Snapshot) bool {
					if len(s.Players) != size {
						return false
					}
					for i, c := range clients {
						var cooling bool
						for _, h := range s.Players {
							if h.ID == c.PlayerID() && h.Cooldowns[p.SlotQ] > 0 {
								cooling = true
							}
						}
						unique := 0
						for _, ar := range s.Areas {
							if ar.Skill == ids[i] && ar.Owner == c.PlayerID() && ar.CastTick > 0 {
								unique++
							}
						}
						if !cooling || unique != 1 {
							return false
						}
					}
					return true
				})
			}
		})
	}
}
