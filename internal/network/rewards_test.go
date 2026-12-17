package network

import (
	"context"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"testing"
	"time"
)

func TestPrivateRewardSnapshot(t *testing.T) {
	w := simulation.NewWorld(42)
	for i, c := range []protocol.ClassID{protocol.Ranger, protocol.Cleric} {
		id := protocol.EntityID(i + 1)
		if err := w.AddPlayer(id, string(c), c); err != nil {
			t.Fatal(err)
		}
		w.Players[id].Position = w.Dungeon.Fountains[0].Position
		if err := w.ActivateFountain(id); err != nil {
			t.Fatal(err)
		}
	}
	s := w.Snapshot()
	for _, p := range s.Players {
		private := personalSnapshot(s, p.ID)
		for _, other := range private.Players {
			if (other.ID == p.ID) != (other.Offer.Token != 0) {
				t.Fatal("offer privacy")
			}
		}
		if p.Offer.Token == 0 {
			t.Fatal("original snapshot mutated")
		}
		for i, r := range p.Offer.Choices {
			if r.Skill == "" {
				continue
			}
			if err := w.ApplyAction(p.ID, protocol.Action{Kind: protocol.ActionUpgrade, Sequence: 1, Choice: i + 1, Slot: "E", OfferToken: p.Offer.Token}); err != nil {
				t.Fatal(err)
			}
			if w.Players[p.ID].Skills["E"] != r.Skill {
				t.Fatal("assignment")
			}
			break
		}
	}
	if _, err := protocol.EncodeSnapshotPackets(w.Snapshot()); err != nil {
		t.Fatal(err)
	}
}
func TestQUICFountainReconnect(t *testing.T) {
	t.Run("skill", func(t *testing.T) { checkQUICReward(t, false) })
	t.Run("dash", func(t *testing.T) { checkQUICReward(t, true) })
}
func checkQUICReward(t *testing.T, dash bool) {
	server := NewServer("127.0.0.1:0", 42)
	if err := server.Listen(); err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	// Start with a disconnected Ranger standing within reach of the fountain.
	// Pick a deterministic test seed that actually offers the desired reward.
	var world *simulation.World
	for seed := int64(1); seed <= 500 && world == nil; seed++ {
		probe := simulation.NewWorld(seed)
		if err := probe.AddPlayer(1, "Scout", protocol.Ranger); err != nil {
			t.Fatal(err)
		}
		probe.Players[1].Position = probe.Dungeon.Fountains[0].Position
		if err := probe.ActivateFountain(1); err != nil {
			t.Fatal(err)
		}
		for _, r := range probe.Players[1].Offer.Choices {
			if (dash && r.Upgrade.Rarity == "Epic") || (!dash && r.Skill == protocol.PowerShot) {
				world = simulation.NewWorld(seed)
				break
			}
		}
	}
	if world == nil {
		t.Fatal("missing test seed")
	}
	if err := world.AddPlayer(1, "Scout", protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	world.Players[1].Position = world.Dungeon.Fountains[0].Position.Add(protocol.Vec2{X: 2})
	world.RemovePlayer(1)
	server.nextLobby = 1
	server.rooms[1] = &party{id: 1, started: true, limit: 1, world: world, members: make(map[protocol.EntityID]string), roster: map[string]protocol.ClassID{"Scout": protocol.Ranger}, emptySince: time.Now()}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	go func() { _ = server.Serve(ctx) }()
	connect := func() *Client {
		for {
			lobby, err := Dial(ctx, server.Addr())
			if err != nil {
				t.Fatal(err)
			}
			_, err = lobby.Request(ctx, protocol.MessageEnter, "Scout", protocol.LobbyInfo{ID: 1}, "")
			if err != nil {
				lobby.Close()
				if err.Error() != "Lobby full" {
					t.Fatal(err)
				}
				time.Sleep(40 * time.Millisecond)
				continue
			}
			client, err := lobby.Join(ctx, "Scout", protocol.Ranger)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(client.Close)
			return client
		}
	}
	client := connect()
	send := func(a protocol.Action) {
		if err := client.SendAction(a); err != nil {
			t.Fatal(err)
		}
	}
	send(protocol.Action{Kind: protocol.ActionFountain, Sequence: 1})
	snap := waitSnapshot(t, client, func(s protocol.Snapshot) bool { return len(s.Players) == 1 && s.Players[0].Offer.Token != 0 })
	offer := snap.Players[0].Offer
	client.Close()
	client = connect()
	waitSnapshot(t, client, func(s protocol.Snapshot) bool { return len(s.Players) == 1 && s.Players[0].Offer == offer })
	var skill protocol.SkillID
	for i, reward := range offer.Choices {
		if (dash && reward.Upgrade.Rarity == "Epic") || (!dash && reward.Skill == protocol.PowerShot) {
			skill = reward.Skill
			a := protocol.Action{Kind: protocol.ActionUpgrade, OfferToken: offer.Token, Choice: i + 1, Slot: "R", Sequence: 1}
			if dash {
				a.Slot = ""
			}
			send(a)
			a.Sequence++
			send(a)
			break
		}
	}
	if dash {
		send(protocol.Action{Kind: protocol.ActionDash, Sequence: 3})
	} else {
		send(protocol.Action{Kind: protocol.ActionAbility, Slot: "R", Sequence: 3})
		send(protocol.Action{Kind: protocol.ActionSwapSkills, Slot: "R", TargetSlot: "Q", Sequence: 4})
	}
	equipped := func(s protocol.Snapshot) bool {
		if len(s.Players) != 1 {
			return false
		}
		p := s.Players[0]
		if p.Level != 2 || p.Offer.Token != 0 || !p.Used[offer.Fountain] || len(p.RewardHistory) != 1 {
			return false
		}
		if dash {
			return len(p.Skills) == 0 && p.Upgrades.Dash("Epic") && p.EmpoweredArrow && p.RewardHistory[0].Upgrade.Rarity == "Epic"
		}
		return p.Skills["Q"] == skill && p.Skills["R"] == "" && p.Cooldowns["Q"] > 0 && p.RewardHistory[0].Skill == skill
	}
	waitSnapshot(t, client, equipped)
	client.Close()
	client = connect()
	waitSnapshot(t, client, equipped)
}
