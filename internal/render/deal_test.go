package render

import (
	"testing"
	"time"

	p "dungeonforge/internal/protocol"
)

func TestDealServerConfirmation(t *testing.T) {
	for _, resolution := range []p.Deal{{Accepted: true}, {Chains: true}, {Declined: true}} {
		var d dealPresentation
		h := p.PlayerState{ID: 1, Deal: p.Deal{Token: 33}}
		s := p.Snapshot{Tick: 120, Curse: p.Curse{Open: true}}
		d.observe(s, h)
		s.Tick++
		d.observe(s, h)
		if d.burst {
			t.Fatal("pending offer produced a burst")
		}
		h.Deal = resolution
		d.observe(s, h)
		if d.burst == resolution.Declined {
			t.Fatal("resolution", resolution)
		}
		start := d.started
		s.Tick += 12
		d.observe(s, h)
		if d.started != start || d.burst == resolution.Declined {
			t.Fatal("duplicate snapshot", resolution)
		}
		s.Tick += p.TickRate
		d.observe(s, h)
		if d.burst {
			t.Fatal("replayed burst")
		}
		d.reset()
		d.observe(s, h)
		if d.burst {
			t.Fatal("reconnect replayed a deal")
		}
	}
}

func TestDealLeaveAndReopen(t *testing.T) {
	defer CloseUI()
	var r Renderer
	now := time.Unix(42, 0)
	h := p.PlayerState{ID: 1, RoomID: "curse", Resources: p.Resources{HP: 55, MaxHP: 75}, Deal: p.Deal{Token: 42, Upgrade: p.Upgrade{Ability: p.Dash, Rarity: "Epic"}}}
	s := p.Snapshot{Curse: p.Curse{Room: h.RoomID, Open: true}}
	for range 2 {
		motion.begin(now, false, true)
		r.OpenDeal()
		if !DealOpen(s, h, h.Deal.Token) || !epicAvailable(h) || !UIBlocksAttack() {
			t.Fatal("opening deal")
		}
		motion.begin(now.Add(99*time.Millisecond), false, true)
		if motion.windowAlpha("deal") != 0 || !UIBlocksAttack() {
			t.Fatal("delayed reveal")
		}
		motion.begin(now.Add(300*time.Millisecond), false, true)
		if motion.windowAlpha("deal") != 1 {
			t.Fatal("incomplete reveal")
		}
		if DealOpen(s, h, 0) || motion.windowAlpha("") != 1 || !UIBlocksAttack() {
			t.Fatal("closing deal")
		}
		now = now.Add(time.Second)
		motion.begin(now, false, true)
		if motion.windowAlpha("") != 0 || UIBlocksAttack() {
			t.Fatal("input remained captured")
		}
	}
	h.Resources.MaxHP = p.CurseCost
	if epicAvailable(h) {
		t.Fatal("cannot pay")
	}
	h.Resources.MaxHP = 75
	h.Deal.Upgrade = p.Upgrade{}
	if epicAvailable(h) {
		t.Fatal("empty upgrade pool")
	}
}

func TestCursedStoneMesh(t *testing.T) {
	for _, voxel := range []bool{false, true} {
		m := cursedStone(voxel)
		if len(m.vertices) == 0 || len(m.vertices)%9 != 0 || len(m.normals) != len(m.vertices) || len(m.paint) != len(m.vertices)/3*4 {
			t.Fatal("incomplete basin mesh")
		}
		for _, v := range m.vertices {
			if !(v >= -2.3 && v <= 2.3) {
				t.Fatal("invalid vertex", v)
			}
		}
	}
}
