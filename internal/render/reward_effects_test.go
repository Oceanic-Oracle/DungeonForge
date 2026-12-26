package render

import (
	"testing"
	"time"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

func rewardWorld(t *testing.T) *simulation.World {
	t.Helper()
	w := simulation.NewWorld(42)
	if err := w.AddPlayer(1, "Aster", p.Guardian); err != nil {
		t.Fatal(err)
	}
	w.Players[1].Offer = p.Offer{Token: 7, Fountain: "spring", Choices: [3]p.Reward{
		{Skill: p.Aegis}, {Skill: p.Shout}, {Skill: p.Avatar},
	}}
	return w
}

func TestRewardSealedInput(t *testing.T) {
	defer CloseUI()
	w := rewardWorld(t)
	h := w.Snapshot().Players[0]
	h.Offer.Choices[1] = p.Reward{Upgrade: p.Upgrade{Ability: p.Dash, Rarity: "Epic"}}
	motion.begin(time.Unix(1, 0), false, true)
	r := Renderer{}
	if r.openSealedCard(h, 0) || !r.openSealedCard(h, 1) || r.openSealedCard(h, 1) {
		t.Fatal("only the first press on a sealed card should be consumed")
	}
	r.rewardFX.active.token = h.Offer.Token
	r.rewardFX.reveal = rewardReveal{live: true, age: epicSplit}
	r.reward.opened[1] = false
	if r.openSealedCard(h, 1) || !r.openSealedCard(h, 2) {
		t.Fatal("epic should open before the independent legendary card")
	}
	r.reward.opened[2] = false
	r.rewardFX.reveal.age = legendSplit
	if r.openSealedCard(h, 2) {
		t.Fatal("visible legendary card should be selectable during the burst")
	}
	motion.reduced = true
	r.rewardFX.reveal.age = 0
	if r.openSealedCard(h, 1) || r.openSealedCard(h, 2) {
		t.Fatal("reduced motion should never consume a press")
	}
}

func TestRewardRevealIdentity(t *testing.T) {
	defer CloseUI()
	r := &Renderer{}
	w := rewardWorld(t)
	r.InstallMap(11, dungeon.Standard())
	m := uiMotion{now: time.Unix(1, 0)}
	show := func(cards bool) rewardReveal {
		s := w.Snapshot()
		s.RunID = r.runID
		r.rewardFX.observe(s, s.Players[0], cards, false, &m)
		m.now = m.now.Add(50 * time.Millisecond)
		return r.rewardFX.reveal
	}
	if show(false).live || show(true).age != 0 || show(true).age != .05 {
		t.Fatal("first visible frame or repeated snapshot")
	}
	r.reward = rewardSelection{token: 7, choice: 2, slot: p.SlotR}
	if show(false).live || !r.CancelReward(w.Snapshot().Players[0]) || show(true).age < legendReveal {
		t.Fatal("Esc from replacement replayed the reveal")
	}
	if show(false).live || show(true).age < legendReveal {
		t.Fatal("return from pause replayed the reveal")
	}
	w.RemovePlayer(1)
	if err := w.AddPlayer(9, "Aster", p.Guardian); err != nil {
		t.Fatal(err)
	}
	r.InstallMap(11, dungeon.Standard())
	if !show(true).live || show(true).age < legendReveal {
		t.Fatal("reconnect changed personal identity")
	}
	r.InstallMap(12, dungeon.Standard())
	if show(true).age != 0 {
		t.Fatal("same seed in another run must reveal")
	}
	m.reduced = true
	if show(true).live {
		t.Fatal("reduced motion")
	}
	m.reduced = false
	if show(true).age < legendReveal {
		t.Fatal("settings replayed the reveal")
	}
	w.Players[9].Offer.Token++
	if show(true).age != 0 {
		t.Fatal("new offer did not reveal")
	}
}

func TestRewardServerConfirmation(t *testing.T) {
	for _, tc := range []struct {
		reward p.Reward
		slot   p.AbilitySlot
		want   int
	}{
		{p.Reward{Skill: p.Shout}, p.SlotR, 4},
		{p.Reward{Upgrade: p.Upgrade{Ability: p.Dash, Rarity: "Rare"}}, "", 0},
		{p.Reward{Upgrade: p.Upgrade{Ability: p.BasicAttack, Rarity: "Legendary"}}, "", 1},
		{p.Reward{Upgrade: p.Upgrade{Ability: p.Cleave, Rarity: "Epic"}}, "", 3},
		{p.Reward{Stat: "resource"}, "", -1},
	} {
		w := rewardWorld(t)
		h := w.Players[1]
		h.Skills[p.SlotE] = p.Cleave
		h.Offer.Choices[1] = tc.reward
		var f rewardEffects
		m := uiMotion{now: time.Unix(1, 0)}
		frame := func() {
			s := w.Snapshot()
			f.observe(s, s.Players[0], s.WaitingForReward, false, &m)
			m.now = m.now.Add(16 * time.Millisecond)
		}
		frame()
		a := p.Action{Kind: p.ActionUpgrade, OfferToken: 666, Choice: 2, Slot: tc.slot}
		if w.ChooseUpgrade(1, a) == nil {
			t.Fatal("accepted wrong token")
		}
		frame()
		if !f.flight.start.IsZero() || f.reveal.age == 0 {
			t.Fatal("server rejection triggered feedback or restarted cards")
		}
		a.OfferToken = h.Offer.Token
		if err := w.ChooseUpgrade(1, a); err != nil {
			t.Fatal(tc.reward, err)
		}
		at := m.now
		frame()
		frame()
		if tc.want == -1 {
			if !f.flight.start.IsZero() {
				t.Fatal("resource pointed at a skill")
			}
		} else if f.flight.start != at || f.flight.card != 1 || f.flight.slot != tc.want {
			t.Fatal(tc.reward, f.flight)
		}
		f.resetWindow()
		frame()
		if !f.flight.start.IsZero() {
			t.Fatal("replayed history on reconnect")
		}
	}
}

func TestRewardDealAndReducedMotion(t *testing.T) {
	u := p.Upgrade{Ability: p.BasicAttack, Rarity: "Epic"}
	for _, reduced := range []bool{false, true} {
		for _, accepted := range []bool{false, true} {
			var f rewardEffects
			s := p.Snapshot{RunID: 11}
			h := p.PlayerState{ID: 1, Deal: p.Deal{Token: 17, Upgrade: u}}
			h.Resources.MaxHP = 100
			m := uiMotion{now: time.Unix(1, 0), reduced: reduced}
			f.observe(s, h, false, true, &m)
			m.now = m.now.Add(dealDelay + time.Millisecond)
			f.observe(s, h, false, true, &m)
			if f.reveal.live == reduced || !reduced && f.reveal.age != .001 {
				t.Fatal("deal delay", f.reveal)
			}
			h.Deal = p.Deal{Upgrade: u, Accepted: accepted, Declined: !accepted}
			h.Upgrades = p.Upgrades{u: accepted}
			f.observe(s, h, false, false, &m)
			if (!f.flight.start.IsZero()) != (accepted && !reduced) {
				t.Fatal(reduced, accepted, f.flight)
			}
		}
	}
}
