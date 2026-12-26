package network

import (
	"reflect"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestMorgraveQUIC(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	host, peer := connect(p.Guardian), connect(p.Ranger)
	if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	finishOpeningQUIC(t, host, peer)
	pause(host, func(room *party) {
		w := room.world
		for _, r := range w.Dungeon.Rooms {
			if slices.ContainsFunc(r.Spawns, func(x dungeon.Spawn) bool { return x.Kind == p.Morgrave }) {
				prepareBossTestArena(t, w, r)
				w.Players[host.PlayerID()].Position = r.Bounds.Center()
				break
			}
		}
		w.Step(config.FixedDelta)
		for _, e := range w.Enemies {
			if e.Kind == p.Morgrave {
				e.HP = e.MaxHP * .3
			}
		}
	})
	roar := func(s p.Snapshot) bool { return s.King != nil && s.King.Action == p.Roar }
	first := waitSnapshot(t, host, roar)
	if first.King.End-first.King.Start != config.KingRoarTicks || first.King.Phase != 2 {
		t.Fatal(first.King)
	}
	peer.Close()
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 1 })
	back := connect(p.Ranger)
	for range 2 {
		snap := waitSnapshot(t, back, roar)
		if !reflect.DeepEqual(snap.King, first.King) {
			t.Fatal("changed lock", first.King, snap.King)
		}
	}
	stunned := waitSnapshot(t, back, func(s p.Snapshot) bool { return s.King != nil && s.King.LastAction == p.Roar })
	if stunned.King.Action != p.Recover || stunned.King.End-stunned.King.Contact != config.KingRoarRecover {
		t.Fatal("missing long scream/pickup recovery", stunned.King)
	}
	for _, hero := range stunned.Players {
		if !hero.Conditions.Active(p.Stun, stunned.Tick) || (*hero.Conditions)[p.Stun] != (p.ConditionTimer{Source: stunned.King.ID, Start: stunned.King.Contact, End: stunned.King.Contact + config.KingStun}) {
			t.Fatal("missing exact roar stun", hero.ID, hero.Conditions)
		}
	}
	release := waitSnapshot(t, back, func(s p.Snapshot) bool { return s.Tick >= stunned.King.Contact+config.KingStun })
	if release.King == nil || release.King.Action != p.Recover || release.King.End-release.Tick < 24-p.SnapshotEvery {
		t.Fatal("no safe pickup after roar", release.King)
	}
	for _, hero := range release.Players {
		if hero.Conditions.Active(p.Stun, release.Tick) || !hero.Conditions.Active(p.ControlImmunity, release.Tick) {
			t.Fatal("roar control failed to return", hero.ID)
		}
	}
	// Pass metadata arrives coherently at both ends of a real QUIC connection
	// despite the first fast traverse starting between transmitted snapshots.
	running := func(s p.Snapshot) bool { return s.King != nil && s.King.Action == p.Pounce && s.King.Pass > 0 }
	a := waitSnapshot(t, host, running).King
	b := waitSnapshot(t, back, func(s p.Snapshot) bool { return running(s) && s.King.Pass == a.Pass }).King
	if a.RunOrigin != b.RunOrigin || a.Direction != b.Direction || a.RunLength != b.RunLength || a.Start != b.Start || a.End != b.End || a.RunLength < 1 || a.Start != stunned.King.End {
		t.Fatal("clients disagree on shuttle lane", a, b)
	}
	// After the boundary the next transmitted state is already another leg.
	next := waitSnapshot(t, host, func(s p.Snapshot) bool { return s.King != nil && s.King.Pass > a.Pass }).King
	if next.Action != p.Pounce || next.Start != a.End || next.Pass != a.Pass+1 {
		t.Fatal("idle/restarted shuttle", a, next)
	}
	back.Close()
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 1 })
	resumed := connect(p.Ranger)
	c := waitSnapshot(t, resumed, running).King
	if c.Pass < next.Pass || c.Phase != 2 || c.RunLength < 1 {
		t.Fatal("reconnect lost active shuttle", next, c)
	}
}

func TestMorgraveFractureQUIC(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	host, peer := connect(p.Guardian), connect(p.Cleric)
	if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	finishOpeningQUIC(t, host, peer)
	pause(host, func(room *party) {
		w := room.world
		for _, r := range w.Dungeon.Rooms {
			if slices.ContainsFunc(r.Spawns, func(x dungeon.Spawn) bool { return x.Kind == p.Morgrave }) {
				prepareBossTestArena(t, w, r)
				w.Players[host.PlayerID()].Position = r.Bounds.Center()
				break
			}
		}
		w.Step(config.FixedDelta)
		for _, hero := range w.Players {
			hero.InvulnerableUntil = w.Time + 30
		}
		for i := 0; i < 500 && (w.Snapshot().King == nil || w.Snapshot().King.Fracture == nil); i++ {
			w.Step(config.FixedDelta)
		}
		if k := w.Snapshot().King; k == nil || k.Fracture == nil || k.LastAction != p.KingHew {
			t.Fatal("no fracture", k)
		}
	})
	fractured := func(s p.Snapshot) bool { return s.King != nil && s.King.Fracture != nil }
	a := waitSnapshot(t, host, fractured).King.Fracture
	b := waitSnapshot(t, peer, fractured).King.Fracture
	if !reflect.DeepEqual(a, b) {
		t.Fatal("fracture anchors differ", a, b)
	}
	peer.Close()
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 1 })
	back := connect(p.Cleric)
	c := waitSnapshot(t, back, fractured).King.Fracture
	if !reflect.DeepEqual(a, c) {
		t.Fatal("reconnect reset fracture", a, c)
	}
}

// Exhaustion is a server-owned, stationary punish window, not a local
// animation pause. Both clients (including reconnects) must share its clock.
func TestMorgraveExhaustionQUIC(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	host, peer := connect(p.Guardian), connect(p.Ranger)
	if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	finishOpeningQUIC(t, host, peer)
	pause(host, func(room *party) {
		w := room.world
		for _, r := range w.Dungeon.Rooms {
			if slices.ContainsFunc(r.Spawns, func(x dungeon.Spawn) bool { return x.Kind == p.Morgrave }) {
				prepareBossTestArena(t, w, r)
				w.Players[host.PlayerID()].Position = r.Bounds.Center()
				w.Players[peer.PlayerID()].Position = r.Bounds.Center().Add(p.Vec2{Y: 2})
				break
			}
		}
		w.Step(config.FixedDelta)
		for _, hero := range w.Players {
			hero.InvulnerableUntil = w.Time + 30
		}
		for _, enemy := range w.Enemies {
			if enemy.Kind == p.Morgrave {
				enemy.HP = enemy.MaxHP * .3
			}
		}
		for range 400 {
			w.Step(config.FixedDelta)
			if k := w.Snapshot().King; k != nil && k.Action == p.Exposed {
				return
			}
		}
		t.Fatal("no phase-II rest")
	})
	resting := func(s p.Snapshot) bool { return s.King != nil && s.King.Phase == 2 && s.King.Action == p.Exposed }
	before := waitSnapshot(t, host, resting)
	position := func(s p.Snapshot) p.Vec2 {
		for _, e := range s.Enemies {
			if e.ID == s.King.ID {
				if e.Velocity.Length() > .001 {
					t.Fatal("moving exhausted boss", e.Velocity)
				}
				return e.Position
			}
		}
		t.Fatal("missing boss")
		return p.Vec2{}
	}
	if before.King.Pass != config.KingPounceCount {
		t.Fatal("shortened burst before rest", before.King)
	}
	at := position(before)
	for _, hero := range before.Players {
		if hero.ID != host.PlayerID() {
			continue
		}
		rel := hero.Position.Sub(at)
		if rel.Length() < 2.05 || rel.Length() > 2.4 || rel.Dot(before.King.Direction.Perp()) < 1.3 && rel.Dot(before.King.Direction.Perp()) > -1.3 {
			t.Fatal("return did not settle to the side of nearby hero", rel, before.King)
		}
	}
	peer.Close()
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 1 })
	back := connect(p.Ranger)
	after := waitSnapshot(t, back, resting)
	if !reflect.DeepEqual(before.King, after.King) || position(after) != at {
		t.Fatal("reconnect reset or moved exhausted boss", before.King, after.King)
	}
	restart := waitSnapshot(t, back, func(s p.Snapshot) bool {
		return s.King != nil && s.King.Action == p.Pounce && s.King.Pass > before.King.Pass
	}).King
	if restart.Start != before.King.End || restart.Pass != before.King.Pass+1 || restart.RunOrigin != at {
		t.Fatal("restart not shared with exhausted state", before.King, restart)
	}
}

// A leap is not a client-side cosmetic effect. Both clients must see the
// same locked jump lane and contact at the exact authoritative endpoint.
func TestMorgraveLeapQUIC(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	host, peer := connect(p.Guardian), connect(p.Cleric)
	if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	finishOpeningQUIC(t, host, peer)
	pause(host, func(room *party) {
		w := room.world
		for _, r := range w.Dungeon.Rooms {
			if slices.ContainsFunc(r.Spawns, func(x dungeon.Spawn) bool { return x.Kind == p.Morgrave }) {
				prepareBossTestArena(t, w, r)
				w.Players[host.PlayerID()].Position = r.Bounds.Center()
				w.Players[peer.PlayerID()].Position = r.Bounds.Center().Add(p.Vec2{Y: 2})
				break
			}
		}
		w.Step(config.FixedDelta)
		for _, hero := range w.Players {
			hero.InvulnerableUntil = w.Time + 60
		}
		for _, enemy := range w.Enemies {
			if enemy.Kind == p.Morgrave {
				enemy.HP = enemy.MaxHP * .3
			}
		}
		for range 850 {
			w.Step(config.FixedDelta)
			if k := w.Snapshot().King; k != nil && k.Action == p.KingLeap {
				return
			}
		}
		t.Fatal("no phase-II leap")
	})
	leaping := func(s p.Snapshot) bool { return s.King != nil && s.King.Phase == 2 && s.King.Action == p.KingLeap }
	a := waitSnapshot(t, host, leaping).King
	b := waitSnapshot(t, peer, leaping).King
	if a.Pass%(2*config.KingPounceCount) != config.KingLeapSlot || a.Start != b.Start || a.End != b.End || a.Pass != b.Pass || a.RunOrigin != b.RunOrigin || a.RunLength != b.RunLength || a.Direction != b.Direction || a.End-a.Start != config.KingLeapWindup+config.KingLeapAir {
		t.Fatal("clients disagree about the locked leap", a, b)
	}
	impact := func(s p.Snapshot) bool {
		return s.King != nil && s.King.LeapImpact != nil && s.King.LeapImpact.Contact == a.End
	}
	landA := waitSnapshot(t, host, impact)
	landB := waitSnapshot(t, peer, impact)
	if *landA.King.LeapImpact != *landB.King.LeapImpact {
		t.Fatal("clients disagree on landing event", landA.King.LeapImpact, landB.King.LeapImpact)
	}
	if endpoint := a.RunOrigin.Add(a.Direction.Mul(a.RunLength)); endpoint.Distance(landA.King.LeapImpact.Origin) > .05 {
		t.Fatal("landing did not match committed endpoint", endpoint, landA.King.LeapImpact)
	}
	if landA.King.Action != p.Recover || landA.King.LastAction != p.KingLeap {
		t.Fatal("missing landing recovery", landA.King)
	}
	// The next leg begins only after the landing recovery expires.
	next := waitSnapshot(t, host, func(s p.Snapshot) bool { return s.King != nil && s.King.Action == p.Pounce && s.King.Pass > a.Pass }).King
	if next.Pass != a.Pass+1 || next.Start != landA.King.End {
		t.Fatal("leap replaced/collapsed wrong number of hunt legs", a, next)
	}
	if next.LeapImpact == nil || *next.LeapImpact != *landA.King.LeapImpact {
		t.Fatal("landing blemish lost when next dash began", next)
	}
	endScar := landA.King.LeapImpact.Contact + config.KingLeapImpactTicks
	expired := waitSnapshot(t, host, func(s p.Snapshot) bool { return s.Tick >= endScar })
	if expired.King != nil && expired.King.LeapImpact != nil && expired.King.LeapImpact.Contact == landA.King.LeapImpact.Contact {
		t.Fatal("stale landing scar", expired.King)
	}

}

// Both real clients receive the physically locked free-hand impact,
// including the displacement from exactly the pre-contact victim centre.
// The test selects a natural bash; the only placement is the two players
// relative to its published fist socket after the approach step finishes.
func TestMorgraveBashQUIC(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	host, peer := connect(p.Guardian), connect(p.Ranger)
	if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	finishOpeningQUIC(t, host, peer)
	var expected p.Vec2
	pause(host, func(room *party) {
		w := room.world
		for _, r := range w.Dungeon.Rooms {
			if slices.ContainsFunc(r.Spawns, func(x dungeon.Spawn) bool { return x.Kind == p.Morgrave }) {
				prepareBossTestArena(t, w, r)
				w.Players[host.PlayerID()].Position = r.Bounds.Center().Add(p.Vec2{Y: 3})
				w.Players[peer.PlayerID()].Position = r.Bounds.Center().Add(p.Vec2{Y: 4})
				break
			}
		}
		w.Step(config.FixedDelta)
		for _, h := range w.Players {
			h.InvulnerableUntil = w.Time + 60
		}
		for range 600 {
			w.Step(config.FixedDelta)
			if k := w.Snapshot().King; k != nil && k.Action == p.KingBash {
				for range config.KingBashStepTicks {
					w.Step(config.FixedDelta)
				}
				k = w.Snapshot().King
				boss := w.Enemies[k.ID]
				socket := config.KingBashFist()
				expected = boss.Position.Add(k.Direction.Mul(socket.Y + .35)).Sub(k.Direction.Perp().Mul(socket.X))
				h := w.Players[host.PlayerID()]
				h.Position, h.RoomID = expected, boss.RoomID
				h.Resources.HP = h.Resources.MaxHP
				h.InvulnerableUntil = 0
				return
			}
		}
		t.Fatal("no natural phase-I bash")
	})
	bashing := func(s p.Snapshot) bool { return s.King != nil && s.King.Action == p.KingBash && s.King.Phase == 1 }
	a := waitSnapshot(t, host, bashing).King
	b := waitSnapshot(t, peer, bashing).King
	if a.Start != b.Start || a.End != b.End || a.Direction != b.Direction || a.End-a.Start != config.KingBashTicks {
		t.Fatal("clients disagree on locked fist", a, b)
	}
	find := func(s p.Snapshot) (p.HitEffect, bool) {
		for _, hit := range s.Hits {
			if hit.TargetID == host.PlayerID() && hit.BossAction == p.KingBash && hit.Tick == a.End {
				return hit, true
			}
		}
		return p.HitEffect{}, false
	}
	contact := func(s p.Snapshot) bool { _, ok := find(s); return ok }
	sa, sb := waitSnapshot(t, host, contact), waitSnapshot(t, peer, contact)
	ha, _ := find(sa)
	hb, _ := find(sb)
	if !reflect.DeepEqual(ha, hb) || !ha.Boss || ha.BossLead != 0 || ha.Damage != config.KingBashDamage || ha.Position.Distance(expected) > .001 || ha.BossPush.Distance(a.Direction.Mul(config.KingBashPush)) > .002 {
		t.Fatal("clients disagree on exact fist contact and shove", ha, hb)
	}
	for _, s := range []p.Snapshot{sa, sb} {
		if s.King.Action != p.Recover || s.King.LastAction != p.KingBash || s.King.Contact != a.End || s.King.End-s.King.Start != config.KingBashRecovery {
			t.Fatal("wrong recovery clock", s.King)
		}
		for _, h := range s.Players {
			if h.ID == host.PlayerID() {
				if h.Position.Distance(expected.Add(ha.BossPush)) > .002 || h.Resources.MaxHP-h.Resources.HP != config.KingBashDamage {
					t.Fatal("wrong authoritative shove position/HP", h)
				}
				if !h.Conditions.Active(p.Stun, s.Tick) || (*h.Conditions)[p.Stun] != (p.ConditionTimer{Source: s.King.ID, Start: a.End, End: a.End + config.KingBashStun}) {
					t.Fatal("missing or incorrect authoritative stun", h)
				}
			} else if h.Conditions.Active(p.Stun, s.Tick) {
				t.Fatal("invulnerable peer stunned", h)
			}
		}
	}
	for _, client := range []*Client{host, peer} {
		s := waitSnapshot(t, client, func(s p.Snapshot) bool { return s.Tick >= a.End+config.KingBashStun })
		if s.King == nil || s.King.Action != p.Recover || s.King.End <= s.Tick {
			t.Fatal("no post-stun opening", s.King)
		}
		for _, h := range s.Players {
			if h.ID == host.PlayerID() && (h.Conditions.Active(p.Stun, s.Tick) || !h.Conditions.Active(p.ControlImmunity, s.Tick)) {
				t.Fatal("stun not released at deadline", h.Conditions)
			}
		}
	}

}
