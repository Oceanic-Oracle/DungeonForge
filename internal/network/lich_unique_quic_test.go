package network

import (
	"context"
	"math"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

// Exercise actual server-controlled movement, a physical Hand, and an
// attackable Soul Thread through the real QUIC handshake, commands, snapshots,
// player identity transfer and victory. The clock stops only for transport
// operations. Fixture placements isolate the new contacts from other spells;
// all movement/damage/reconnect outcomes are authoritative.
func TestLichGlideGraspThreadQUIC(t *testing.T) {
	s := NewServer("127.0.0.1:0", 15)
	s.UseMaze(false)
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	t.Cleanup(cancel)
	go s.acceptLoop(ctx)
	pump := func(pred func() bool) {
		t.Helper()
		for !pred() {
			select {
			case <-ctx.Done():
				t.Fatal("server commands timed out")
			default:
			}
			s.processCommands(ctx)
			time.Sleep(time.Millisecond)
		}
	}
	connect := func(class p.ClassID) *Client {
		t.Helper()
		type reply struct {
			c   *Client
			err error
		}
		ready := make(chan reply, 1)
		go func() { c, e := Connect(ctx, s.Addr(), string(class), class); ready <- reply{c, e} }()
		var c *Client
		pump(func() bool {
			select {
			case r := <-ready:
				if r.err != nil {
					t.Fatal(r.err)
				}
				c = r.c
				return true
			default:
				return false
			}
		})
		t.Cleanup(c.Close)
		return c
	}
	host, peer, other := connect(p.Ranger), connect(p.Guardian), connect(p.Cleric)
	room := s.membership[host.PlayerID()]
	if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	pump(func() bool { return room.started })
	w := room.world
	finishOpeningOnStoppedClock(t, w)
	var final *dungeon.Room
	for _, r := range w.Dungeon.Rooms {
		if r.Role == dungeon.RoleFinal {
			final = r
		}
	}
	if final == nil {
		t.Fatal("no final")
	}
	for _, h := range w.Players {
		h.InvulnerableUntil = w.Time + 600
	}
	w.Players[host.PlayerID()].Skills[p.SlotQ] = p.PowerShot
	prepareBossTestArena(t, w, final)
	w.Players[host.PlayerID()].Position = final.Bounds.Center().Add(p.Vec2{Y: 6})
	w.Step(config.FixedDelta)
	revealLichFixture(t, w)
	if l := w.Snapshot().Lich; l == nil || l.Phase != 1 {
		t.Fatal("Lich not installed")
	}
	boss := w.Enemies[w.Snapshot().Lich.ID]
	var dirs []p.Vec2
	for i := range 32 {
		a := float64(i) * math.Pi / 16
		dirs = append(dirs, p.Vec2{X: float32(math.Cos(a)), Y: float32(math.Sin(a))})
	}
	legal := func(pos p.Vec2) bool {
		return final.Bounds.Contains(pos) && w.Dungeon.FindRoom(pos) == final.ID && w.Dungeon.CanOccupy(pos, config.PlayerRadius)
	}
	place := func(h *simulation.Player, pos p.Vec2) {
		t.Helper()
		if !legal(pos) {
			t.Fatal("illegal fixture position", pos)
		}
		h.Position, h.Input.Move, h.Velocity = pos, p.Vec2{}, p.Vec2{}
		h.RoomID = final.ID
	}
	protect := func() {
		for _, h := range w.Players {
			h.InvulnerableUntil = w.Time + 600
		}
	}
	advance := func(pred func(p.Snapshot) bool) p.Snapshot {
		t.Helper()
		for range 2400 {
			v := room.snapshot()
			if v.Lich == nil || v.Victory || v.Defeat {
				t.Fatal("unexpected end waiting for unique cast")
			}
			if pred(v) {
				return v
			}
			w.Step(config.FixedDelta)
		}
		t.Fatal("unique cast never appeared")
		return p.Snapshot{}
	}
	inspect := func(v p.Snapshot) {
		t.Helper()
		checkLichPackets(t, v)
		s.broadcastSnapshot(room)
		for _, c := range []*Client{host, peer, other} {
			got := waitSnapshot(t, c, func(n p.Snapshot) bool { return n.Tick == v.Tick })
			if got.RunID != v.RunID || !sameLichWire(got.Lich, v.Lich) {
				t.Fatal("unique state changed across QUIC", got.Lich, v.Lich)
			}
			for _, e := range v.Enemies {
				if e.ID != boss.ID && e.Kind != p.LichAnchor {
					continue
				}
				found := false
				for _, received := range got.Enemies {
					if received.ID == e.ID && received.Position == e.Position && received.Velocity == e.Velocity && received.HP == e.HP && received.Dead == e.Dead && received.Kind == e.Kind {
						found = true
					}
				}
				if !found {
					t.Fatal("missing moving boss/anchor state", e)
				}
			}
		}
	}
	rejoin := func(slot **Client, class p.ClassID, v p.Snapshot) *simulation.Player {
		t.Helper()
		old := (*slot).PlayerID()
		hero := w.Players[old]
		hp := hero.Resources.HP
		(*slot).Close()
		pump(func() bool { return w.Players[old] == nil })
		*slot = connect(class)
		now := waitSnapshot(t, *slot, func(n p.Snapshot) bool { return n.RunID == v.RunID })
		expected := *v.Lich
		if expected.TargetID == old {
			expected.TargetID = (*slot).PlayerID()
		}
		if now.Tick != v.Tick || !sameLichWire(now.Lich, &expected) || w.Players[(*slot).PlayerID()] != hero || hero.Resources.HP != hp || old == (*slot).PlayerID() {
			t.Fatal("unique cast/identity reset across reconnect", now.Lich, v.Lich)
		}
		return hero
	}
	input := func(c *Client, h *simulation.Player, move, aim p.Vec2) {
		t.Helper()
		seq := h.Input.Sequence + 1
		resend := time.Time{}
		pump(func() bool {
			if h.Input.Sequence == seq {
				return true
			}
			if time.Now().After(resend) {
				if err := c.SendInput(p.Input{Sequence: seq, Move: move, Aim: aim}); err != nil {
					t.Fatal(err)
				}
				resend = time.Now().Add(10 * time.Millisecond)
			}
			return false
		})
	}
	action := func(c *Client, h *simulation.Player, a p.Action) {
		t.Helper()
		a.Sequence = h.LastActionSequence + 1
		if err := c.SendAction(a); err != nil {
			t.Fatal(err)
		}
		pump(func() bool { return h.LastActionSequence == a.Sequence })
	}
	// Phase I begins with a real intentional float. All heroes start distant
	// enough that following them is an approach rather than endless kiting.
	farPoint := func(origin p.Vec2, distance float32) p.Vec2 {
		t.Helper()
		for _, d := range dirs {
			q := origin.Add(d.Mul(distance))
			if legal(q) && w.Dungeon.LineClear(origin, q) {
				return q
			}
		}
		t.Fatal("no distant clear point", origin, distance)
		return p.Vec2{}
	}
	for _, h := range w.Players {
		place(h, farPoint(boss.Position, 9))
	}
	glide := advance(func(v p.Snapshot) bool { return v.Lich.Phase == 1 && v.Lich.Action == p.LichGlide })
	g := *glide.Lich
	length := g.Origin.Distance(g.Target)
	if length < 1 || length > config.LichGlideDistance+.02 || w.Dungeon.GroundReach(final.ID, g.Origin, g.Target.Sub(g.Origin), length)+.002 < length {
		t.Fatal("invalid glide corridor", g)
	}
	if g.Immune {
		t.Fatal("ordinary movement creates immunity")
	}
	for _, h := range w.Players {
		h.InvulnerableUntil = 0
	}
	hpGlide := map[*simulation.Player]float32{}
	for _, h := range w.Players {
		hpGlide[h] = h.Resources.HP
	}
	reconnectAt := g.Start + (g.End-g.Start)/2
	var walked float32
	prior := boss.Position
	for w.Tick < g.End {
		w.Step(config.FixedDelta)
		expected := g.Origin.Add(g.Target.Sub(g.Origin).Mul(config.LichGlideProgress(float64(w.Tick-g.Start), float64(g.End-g.Start))))
		if boss.Position.Distance(expected) > .035 || !w.Dungeon.CanOccupy(boss.Position, boss.Radius) || boss.RoomID != final.ID {
			t.Fatal("glide snapped or crossed wall", w.Tick, boss.Position, expected)
		}
		moved := boss.Position.Distance(prior)
		if moved > .40 {
			t.Fatal("glide implemented as tiny teleports", moved)
		}
		walked += moved
		prior = boss.Position
		for h, hp := range hpGlide {
			if h.Resources.HP != hp {
				t.Fatal("glide itself damaged hero")
			}
		}
		if w.Tick == reconnectAt {
			v := room.snapshot()
			inspect(v)
			rejoin(&peer, p.Guardian, v)
		}
	}
	if boss.Position.Distance(g.Target) > .035 || math.Abs(float64(walked-length)) > .05 {
		t.Fatal("glide did not reach committed endpoint", walked, length)
	}
	protect()
	// Force the first Hand to have an open long direction by presenting all
	// actors at an actual clear point; the AI still selects/locks its own path.
	for _, h := range w.Players {
		place(h, farPoint(boss.Position, 7))
	}
	handCue := advance(func(v p.Snapshot) bool { return v.Lich.Hand != nil && v.Tick < v.Lich.Hand.Release })
	hand := *handCue.Lich.Hand
	vector := hand.Target.Sub(hand.Origin)
	handLen := vector.Length()
	axis := vector.Normalize()
	if handLen < 4.5 || hand.Release <= hand.Start || hand.Finish <= hand.Release || hand.End <= hand.Finish || w.Dungeon.GroundReach(final.ID, hand.Origin, axis, handLen)+.01 < handLen {
		t.Fatal("bad or unclipped hand corridor", hand, handLen)
	}
	for i := range 31 {
		q := hand.Origin.Add(vector.Mul(float32(i) / 30))
		if !final.Bounds.Contains(q) || w.Dungeon.FindRoom(q) != final.ID || !w.Dungeon.CanOccupy(q, config.LichGraspRadius) {
			t.Fatal("hand body crosses solid wall/prop", q, hand)
		}
	}
	inspect(handCue)
	near, far, miss := w.Players[peer.PlayerID()], w.Players[host.PlayerID()], w.Players[other.PlayerID()]
	nr := min(float32(2.8), handLen*.40)
	fr := handLen - .5
	nearPos, farPos := hand.Origin.Add(axis.Mul(nr)), hand.Origin.Add(axis.Mul(fr))
	place(near, nearPos)
	place(far, farPos)
	// Dodge through a genuine input/action during the visible windup.
	// Choose a legal lateral exit; collision clipping can shorten a dash,
	// but its actual final point must be outside the damaging corridor.
	hands := handCue.Lich.Hands
	if len(hands) == 0 {
		t.Fatal("primary Hand not in advertised lane list")
	}
	laneGap := func(pos p.Vec2) float32 {
		gap := float32(1e6)
		for _, h := range hands {
			v := h.Target.Sub(h.Origin)
			u := max(float32(0), min(1, pos.Sub(h.Origin).Dot(v)/max(.001, v.Dot(v))))
			gap = min(gap, pos.Distance(h.Origin.Add(v.Mul(u))))
		}
		return gap
	}
	var center, exitDir p.Vec2
	for _, f := range []float32{.6, .4, .7, .5, .3, .8} {
		c := hand.Origin.Add(axis.Mul(handLen * f))
		if !legal(c) {
			continue
		}
		for _, side := range append([]p.Vec2{axis.Perp(), axis.Perp().Mul(-1)}, dirs...) {
			q := w.Dungeon.Move(c, side.Mul(config.DashDistance), config.PlayerRadius)
			if legal(q) && c.Distance(q) > 2 && laneGap(q) > config.LichGraspRadius+config.PlayerRadius+.4 {
				center, exitDir = c, side
				break
			}
		}
		if exitDir != (p.Vec2{}) {
			break
		}
	}
	if exitDir == (p.Vec2{}) {
		t.Fatal("no legal Hand dodge fixture")
	}
	place(miss, center)
	input(other, miss, exitDir, exitDir)
	action(other, miss, p.Action{Kind: p.ActionDash})
	if miss.DashCooldown <= 0 || laneGap(miss.Position) <= config.LichGraspRadius+config.PlayerRadius+.4 {
		t.Fatal("real dash did not exit all Hand corridors", miss.Position, hands)
	}
	input(other, miss, p.Vec2{}, exitDir)
	// Remove unrelated residual bolts from the setup, not the actual hand.
	clear(w.Projectiles)
	for w.Tick+1 < hand.Release {
		w.Step(config.FixedDelta)
	}
	nearHP, farHP, missHP := near.Resources.HP, far.Resources.HP, miss.Resources.HP
	for _, h := range []*simulation.Player{near, far, miss} {
		h.InvulnerableUntil = 0
	}
	var hitTick uint64
	for w.Tick < hand.Finish && near.Resources.HP == nearHP {
		w.Step(config.FixedDelta)
		if far.Resources.HP != farHP || miss.Resources.HP != missHP {
			t.Fatal("Hand hit off path or far target before near")
		}
	}
	if near.Resources.HP >= nearHP {
		t.Fatal("Hand did not contact path")
	}
	hitTick = w.Tick
	damage := nearHP - near.Resources.HP
	if math.Abs(float64(damage-config.LichGraspDamage)) > .02 || near.StunnedUntil > w.Time || near.RootedUntil > w.Time || near.SlowUntil > w.Time {
		t.Fatal("unexpected Hand damage/control", damage, near.StunnedUntil, near.RootedUntil, near.SlowUntil)
	}
	if hitTick < hand.Release || hitTick > hand.Finish {
		t.Fatal("Hand hurt outside locked timing", hand, hitTick)
	}
	if v := room.snapshot(); v.Lich.Hand == nil || *v.Lich.Hand != hand {
		t.Fatal("Hand retargeted to chase moving victim", v.Lich.Hand, hand)
	}
	hitState := room.snapshot()
	var physicalContact p.HitEffect
	for _, hit := range hitState.Hits {
		if hit.TargetID == near.ID && hit.Tick == hitTick && math.Abs(float64(hit.Damage-config.LichGraspDamage)) < .02 {
			physicalContact = hit
			break
		}
	}
	contactTime := float64(physicalContact.Tick) - float64(physicalContact.BossLead)
	handAt := config.LichHandPosition(&hand, contactTime)
	if physicalContact.ID == 0 || !physicalContact.Boss || physicalContact.BossLead < 0 || physicalContact.BossLead > 1 || physicalContact.Position.Distance(handAt) > config.LichGraspRadius+config.PlayerRadius+.035 {
		t.Fatal("Hand feedback occurred off physical contact", physicalContact, handAt)
	}
	inspect(hitState)
	near = rejoin(&peer, p.Guardian, hitState)
	hitHP := near.Resources.HP
	// Put the already-hit returning player farther up the SAME valid path.
	// This is a geometric test placement, not a second fabricated cast.
	place(near, hand.Origin.Add(axis.Mul(fr-.3)))
	var farTick uint64
	for w.Tick < hand.Finish {
		w.Step(config.FixedDelta)
		if near.Resources.HP != hitHP || miss.Resources.HP != missHP {
			t.Fatal("same Hand hit twice on reconnect or hit off-path target", w.Tick, near.Resources.HP, miss.Resources.HP)
		}
		if far.Resources.HP < farHP && farTick == 0 {
			farTick = w.Tick
		}
	}
	if farTick <= hitTick || math.Abs(float64(farHP-far.Resources.HP-damage)) > .05 {
		t.Fatal("Hand did not make ordered one-hit contacts", hitTick, farTick, farHP, far.Resources.HP)
	}
	for w.Tick < hand.End {
		w.Step(config.FixedDelta)
		if near.Resources.HP != hitHP || far.Resources.HP != farHP-damage || miss.Resources.HP != missHP {
			t.Fatal("harmless Hand fade dealt damage")
		}
	}
	protect()
	if q := room.snapshot().Lich.Hand; q != nil && q.Start == hand.Start && q.End <= w.Tick {
		t.Fatal("Hand echo never expired", q)
	}
	// Actual phase-II shield setup. Clear the wards in this test fixture so
	// their ordinary projectiles cannot be confused with the tether contact.
	boss.HP = boss.MaxHP * (config.LichSecond + config.LichThird) / 2
	w.Step(config.FixedDelta)
	shield := advance(func(v p.Snapshot) bool { return v.Lich.Phase == 2 && v.Lich.Immune })
	if shield.Lich.Thread != nil {
		t.Fatal("Thread overlaps active crystal shield")
	}
	for range 210 {
		w.Step(config.FixedDelta)
		phase2 := room.snapshot()
		if phase2.Lich == nil || !phase2.Lich.Immune || phase2.Lich.Thread != nil {
			t.Fatal("shielded phase published a simultaneous Thread", phase2.Lich)
		}
		for _, e := range phase2.Enemies {
			if !e.Dead && e.Kind == p.LichAnchor {
				t.Fatal("hidden anchor spawned under crystal shield", e)
			}
		}
	}
	// Only the setup removes existing other enemies. The new anchor later
	// receives damage exclusively through real skill/basic attacks.
	for _, e := range w.Enemies {
		if e.ID != boss.ID {
			e.Dead = true
			e.HP = 0
		}
	}
	w.Step(config.FixedDelta)
	threadCue := advance(func(v p.Snapshot) bool {
		if v.Lich.Immune && v.Lich.Thread != nil {
			t.Fatal("shielded Thread after crystal removal", v.Lich)
		}
		return !v.Lich.Immune && v.Lich.Thread != nil && v.Lich.Thread.Anchor != 0 && v.Tick < v.Lich.Thread.Active
	})
	thread := *threadCue.Lich.Thread
	anchor := w.Enemies[thread.Anchor]
	if anchor == nil || anchor.Dead || anchor.Kind != p.LichAnchor || anchor.Position != thread.Position || anchor.HP != anchor.MaxHP || anchor.HP != config.LichAnchorHP || anchor.Radius != config.LichAnchorRadius || thread.Active <= thread.Start || thread.End <= thread.Active {
		t.Fatal("thread is not a real attackable anchor", thread, anchor)
	}
	inspect(threadCue)
	anchorOrigin := anchor.Position
	for w.Tick+1 < thread.Active {
		w.Step(config.FixedDelta)
	}
	clear(w.Projectiles)
	near = w.Players[peer.PlayerID()]
	far = w.Players[host.PlayerID()]
	miss = w.Players[other.PlayerID()]
	beam := boss.Position.Sub(thread.Position).Normalize()
	midpoint := thread.Position.Add(boss.Position.Sub(thread.Position).Mul(.5))
	off := midpoint.Add(beam.Perp().Mul(2.5))
	if !legal(off) {
		off = midpoint.Sub(beam.Perp().Mul(2.5))
	}
	place(near, midpoint)
	place(miss, off)
	nearHP, missHP = near.Resources.HP, miss.Resources.HP
	near.InvulnerableUntil, miss.InvulnerableUntil = 0, 0
	for w.Tick < thread.Active+8 && near.Resources.HP == nearHP {
		w.Step(config.FixedDelta)
	}
	if math.Abs(float64(nearHP-near.Resources.HP-config.LichThreadDamage)) > .02 || miss.Resources.HP != missHP || near.StunnedUntil > w.Time || near.RootedUntil > w.Time || near.SlowUntil > w.Time {
		t.Fatal("Thread failed moving beam hit/miss or added control", near.Resources.HP, miss.Resources.HP, thread)
	}
	tetherHitHP := near.Resources.HP
	activeThread := room.snapshot()
	inspect(activeThread)
	near = rejoin(&peer, p.Guardian, activeThread)
	// The tether moves with the Lich, not as a pre-baked ground line. Repeat
	// a legal crossing after reconnect; it must not deal another hit.
	baseBoss := boss.Position
	var threadTravel float32
	for range 8 {
		newMid := thread.Position.Add(boss.Position.Sub(thread.Position).Mul(.5))
		place(near, newMid)
		before := boss.Position
		w.Step(config.FixedDelta)
		threadTravel += before.Distance(boss.Position)
		d := boss.Position.Sub(anchorOrigin)
		if before.Distance(boss.Position) > .65 || w.Dungeon.GroundReach(final.ID, anchorOrigin, d, d.Length())+.002 < d.Length() {
			t.Fatal("beam/gliding caster snapped through wall", before, boss.Position, anchorOrigin)
		}
		if near.Resources.HP != tetherHitHP || anchor.Position != anchorOrigin || !w.Dungeon.CanOccupy(boss.Position, boss.Radius) {
			t.Fatal("tether repeated or moved illegal endpoint", near.Resources.HP, tetherHitHP, boss.Position, anchor.Position)
		}
	}
	if threadTravel < .08 || boss.Position.Distance(baseBoss) < .08 {
		t.Fatal("beam caster is not actually moving", baseBoss, boss.Position)
	}
	// Kill the fully healthy physical anchor with a real Power Shot + basic.
	// The hero has an ordinary discovered skill, no damage/stat cheats.
	protect()
	var attackPos p.Vec2
	found := false
	for _, dir := range dirs {
		q := anchor.Position.Add(dir.Mul(2))
		if legal(q) && w.Dungeon.LineClear(q, anchor.Position) && boss.Position.Distance(q) > 1.8 {
			attackPos = q
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no legal physical attack position")
	}
	place(far, attackPos)
	aim := anchor.Position.Sub(far.Position).Normalize()
	aim = anchor.Position.Sub(far.Position.Add(aim.Perp().Mul(-config.BowSide))).Normalize()
	input(host, far, p.Vec2{}, aim)
	beforeHP := anchor.HP
	action(host, far, p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, HasAim: true, AimPoint: far.Position.Add(aim.Mul(2))})
	for n := 0; n < 20 && !anchor.Dead && anchor.HP == beforeHP; n++ {
		w.Step(config.FixedDelta)
	}
	if anchor.Dead || anchor.HP >= beforeHP || anchor.Position != anchorOrigin {
		t.Fatal("real Power Shot didn't damage anchored entity correctly", anchor, beforeHP)
	}
	action(host, far, p.Action{Kind: p.ActionAttack})
	for n := 0; n < 32 && !anchor.Dead; n++ {
		w.Step(config.FixedDelta)
	}
	afterBreak := room.snapshot()
	if !anchor.Dead || w.Tick >= thread.End || afterBreak.Lich == nil || afterBreak.Lich.Thread != nil && afterBreak.Lich.Thread.End > w.Tick {
		t.Fatal("real anchor death didn't immediately stop active tether", anchor, thread, afterBreak.Lich)
	}
	if afterBreak.Lich.Action != p.LichRecover || afterBreak.Lich.LastAction != p.LichThread || afterBreak.Lich.End-w.Tick != config.LichThreadBreakRecover {
		t.Fatal("break did not grant exact recovery window", afterBreak.Lich, w.Tick)
	}
	inspect(afterBreak)
	postBreakMid := anchorOrigin.Add(boss.Position.Sub(anchorOrigin).Mul(.5))
	place(miss, postBreakMid)
	miss.InvulnerableUntil = 0
	beforeBreakHP := miss.Resources.HP
	w.Step(config.FixedDelta)
	if miss.Resources.HP != beforeBreakHP {
		t.Fatal("severed beam hit on subsequent tick")
	}
	protect()
	// Repeat actual scheduled cast and finish the boss during its active
	// tether. Both the anchor and dangerous beam must leave the arena at once.
	severed := advance(func(v p.Snapshot) bool {
		return v.Lich.Thread != nil && v.Lich.Thread.Anchor != thread.Anchor && v.Lich.Thread.Active <= v.Tick
	})
	if severed.Lich.Thread.Start < thread.Start+config.LichThreadRotationGap {
		t.Fatal("Thread recast immediately after anchor break", thread, severed.Lich.Thread)
	}
	freshAnchor := severed.Lich.Thread.Anchor
	finishMazeBossWithArrow(t, w, host.PlayerID(), boss.ID)
	for range 6 {
		w.Step(config.FixedDelta)
	}
	if !room.snapshot().Victory || room.snapshot().Defeat || room.snapshot().Lich != nil || w.Enemies[freshAnchor] != nil {
		t.Fatal("tether/anchor survived final victory", room.snapshot().Lich, w.Enemies[freshAnchor])
	}
	victories := 0
	for _, e := range w.DrainEvents() {
		if e.Kind == p.EventVictory {
			victories++
		}
	}
	if victories != 1 {
		t.Fatal("final victory not exactly once", victories)
	}
	t.Logf("glide %.2fm (%dt), hand near/far %d/%d, moving tether %.2fm tracked through reconnect and broken by real attacks", walked, g.End-g.Start, hitTick, farTick, threadTravel)
}
