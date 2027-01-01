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

// Use the actual training gallery roster in a normal multiplayer lobby,
// with a manually advanced authoritative clock. QUIC, command acceptance,
// saved-player identity and snapshot delivery remain real.
type spearQAClock struct {
	t       *testing.T
	s       *Server
	ctx     context.Context
	room    *party
	w       *simulation.World
	arena   *dungeon.Room
	clients []*Client
}

func spearQA(t *testing.T, num int, classes ...p.ClassID) *spearQAClock {
	t.Helper()
	return trainingActorClock(t, "spears", num, classes...)
}
func trainingActorClock(t *testing.T, leaf p.RoomID, num int, classes ...p.ClassID) *spearQAClock {
	t.Helper()
	q := &spearQAClock{t: t, s: NewServer("127.0.0.1:0", 15)}
	q.s.layout = dungeon.TrainingLayout(15)
	for _, r := range q.s.layout.Rooms {
		if r.ID == leaf {
			r.Spawns = r.Spawns[:num]
		}
	}
	if err := q.s.Listen(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.s.Close)
	var cancel context.CancelFunc
	q.ctx, cancel = context.WithTimeout(context.Background(), 25*time.Second)
	t.Cleanup(cancel)
	go q.s.acceptLoop(q.ctx)
	for _, class := range classes {
		q.clients = append(q.clients, q.connect(class))
	}
	q.room = q.s.membership[q.clients[0].PlayerID()]
	if err := q.clients[0].SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	q.pump(func() bool { return q.room.started })
	q.w = q.room.world
	q.arena = q.w.Dungeon.Room(leaf)
	if q.arena == nil {
		t.Fatal("missing training gallery")
	}
	q.w.Players[q.clients[0].PlayerID()].Position = q.arena.Bounds.Center().Add(p.Vec2{Y: 5})
	q.w.Step(config.FixedDelta)
	if len(q.w.Enemies) != num || q.arena.State != dungeon.RoomActive {
		t.Fatal("wrong spear roster", len(q.w.Enemies), q.arena.State)
	}
	for _, h := range q.w.Players {
		h.InvulnerableUntil = q.w.Time + 600
	}
	return q
}
func (q *spearQAClock) pump(pred func() bool) {
	q.t.Helper()
	for !pred() {
		select {
		case <-q.ctx.Done():
			q.t.Fatal("server commands timed out")
		default:
		}
		q.s.processCommands(q.ctx)
		time.Sleep(time.Millisecond)
	}
}
func (q *spearQAClock) connect(class p.ClassID) *Client {
	q.t.Helper()
	type reply struct {
		c   *Client
		err error
	}
	ready := make(chan reply, 1)
	go func() { c, e := Connect(q.ctx, q.s.Addr(), string(class), class); ready <- reply{c, e} }()
	var c *Client
	q.pump(func() bool {
		select {
		case r := <-ready:
			if r.err != nil {
				q.t.Fatal(r.err)
			}
			c = r.c
			return true
		default:
			return false
		}
	})
	q.t.Cleanup(c.Close)
	return c
}
func (q *spearQAClock) player(i int) *simulation.Player { return q.w.Players[q.clients[i].PlayerID()] }
func (q *spearQAClock) move(h *simulation.Player, pos p.Vec2) {
	q.t.Helper()
	if !q.w.Dungeon.CanOccupy(pos, config.PlayerRadius) || q.w.Dungeon.FindRoom(pos) != q.arena.ID {
		q.t.Fatal("illegal gallery fixture", pos)
	}
	h.Position, h.Input.Move, h.Velocity = pos, p.Vec2{}, p.Vec2{}
	h.RoomID = q.arena.ID
}
func (q *spearQAClock) input(i int, move, aim p.Vec2) {
	q.t.Helper()
	h := q.player(i)
	seq := h.Input.Sequence + 1
	resend := time.Time{}
	q.pump(func() bool {
		if h.Input.Sequence == seq {
			return true
		}
		if time.Now().After(resend) {
			if err := q.clients[i].SendInput(p.Input{Sequence: seq, Move: move, Aim: aim}); err != nil {
				q.t.Fatal(err)
			}
			resend = time.Now().Add(10 * time.Millisecond)
		}
		return false
	})
}
func (q *spearQAClock) action(i int, a p.Action) {
	q.t.Helper()
	h := q.player(i)
	a.Sequence = h.LastActionSequence + 1
	if err := q.clients[i].SendAction(a); err != nil {
		q.t.Fatal(err)
	}
	q.pump(func() bool { return h.LastActionSequence == a.Sequence })
}
func (q *spearQAClock) rejoin(i int, before p.Snapshot) p.Snapshot {
	q.t.Helper()
	old := q.clients[i].PlayerID()
	hero := q.player(i)
	class := hero.Class
	q.clients[i].Close()
	q.pump(func() bool { return q.w.Players[old] == nil })
	q.clients[i] = q.connect(class)
	after := waitSnapshot(q.t, q.clients[i], func(v p.Snapshot) bool { return v.RunID == before.RunID })
	if after.Tick != before.Tick || q.player(i) != hero || q.clients[i].PlayerID() == old {
		q.t.Fatal("reconnect changed identity/clock", old, q.clients[i].PlayerID(), after.Tick, before.Tick)
	}
	return after
}
func (q *spearQAClock) broadcast(v p.Snapshot, check func(p.Snapshot)) {
	q.t.Helper()
	q.s.broadcastSnapshot(q.room)
	for _, c := range q.clients {
		got := waitSnapshot(q.t, c, func(n p.Snapshot) bool { return n.Tick == v.Tick && n.RunID == v.RunID })
		check(got)
	}
}
func smallEqual(a, b float32) bool { return math.Abs(float64(a-b)) < .035 }
func shoutArea(t *testing.T, v p.Snapshot) p.Area {
	t.Helper()
	var area p.Area
	count := 0
	for _, a := range v.Areas {
		if a.Skill == p.Shout {
			area = a
			count++
		}
	}
	if count != 1 {
		t.Fatal("one Shout visual expected", count, v.Areas)
	}
	return area
}

// The visual ripple is metadata ONLY: the old stun, taunt, speed, radius,
// costs, cooldown and upgrade behavior still take effect instantly. Test
// base and all rarity upgrades, then a reliable action replay/reconnect
// during the visible .55s ring. The longer gameplay stun persists.
func TestGuardianStompShoutQUIC(t *testing.T) {
	for _, all := range []bool{false, true} {
		name := "base"
		if all {
			name = "all"
		}
		t.Run(name, func(t *testing.T) {
			q := spearQA(t, 2, p.Guardian, p.Ranger, p.Cleric)
			w := q.w
			g, ally, outsideAlly := q.player(0), q.player(1), q.player(2)
			center := q.arena.Bounds.Center()
			radius, stun, cooldown := float32(5), float32(1.5), float32(12)
			if all {
				for _, r := range config.UpgradeRarities {
					g.Upgrades[p.Upgrade{Ability: p.Shout, Rarity: r}] = true
				}
				radius, stun, cooldown = 6, 2, 10
			}
			g.Skills[p.SlotQ] = p.Shout
			var inner, outer *simulation.Enemy
			for _, e := range w.Enemies {
				if inner == nil {
					inner = e
				} else {
					outer = e
				}
			}
			if inner.ID > outer.ID {
				inner, outer = outer, inner
			}
			// Start a real spear attack before interrupting it at the aura edge.
			q.move(g, center)
			q.move(ally, center.Add(p.Vec2{X: -1.5}))
			q.move(outsideAlly, center.Add(p.Vec2{X: 1.5}))
			inner.Position = center.Add(p.Vec2{Y: 2})
			outer.Position = center.Add(p.Vec2{X: 7.5})
			for range 120 {
				w.Step(config.FixedDelta)
				_, n := config.SpearTiming(inner.State)
				if n > 0 {
					break
				}
			}
			if _, n := config.SpearTiming(inner.State); n == 0 {
				t.Fatal("test spear never started a real attack", inner.State)
			}
			q.move(g, center)
			q.move(ally, center.Add(p.Vec2{X: -radius + .06}))
			q.move(outsideAlly, center.Add(p.Vec2{Y: -radius - .12}))
			inner.Position = center.Add(p.Vec2{Y: radius - .06})
			outer.Position = center.Add(p.Vec2{X: radius + .12})
			g.Aim = p.Vec2{X: 1}
			innerHP, outerHP := inner.HP, outer.HP
			g.Resources.Mana = 39
			q.action(0, p.Action{Kind: p.ActionAbility, Slot: p.SlotQ})
			if g.Resources.Mana != 39 || g.Cooldowns[p.Shout] != 0 || inner.State == "stunned" || len(w.Snapshot().Areas) != 0 {
				t.Fatal("failed stomp consumed mana, stunned or emitted visual")
			}
			g.Resources.Mana = 100
			castTick, castTime := w.Tick, w.Time
			q.action(0, p.Action{Kind: p.ActionAbility, Slot: p.SlotQ})
			if g.Resources.Mana != 60 || !smallEqual(g.Cooldowns[p.Shout], cooldown) ||
				inner.State != "stunned" || !smallEqual(inner.StateLeft, stun) || !smallEqual(inner.TauntUntil, castTime+5) || inner.Taunter != g.ID || inner.TargetID != g.ID ||
				inner.HP != innerHP || outer.HP != outerHP || outer.State == "stunned" || outer.Taunter == g.ID ||
				!smallEqual(g.HasteUntil, castTime+4) || outsideAlly.HasteUntil > w.Time {
				t.Fatal("Shout gameplay changed", g.Resources.Mana, g.Cooldowns[p.Shout], inner, outer, g.HasteUntil, outsideAlly.HasteUntil)
			}
			if (all && !smallEqual(ally.HasteUntil, castTime+4)) || (!all && ally.HasteUntil > w.Time) {
				t.Fatal("Legendary haste changed", all, ally.HasteUntil)
			}
			first := q.room.snapshot()
			effect := shoutArea(t, first)
			if effect.Owner != g.ID || effect.CastTick != castTick || effect.Center != center || effect.Direction != g.Aim || effect.Radius != radius || !smallEqual(effect.Until, castTime+.55) {
				t.Fatal("stomp visual metadata off cast contact", effect, castTick, castTime)
			}
			check := func(s p.Snapshot, owner p.EntityID) {
				t.Helper()
				a := shoutArea(t, s)
				if a.Owner != owner || a.CastTick != effect.CastTick || a.Center != effect.Center || a.Direction != effect.Direction || a.Radius != effect.Radius || a.Until != effect.Until {
					t.Fatal("stomp state changed across QUIC", effect, a)
				}
				foundInner, foundOuter, foundCaster := false, false, false
				for _, e := range s.Enemies {
					if e.ID == inner.ID {
						foundInner = e.State == "stunned" && e.TauntUntil == inner.TauntUntil && e.TargetID == owner && e.HP == innerHP
					}
					if e.ID == outer.ID {
						foundOuter = e.State != "stunned" && e.HP == outerHP
					}
				}
				for _, h := range s.Players {
					if h.ID == owner {
						foundCaster = h.Resources.Mana == g.Resources.Mana && h.HasteUntil == g.HasteUntil
					}
				}
				if !foundInner || !foundOuter || !foundCaster {
					t.Fatal("wire stun/taunt/haste disagreement", foundInner, foundOuter, foundCaster)
				}
			}
			q.broadcast(first, func(s p.Snapshot) { check(s, g.ID) })
			resumed := q.rejoin(0, first)
			check(resumed, g.ID)
			if inner.Taunter != g.ID || inner.TargetID != g.ID || !smallEqual(inner.StateLeft, stun) || g.Resources.Mana != 60 || !smallEqual(g.Cooldowns[p.Shout], cooldown) {
				t.Fatal("reconnect modified instantaneous gameplay")
			}
			q.action(0, p.Action{Kind: p.ActionAbility, Slot: p.SlotQ})
			if g.Resources.Mana != 60 || len(w.Snapshot().Areas) != 1 || !smallEqual(inner.StateLeft, stun) {
				t.Fatal("reconnect allowed duplicate cast")
			}
			for w.Time+config.FixedDelta < effect.Until {
				w.Step(config.FixedDelta)
			}
			if a := shoutArea(t, q.room.snapshot()); a.CastTick != castTick || a.Until != effect.Until || inner.State != "stunned" {
				t.Fatal("visual expired early or stun lost")
			}
			for w.Time < effect.Until {
				w.Step(config.FixedDelta)
			}
			if inner.State != "stunned" || !smallEqual(inner.StateLeft, stun-(w.Time-castTime)) || !smallEqual(inner.TauntUntil, castTime+5) || !smallEqual(g.HasteUntil, castTime+4) {
				t.Fatal("stomp fade changed original duration")
			}
			for _, a := range w.Snapshot().Areas {
				if a.Skill == p.Shout {
					t.Fatal("stomp visual persisted after exact expiry")
				}
			}
			for w.Time <= castTime+stun+config.FixedDelta {
				w.Step(config.FixedDelta)
			}
			if inner.State == "stunned" || inner.HP != innerHP {
				t.Fatal("stun persisted beyond original duration or dealt damage")
			}
		})
	}
}
