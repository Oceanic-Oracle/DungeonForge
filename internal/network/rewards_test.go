package network

import (
	"context"
	"testing"
	"time"

	"dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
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
	t.Run("cleric", func(t *testing.T) { checkQUICReward(t, protocol.Wave) })
	t.Run("ranger", func(t *testing.T) { checkQUICReward(t, protocol.Snare) })
	t.Run("guardian", func(t *testing.T) { checkQUICReward(t, protocol.Aegis) })
	t.Run("skill", func(t *testing.T) { checkQUICReward(t, "") })
	t.Run("basic", func(t *testing.T) { checkQUICReward(t, protocol.BasicAttack) })
	t.Run("dash", func(t *testing.T) { checkQUICReward(t, protocol.Dash) })
}
func checkQUICReward(t *testing.T, ability protocol.SkillID) {
	class := protocol.Ranger
	if ability == protocol.Aegis {
		class = protocol.Guardian
	} else if ability == protocol.Wave {
		class = protocol.Cleric
	}
	checkQUICRewardForSkill(t, class, protocol.PowerShot, ability)
}

// Cast each granted skill through the ordinary campaign flow with no client
// authority over the selected reward or its cooldown. Test both a new skill
// and an equipped skill's upgrade through pending/claimed reconnects.
func Test46ANewFountainRewardsQUIC(t *testing.T) {
	for _, tc := range []struct {
		class protocol.ClassID
		id    protocol.SkillID
	}{
		{protocol.Guardian, protocol.ShieldBash}, {protocol.Ranger, protocol.HareTurn}, {protocol.Cleric, protocol.CenserSweep},
	} {
		t.Run(string(tc.class)+"/new", func(t *testing.T) { checkQUICRewardForSkill(t, tc.class, tc.id, "") })
		t.Run(string(tc.class)+"/upgrade", func(t *testing.T) { checkQUICRewardForSkill(t, tc.class, tc.id, tc.id) })
	}
}

func checkQUICRewardForSkill(t *testing.T, class protocol.ClassID, wantedSkill, ability protocol.SkillID) {
	active := ability != "" && ability != protocol.Dash && ability != protocol.BasicAttack
	equip := func(w *simulation.World) {
		if active {
			w.Players[1].Skills["R"] = ability
		}
	}
	dash := ability == protocol.Dash
	matches := func(r protocol.Reward) bool {
		if ability == "" {
			return r.Skill == wantedSkill
		}
		if ability == protocol.BasicAttack {
			return r.Upgrade.Ability == ability && r.Upgrade.Rarity == "Legendary"
		}
		return r.Upgrade.Ability == ability && r.Upgrade.Rarity == "Epic"
	}
	server := NewServer("127.0.0.1:0", 42)
	if err := server.Listen(); err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	// Start with a disconnected hero standing within reach of the fountain.
	// Pick a deterministic test seed that actually offers the desired reward.
	var world *simulation.World
	for seed := int64(1); seed <= 500 && world == nil; seed++ {
		probe := simulation.NewWorld(seed)
		if err := probe.AddPlayer(1, "Scout", class); err != nil {
			t.Fatal(err)
		}
		equip(probe)
		probe.Players[1].Position = probe.Dungeon.Fountains[0].Position
		if err := probe.ActivateFountain(1); err != nil {
			t.Fatal(err)
		}
		for _, r := range probe.Players[1].Offer.Choices {
			if matches(r) {
				world = simulation.NewWorld(seed)
				break
			}
		}
	}
	if world == nil {
		t.Fatal("missing test seed")
	}
	if err := world.AddPlayer(1, "Scout", class); err != nil {
		t.Fatal(err)
	}
	equip(world)
	world.Players[1].Position = world.Dungeon.Fountains[0].Position.Add(protocol.Vec2{X: 2})
	world.RemovePlayer(1)
	server.nextLobby = 1
	server.seed = world.Seed()
	p, err := server.prepareParty()
	if err != nil {
		t.Fatal(err)
	}
	p.id, p.started, p.limit, p.world, p.emptySince = 1, true, 1, world, time.Now()
	p.roster["Scout"] = class
	server.rooms[1] = p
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
			client, err := lobby.Join(ctx, "Scout", class)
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
		if matches(reward) {
			skill = reward.Skill
			a := protocol.Action{Kind: protocol.ActionUpgrade, OfferToken: offer.Token, Choice: i + 1, Slot: "R", Sequence: 1}
			if ability != "" {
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
	} else if ability == protocol.BasicAttack {
		send(protocol.Action{Kind: protocol.ActionAttack, Sequence: 3})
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
		if active {
			return p.Skills["Q"] == ability && p.Cooldowns["Q"] > 0 && matches(p.RewardHistory[0]) && p.Upgrades[p.RewardHistory[0].Upgrade]
		}
		if ability == protocol.BasicAttack {
			return len(p.Skills) == 0 && p.Upgrades.Basic("Legendary") && p.BasicProgress.Legendary == 1 && matches(p.RewardHistory[0])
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
