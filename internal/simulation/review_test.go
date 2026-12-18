package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

func rewardParty(t *testing.T) (*World, *Player, *Player) {
	t.Helper()
	w := NewWorld(42)
	if err := w.AddPlayer(1, "Guard", protocol.Guardian); err != nil {
		t.Fatal(err)
	}
	if err := w.AddPlayer(2, "Scout", protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	guard := w.Players[1]
	guard.Position = protocol.Vec2{Y: 46}
	w.Step(config.FixedDelta)
	guard.Resources.HP = 60
	if err := w.ActivateFountain(1); err != nil {
		t.Fatal(err)
	}
	return w, guard, w.Players[2]
}

func TestReviewArcherWaits(t *testing.T) {
	w, g, r := rewardParty(t)
	room := w.Dungeon.Room("archer")
	offer := g.Offer
	s := w.Snapshot()
	if !s.WaitingForReward || !s.RewardOpen(s.Players[0]) || s.RewardOpen(s.Players[1]) {
		t.Fatal("incorrect reward UI")
	}
	r.Position = protocol.Vec2{Y: 61}
	w.Step(config.FixedDelta)
	if room.State != dungeon.RoomIdle || room.Visited || len(w.Enemies) != 0 || g.RoomID != "fountain" || r.Position.Y+config.PlayerRadius >= 58 {
		t.Fatalf("guard=%s offer=%d ranger=%v enemies=%d", g.RoomID, g.Offer.Token, r.Position, len(w.Enemies))
	}
	r.Position = protocol.Vec2{Y: 56}
	r.Input.Move = protocol.Vec2{Y: 1}
	if err := w.dash(r); err != nil {
		t.Fatal(err)
	}
	if r.Position.Y+config.PlayerRadius >= 58 {
		t.Fatal("dash crossed gate")
	}
	for i := 0; i < 300; i++ {
		r.InputAge = 0
		w.Step(config.FixedDelta)
	}
	if g.Offer != offer || g.Resources.HP != 60 || room.Visited || r.Position.Y+config.PlayerRadius >= 58 || !w.Dungeon.CanOccupy(r.Position, config.PlayerRadius) {
		t.Fatal("unsafe wait")
	}
	chooseFirstReward(t, w, g)
	for i := 0; i < 25; i++ {
		r.InputAge = 0
		w.Step(config.FixedDelta)
	}
	if room.State != dungeon.RoomActive || g.RoomID != "archer" || len(w.Enemies) != 1 {
		t.Fatal("party still blocked")
	}
}

func TestReviewReconnectDuringFight(t *testing.T) {
	w, g, r := rewardParty(t)
	offer := g.Offer
	w.RemovePlayer(g.ID)
	r.Position = protocol.Vec2{Y: 61}
	w.Step(config.FixedDelta)
	if len(w.Enemies) != 1 {
		t.Fatal("offline player blocked entry")
	}
	if err := w.AddPlayer(3, "Guard", protocol.Guardian); err != nil {
		t.Fatal(err)
	}
	g = w.Players[3]
	if s := w.Snapshot(); s.WaitingForReward || s.RewardOpen(s.Players[1]) {
		t.Fatal("combat hidden by reward")
	}
	if g.RoomID != "archer" || g.Offer != offer {
		t.Fatal("lost offer or failed to join")
	}
	a := protocol.Action{Kind: protocol.ActionUpgrade, Sequence: 1, Choice: 1, OfferToken: offer.Token}
	if offer.Choices[0].Skill != "" {
		a.Slot = "R"
	}
	before := g.Resources
	if w.ApplyAction(g.ID, a) == nil || g.Resources != before || g.Level != 1 || g.Offer != offer {
		t.Fatal("reward during combat")
	}
	if w.ActivateFountain(g.ID) == nil || g.Offer != offer {
		t.Fatal("activated during combat")
	}
	start := g.Position
	if err := w.ApplyInput(g.ID, protocol.Input{Sequence: 1, Move: protocol.Vec2{Y: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := w.ApplyAction(g.ID, protocol.Action{Kind: protocol.ActionAttack, Sequence: 2}); err != nil {
		t.Fatal(err)
	}
	w.Step(config.FixedDelta)
	if g.Position == start || !g.AttackPending || g.Offer != offer {
		t.Fatal("movement or attack blocked on reconnect")
	}
	for _, e := range w.Enemies {
		w.damageEnemy(e, 999, r.ID)
	}
	w.Step(config.FixedDelta)
	if s := w.Snapshot(); !s.RewardOpen(s.Players[1]) {
		t.Fatal("offer not displayed after combat")
	}
	if g.Offer != offer || w.ChooseUpgrade(g.ID, a) != nil || g.Level != 2 || w.ChooseUpgrade(g.ID, a) == nil {
		t.Fatal("pending reward not restored exactly once")
	}
}

func TestReviewFinalOutcome(t *testing.T) {
	for _, hp := range []float32{10, 20} {
		w, p := newTestWorld(t, protocol.Guardian)
		room := w.Dungeon.Room("throne")
		room.State = dungeon.RoomActive
		room.Visited = true
		p.Position = room.Bounds.Center()
		p.Resources.HP = hp
		e := &Enemy{ID: 40, RoomID: room.ID, HP: 6, NextBurn: 1, BurnRemaining: 4, BurnUntil: 4, Burner: p.ID}
		w.Enemies[e.ID] = e
		w.spawnProjectile(protocol.Arrow, 41, true, p.Position, protocol.Vec2{Y: 1}, 15, 15, .18, 2)
		w.DrainEvents()
		w.Step(config.FixedDelta)
		lost := hp == 10
		if !e.Dead || p.Dead != lost {
			t.Fatal("invalid fixture")
		}
		for i := 0; i < 2; i++ {
			s := w.Snapshot()
			if w.Victory == lost || w.Defeat != lost || s.Victory != w.Victory || s.Defeat != w.Defeat {
				t.Fatalf("hp=%v victory=%v defeat=%v events=%v", hp, w.Victory, w.Defeat, w.DrainEvents())
			}
			outcomes := 0
			for _, event := range w.DrainEvents() {
				if lost && event.Kind == protocol.EventCombatEnd {
					t.Fatal("room clear on defeat")
				}
				if event.Kind == protocol.EventVictory || event.Kind == protocol.EventDefeat {
					outcomes++
					if (event.Kind == protocol.EventDefeat) != lost {
						t.Fatal(event)
					}
				}
			}
			if outcomes != 1-i {
				t.Fatalf("unexpected result events %d", outcomes)
			}
			w.Step(config.FixedDelta)
		}
	}
}
func TestReviewWaitOnlyForLivingPlayers(t *testing.T) {
	w, g, r := rewardParty(t)
	r.Position = protocol.Vec2{X: 2, Y: 44}
	if err := w.ActivateFountain(r.ID); err != nil {
		t.Fatal(err)
	}
	offer := r.Offer
	chooseFirstReward(t, w, g)
	if !w.Snapshot().WaitingForReward {
		t.Fatal("second player still choosing")
	}
	w.damagePlayer(r, 999)
	if w.Snapshot().WaitingForReward {
		t.Fatal("dead player blocking party")
	}
	g.Position = protocol.Vec2{Y: 61}
	w.Step(config.FixedDelta)
	if len(w.Enemies) != 1 || r.Offer != offer || !r.Dead {
		t.Fatal("dead player's offer changed or blocked entry")
	}
}
