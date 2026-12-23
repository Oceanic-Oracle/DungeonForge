package render

import (
	"testing"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestHUDHealth(t *testing.T) {
	now := time.Unix(1, 0)
	var hp healthMotion
	hp.update(90, 100, now, false)
	hp.update(30, 100, now, false)
	if hp.fill.at(now) != 30 || hp.loss.at(now.Add(lossDelay)) != 90 {
		t.Fatal("damage must be immediate with a brief hold")
	}
	at := now.Add(lossDelay + lossTime/2)
	hp.update(30, 100, at, false)
	if hp.loss.at(at) != 60 {
		t.Fatal("duplicate snapshot restarted loss")
	}
	hp.update(110, 100, at, false)
	if hp.fill.at(at) != 30 || hp.fill.at(at.Add(healTime/2)) != 65 || hp.fill.to != 100 {
		t.Fatal("heal during loss or overheal", hp)
	}
	at = at.Add(healTime / 2)
	hp.update(55, 100, at, false)
	if hp.fill.at(at) != 55 || hp.loss.at(at) != 100 {
		t.Fatal("hit during healing", hp)
	}
	hp.update(90, 100, at, false)
	hp.update(80, 100, at, false)
	if hp.fill.at(at) != 55 || hp.fill.at(at.Add(healTime)) != 80 || hp.loss.at(at.Add(time.Second)) > 80 {
		t.Fatal("simultaneous heal and damage", hp)
	}
	hp.update(80, 75, at, false)
	if hp.fill.at(at) != 75 || hp.loss.at(at) != 0 {
		t.Fatal("maximum changed", hp)
	}
	hp.update(-10, 75, at, true)
	if hp.fill.at(at) != 0 || hp.loss.at(at) != 0 {
		t.Fatal("reduced motion", hp)
	}
}

func TestHUDReady(t *testing.T) {
	m := uiMotion{now: time.Unix(1, 0)}
	var r readyMotion
	cooling := hotbarItem{cooldown: .2}
	ready := hotbarItem{}
	if r.update(p.Cleave, ready, &m) != 1 || r.update(p.Cleave, cooling, &m) != 1 ||
		r.update(p.Aegis, ready, &m) != 1 {
		t.Fatal("initial or replaced skill flashed")
	}
	r.update(p.Aegis, cooling, &m)
	if r.update(p.Aegis, hotbarItem{blocked: "stunned"}, &m) != 1 || r.update(p.Aegis, ready, &m) != 0 {
		t.Fatal("wait for actual readiness")
	}
	m.now = m.now.Add(readyTime / 2)
	if r.update(p.Aegis, ready, &m) != .5 || r.update(p.Cleave, ready, &m) != 1 {
		t.Fatal("repeat or swap during gleam")
	}
	r.update(p.Cleave, cooling, &m)
	m.reduced = true
	if r.update(p.Cleave, ready, &m) != 1 {
		t.Fatal("gleam in reduced motion")
	}
}

func TestHUDConfirmationAndIdentity(t *testing.T) {
	m := uiMotion{now: time.Unix(1, 0)}
	h := p.PlayerState{ID: 1, Class: p.Guardian, Resources: p.Resources{HP: 90, MaxHP: 100},
		Awakening: &p.Awakening{Current: p.Passive{ID: config.Counter, Level: 1}},
		Relics:    &p.Relics{History: []p.RelicDrop{{Kind: p.Feather, Rank: 1}}, LastTick: 10}}
	s := p.Snapshot{RunID: 1, Tick: 10}
	var r Renderer
	f := &r.hud
	observe := func() { f.observe(s, h, &m) }
	observe()
	h.Relics.OfferToken = 7
	h.Relics.Revision++
	h.Relics.LastTick++
	observe()
	if !f.received.IsZero() || !f.rankStart.IsZero() {
		t.Fatal("history, offer or revision replayed")
	}
	h.Awakening.Current.Level++
	d := p.RelicDrop{Kind: p.Feather, Rank: 1, Previous: 1, ShardDelta: 1}
	h.Relics.History = append(h.Relics.History, d)
	observe()
	start := m.now
	m.now = start.Add(200 * time.Millisecond)
	observe()
	if f.drop != d || f.relicAlpha(&m) != 1 || f.received != start || f.rankStart != start {
		t.Fatal("confirmation or repeat", f)
	}
	h.Awakening.Current = p.Passive{ID: config.Rush, Level: 3}
	observe()
	if !f.rankStart.IsZero() {
		t.Fatal("replacement counted as promotion")
	}
	m.now = start.Add(relicTime)
	observe()
	if f.relicAlpha(&m) != 0 {
		t.Fatal("toast did not expire")
	}
	for i, reset := range []func(){
		func() { s.Training.Epoch++ },
		func() { h.ID++ },
		func() { s.RunID++ },
		func() { r.ResetSession() },
	} {
		h.Relics.History = append(h.Relics.History, d)
		h.Resources.HP -= 5
		h.Awakening.Current.Level = 1
		observe()
		reset()
		h.Awakening.Current.Level = 2
		h.Relics.History = append(h.Relics.History, d)
		h.Resources.HP -= 10
		observe()
		if !f.received.IsZero() || !f.rankStart.IsZero() || f.hp.loss.at(m.now) > 0 || f.hp.fill.at(m.now) != h.Resources.HP {
			t.Fatalf("reset %d replayed HUD events", i)
		}
	}
	m.reduced = true
	h.Awakening.Current.Level++
	h.Relics.History = append(h.Relics.History, d)
	observe()
	if f.relicAlpha(&m) != 1 || !f.rankStart.IsZero() {
		t.Fatal("reduced motion must retain the static notice")
	}
	h.Dead = true
	s.Players = []p.PlayerState{{ID: 7, Resources: p.Resources{HP: 95, MaxHP: 100}}}
	observe()
	m.reduced = false
	s.Players[0].Resources.HP = 45
	observe()
	if f.hp.loss.at(m.now) != 95 {
		t.Fatal("watched player's damage missing")
	}
	s.Players[0].ID = 8
	s.Players[0].Resources.HP = 10
	observe()
	if f.hp.loss.at(m.now) != 0 || f.hp.fill.at(m.now) != 10 {
		t.Fatal("watched player inherited previous health")
	}
}

func TestHUDHint(t *testing.T) {
	var m uiMotion
	start := time.Unix(1, 0)
	step := func(ms int, id string, reduced bool) float32 {
		m.begin(start.Add(time.Duration(ms)*time.Millisecond), reduced, true)
		return m.hotbarHintAlpha(id)
	}
	if step(0, "Q.cleave", false) != 0 || step(290, "Q.cleave", false) != 0 ||
		step(350, "Q.cleave", false) != .5 || step(400, "Q.cleave", false) != 1 ||
		step(420, "Q.aegis", false) != 0 || step(430, "Q.aegis", true) != 1 {
		t.Fatal("hover delay, fade, replacement or reduced motion")
	}
}

func TestHUDReconnectSnapshots(t *testing.T) {
	r := Renderer{runID: 1}
	r.ResetSession()
	m := uiMotion{now: time.Unix(1, 0)}
	send := func(epoch, tick uint64, rank int, hp float32) {
		h := p.PlayerState{ID: 1, Class: p.Guardian, Resources: p.Resources{HP: hp, MaxHP: 100},
			Awakening: &p.Awakening{Current: p.Passive{ID: config.Counter, Level: rank}},
			Relics:    &p.Relics{LastTick: tick, History: make([]p.RelicDrop, rank)}}
		s := p.Snapshot{RunID: 1, Tick: tick, Players: []p.PlayerState{h}}
		s.Training.Epoch = epoch
		r.AddSnapshot(s)
		s = r.Current(1)
		r.hud.observe(s, s.Players[0], &m)
		m.now = m.now.Add(time.Millisecond * 20)
	}
	send(1, 100, 1, 100)
	send(1, 102, 2, 60)
	send(1, 102, 3, 10)
	send(1, 101, 3, 10)
	if r.hud.history != 2 || r.hud.hp.fill.to != 60 || r.hud.rankStart.IsZero() || r.hud.received != r.hud.rankStart {
		t.Fatal("duplicate or out-of-order snapshot changed HUD")
	}
	r.ResetSession()
	send(1, 104, 3, 40)
	if !r.hud.received.IsZero() || !r.hud.rankStart.IsZero() || r.hud.hp.loss.at(m.now) != 0 {
		t.Fatal("reconnected with the same EntityID")
	}
	send(2, 1, 1, 100)
	send(1, 106, 3, 10)
	if r.hud.history != 1 || r.hud.hp.fill.at(m.now) != 100 || !r.hud.received.IsZero() {
		t.Fatal("stale epoch restored old effects")
	}
}

func captureHUDMotion(t *testing.T, r *Renderer, h *p.PlayerState, frame func(string, func())) {
	t.Helper()
	saved, hidden := *h, r.HideInteraction
	defer func() {
		*h, r.HideInteraction = saved, hidden
		r.hud = hudMotion{}
		CloseUI()
	}()
	r.HideInteraction = true
	r.hud = hudMotion{}
	camera := r.Camera()
	h.Awakening = &p.Awakening{Current: p.Passive{ID: config.Counter, Level: 1}, ChargeLimit: 1}
	h.Cooldowns = map[p.AbilitySlot]float32{p.SlotQ: .1}
	h.Resources.HP = h.Resources.MaxHP
	start := time.Unix(1, 0)
	shot := func(ms int, name string, hint bool) {
		motion.begin(start.Add(time.Duration(ms)*time.Millisecond), name == "hud-reduced", true)
		var overlay func()
		if hint {
			overlay = func() { r.hud.drawHotbar(*h, 0, 2) }
		}
		frame(name, overlay)
		if UIBlocksAttack() || r.Camera() != camera {
			t.Fatal("HUD affected input or camera", name)
		}
	}
	shot(0, "hud-before", true)
	h.Resources.HP *= .4
	h.Cooldowns[p.SlotQ] = 0
	h.Awakening.Current.Level++
	h.Awakening.Charges = 1
	h.Relics = &p.Relics{History: []p.RelicDrop{{Kind: p.Feather, Rank: 1, Equipped: true}}}
	shot(60, "hud-impact", true)
	shot(200, "hud-loss", true)
	h.Resources.HP = h.Resources.MaxHP * .9
	shot(260, "hud-heal-start", true)
	shot(350, "hud-heal", true)
	shot(470, "hud-hint", true)
	h.Resources.HP *= .5
	h.Awakening.Current.Level++
	shot(520, "hud-reduced", true)
}
