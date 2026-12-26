package render

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestInteractionPriorityAndLid(t *testing.T) {
	now := 1.0
	r := Renderer{runID: 1}
	c := &r.chest
	c.clock = func() float64 { return now }
	s := p.Snapshot{RunID: 1, Curse: p.Curse{Room: "a", Open: true}, Fountains: []p.FountainState{{Active: true, ID: "spring"}}}
	v := &p.Relics{OfferToken: 9, Nearby: p.RelicDrop{Room: "a", Kind: p.Feather, Rank: 1}}
	h := p.PlayerState{RoomID: "a", Relics: v, Deal: p.Deal{Token: 44}}
	c.observe(s, h, &r.rats)
	s.Chests = []p.Chest{{Room: "a"}}
	if r.Interaction(s, h) != p.ActionClaim || !r.OpenChest(h) {
		t.Fatal("fast F")
	}
	c.observe(s, h, &r.rats)
	now += .17
	if c.progress("a", now) != 0 {
		t.Fatal("opened before landing")
	}
	now += .32
	mid := c.progress("a", now)
	r.CloseChest()
	if mid <= 0 || mid >= 1 || c.progress("a", now) != mid {
		t.Fatal("jump on escape")
	}
	now += .06
	if c.progress("a", now) >= mid || !r.OpenChest(h) {
		t.Fatal("reverse")
	}
	now += 1
	if !r.LidRaised() {
		t.Fatal("menu")
	}
	c.pending = true
	now += 2
	if !r.ChestOpen(s, h) || r.LidRaised() || r.OpenChest(h) || len(v.History) != 0 || c.progress("a", now) != 1 {
		t.Fatal("delayed receipt")
	}
	r.RejectChest()
	if c.room != "" || c.pending {
		t.Fatal("rejection")
	}
	r.OpenChest(h)
	v.Revision++
	if r.ChestOpen(s, h) {
		t.Fatal("stale revision")
	}
	v.OfferToken = 0
	if r.Interaction(s, h) != p.ActionDeal {
		t.Fatal("deal after claim")
	}
	s.Curse.Open = false
	if r.Interaction(s, h) != p.ActionFountain {
		t.Fatal("spring")
	}
	h.SpringExhausted = true
	if r.Interaction(s, h) != "" || interactionCandidate(s, h) != p.ActionFountain {
		t.Fatal("dormant spring should explain the missing fight without capturing input")
	}
	h.SpringExhausted = false
	h.Dead = true
	if r.Interaction(s, h) != "" {
		t.Fatal("dead")
	}
	c.observe(s, h, &r.rats)
	if _, active := c.age("a", now); active {
		t.Fatal("replayed landing")
	}
	reconnect := chestArt{clock: c.clock}
	reconnect.observe(s, h, &r.rats)
	if _, active := reconnect.age("a", now); active {
		t.Fatal("reconnect")
	}
}
