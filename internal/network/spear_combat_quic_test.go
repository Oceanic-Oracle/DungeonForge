package network

import (
	"math"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

func spearEnemyState(t *testing.T, v p.Snapshot, id p.EntityID) p.EnemyState {
	t.Helper()
	for _, e := range v.Enemies {
		if e.ID == id {
			return e
		}
	}
	t.Fatal("missing real spearman", id)
	return p.EnemyState{}
}
func spearWireEqual(a, b p.EnemyState) bool {
	return a.ID == b.ID && a.Kind == p.Spearman && b.Kind == p.Spearman && a.State == b.State && a.PhaseTick == b.PhaseTick && a.Position == b.Position && a.Velocity == b.Velocity && a.Aim == b.Aim && a.HP == b.HP && a.Dead == b.Dead
}
func spearSegGap(pos, a, b p.Vec2) float32 {
	v := b.Sub(a)
	t := max(float32(0), min(1, pos.Sub(a).Dot(v)/max(.001, v.Dot(v))))
	return pos.Distance(a.Add(v.Mul(t)))
}

// A real server's locked spear attack, one actual visible contact, a genuine
// lateral dash and an off-axis miss. The already-hit hero reconnects while
// the same weapon action is active and crosses its still-dangerous path;
// that same blade must not charge the hero twice.
func TestSpearmanLockedContactAndDodgeQUIC(t *testing.T) {
	q := spearQA(t, 1, p.Guardian, p.Ranger, p.Cleric)
	w := q.w
	var e *simulation.Enemy
	for _, enemy := range w.Enemies {
		e = enemy
	}
	center := q.arena.Bounds.Center()
	g, miss, dodge := q.player(0), q.player(1), q.player(2)
	e.Position = center
	q.move(g, center.Add(p.Vec2{Y: 2.25}))
	q.move(miss, center.Add(p.Vec2{X: 7}))
	q.move(dodge, center.Add(p.Vec2{X: -7}))
	for range 180 {
		w.Step(config.FixedDelta)
		_, active := config.SpearTiming(e.State)
		if active > 0 {
			break
		}
	}
	state, start := e.State, e.PhaseTick
	wind, ticks := config.SpearTiming(state)
	if ticks == 0 || state == "brace" || e.StrikeDirection == (p.Vec2{}) {
		t.Fatal("expected actual offensive spear cue", state, e.StrikeDirection)
	}
	origin, dir := e.Position, e.StrikeDirection.Normalize()
	lock := q.room.snapshot()
	locked := spearEnemyState(t, lock, e.ID)
	q.broadcast(lock, func(v p.Snapshot) {
		got := spearEnemyState(t, v, e.ID)
		if !spearWireEqual(locked, got) {
			t.Fatal("spear locked cue differs across QUIC", locked, got)
		}
	})
	// Stationary victim sits near the first visible blade point; the far hero
	// remains well outside the shaft/arc, while the third hero sidesteps/dashes
	// out of the committed direction before the weapon releases.
	tip0 := config.SpearTip(state, dir, float32(wind))
	contactDist := max(float32(1.25), tip0.Length()+.27)
	if state == "sweep" {
		dir = tip0.Normalize()
	}
	q.move(g, origin.Add(dir.Mul(contactDist)))
	off := origin.Add(dir.Perp().Mul(4.0))
	if !q.w.Dungeon.CanOccupy(off, config.PlayerRadius) {
		off = origin.Sub(dir.Perp().Mul(4))
	}
	q.move(miss, off)
	dodgingAt := origin.Add(e.StrikeDirection.Normalize().Mul(2.5))
	q.move(dodge, dodgingAt)
	lateral := e.StrikeDirection.Normalize().Perp()
	if !q.w.Dungeon.CanOccupy(dodgingAt.Add(lateral.Mul(3.2)), config.PlayerRadius) {
		lateral = lateral.Mul(-1)
	}
	q.input(2, lateral, lateral)
	q.action(2, p.Action{Kind: p.ActionDash})
	if dodge.DashCooldown <= 0 || dodge.Position.Distance(dodgingAt) < 2.9 {
		t.Fatal("real dash didn't leave locked spear direction", dodgingAt, dodge.Position)
	}
	q.input(2, p.Vec2{}, lateral)
	hp, missHP, dodgeHP := g.Resources.HP, miss.Resources.HP, dodge.Resources.HP
	for _, h := range []*simulation.Player{g, miss, dodge} {
		h.InvulnerableUntil = 0
	}
	priorRoot := e.Position
	for w.Tick < start+uint64(wind+ticks) && g.Resources.HP == hp {
		priorRoot = e.Position
		w.Step(config.FixedDelta)
		if w.Tick < start+uint64(wind) && (g.Resources.HP != hp || miss.Resources.HP != missHP || dodge.Resources.HP != dodgeHP) {
			t.Fatal("spear hit during windup", state, w.Tick, start, wind)
		}
		if miss.Resources.HP != missHP || dodge.Resources.HP != dodgeHP {
			t.Fatal("locked spear followed sidestep or hit off-axis", state, w.Tick, miss.Resources.HP, dodge.Resources.HP)
		}
		if w.Tick < start+uint64(wind+ticks) && e.State == state && e.StrikeDirection != locked.Aim.Sub(locked.Position).Normalize() && e.StrikeDirection.Distance(locked.Aim.Sub(locked.Position).Normalize()) > .002 {
			t.Fatal("spear retargeted mid-attack")
		}
	}
	if math.Abs(float64(hp-g.Resources.HP-e.Damage)) > .05 {
		t.Fatal("wrong real spear contact", state, w.Tick, hp, g.Resources.HP, e.Position, g.Position)
	}
	contact := w.Tick
	if contact < start+uint64(wind) || contact >= start+uint64(wind+ticks) {
		t.Fatal("damage outside active spear window", contact, start, wind, ticks)
	}
	// Check the actual finite visible blade at the confirmed fractional
	// contact, not the entire shaft or the union of two different times.
	var impact p.HitEffect
	for _, h := range q.room.snapshot().Hits {
		if h.TargetID == g.ID && h.Tick == contact && math.Abs(float64(h.Damage-e.Damage)) < .035 {
			impact = h
			break
		}
	}
	age := float32(contact-start) - impact.BossLead
	root := priorRoot.Add(e.Position.Sub(priorRoot).Mul(1 - impact.BossLead))
	offset := config.SpearTip(state, e.StrikeDirection, age)
	base, tip := root.Add(config.SpearBladeBase(state, offset)), root.Add(offset)
	if impact.ID == 0 || !impact.Boss || impact.BossLead < 0 || impact.BossLead > 1 || spearSegGap(impact.Position, base, tip) > config.SpearWidth+config.PlayerRadius+.06 {
		t.Fatal("timed damage detached from finite visible blade", impact, state, base, tip)
	}
	if !q.w.Dungeon.CanOccupy(e.Position, e.Radius) || q.w.Dungeon.FindRoom(e.Position) != q.arena.ID {
		t.Fatal("committed attack crossed wall")
	}
	// Actual snapshot owner continuity while the same attack is still alive.
	hit := q.room.snapshot()
	v := spearEnemyState(t, hit, e.ID)
	q.broadcast(hit, func(n p.Snapshot) {
		if got := spearEnemyState(t, n, e.ID); !spearWireEqual(v, got) {
			t.Fatal("hit snapshot weapon state mismatch", v, got)
		}
		found := false
		for _, h := range n.Hits {
			if h.ID == impact.ID && h.Tick == impact.Tick && h.BossLead == impact.BossLead && h.Position == impact.Position && h.TargetID == impact.TargetID && h.Damage == impact.Damage && h.Boss {
				found = true
			}
		}
		if !found {
			t.Fatal("confirmed fractional blade hit missing on client", impact)
		}
	})
	after := q.rejoin(0, hit)
	if got := spearEnemyState(t, after, e.ID); !spearWireEqual(v, got) {
		t.Fatal("reconnect restarted committed attack", v, got)
	}
	g = q.player(0)
	afterHP := g.Resources.HP
	// Force another legitimate intersection with the still-moving blade
	// without creating a new attack. Already-hit identity is the guard.
	if contact+1 < start+uint64(wind+ticks) {
		ageNow := float32(contact - start)
		step := config.SpearAdvance(state, ageNow+1) - config.SpearAdvance(state, ageNow)
		next := e.Position.Add(e.StrikeDirection.Mul(step)).Add(config.SpearTip(state, e.StrikeDirection, ageNow+1).Mul(.96))
		if q.w.Dungeon.CanOccupy(next, config.PlayerRadius) && q.w.Dungeon.FindRoom(next) == q.arena.ID {
			q.move(g, next)
		}
	}
	crossed := false
	for w.Tick+1 < start+uint64(wind+ticks) {
		w.Step(config.FixedDelta)
		tip := config.SpearTip(state, e.StrikeDirection, float32(w.Tick-start))
		if spearSegGap(g.Position, e.Position.Add(config.SpearBladeBase(state, tip)), e.Position.Add(tip)) <= config.SpearWidth+config.PlayerRadius {
			crossed = true
		}
		if g.Resources.HP != afterHP || miss.Resources.HP != missHP || dodge.Resources.HP != dodgeHP {
			t.Fatal("same spear action caused a duplicate/contact off-path after reconnect", state, w.Tick)
		}
	}
	if !crossed {
		t.Fatal("rejoined hero did not encounter the same still-active blade in this fixture")
	}
	t.Logf("%s real contact tick%v/%v, side dash missed and reconnect retained one-hit cap", state, contact, start)
}

// Two real spearmen focus one stationary target, and neither is allowed
// to smother the same hero with overlapping committed attack windows.
// Their actual positioning and future attacks must not freeze indefinitely.
func TestSpearmanPairSpacingQUIC(t *testing.T) {
	q := spearQA(t, 2, p.Guardian, p.Ranger)
	w := q.w
	var a, b *simulation.Enemy
	for _, e := range w.Enemies {
		if a == nil {
			a = e
		} else {
			b = e
		}
	}
	if a.ID > b.ID {
		a, b = b, a
	}
	center := q.arena.Bounds.Center()
	g, observer := q.player(0), q.player(1)
	q.move(g, center.Add(p.Vec2{Y: 2.4}))
	q.move(observer, center.Add(p.Vec2{Y: -7.5}))
	a.Position = center.Add(p.Vec2{X: -1.3})
	b.Position = center.Add(p.Vec2{X: 1.3})
	for _, e := range []*simulation.Enemy{a, b} {
		e.Threat[g.ID] = 10000
	}
	last := map[p.EntityID]uint64{}
	starts := map[p.EntityID]int{}
	var reposition float32
	var sawWire bool
	var prevFinish uint64
	var prevActor, prevTarget p.EntityID
	for range 360 {
		a0, b0 := a.Position, b.Position
		w.Step(config.FixedDelta)
		aa, an := config.SpearTiming(a.State)
		ba, bn := config.SpearTiming(b.State)
		ageA, ageB := int(w.Tick-a.PhaseTick), int(w.Tick-b.PhaseTick)
		if an > 0 && bn > 0 && ageA < aa+an && ageB < ba+bn && a.TargetID == b.TargetID {
			t.Fatal("both spearmen committed overlapping attacks at same hero", a.State, b.State, w.Tick)
		}
		if aa > 0 && an > 0 && ageA < aa+an && bn == 0 {
			reposition += b.Position.Distance(b0)
		}
		if ba > 0 && bn > 0 && ageB < ba+bn && an == 0 {
			reposition += a.Position.Distance(a0)
		}
		if !q.w.Dungeon.CanOccupy(a.Position, a.Radius) || !q.w.Dungeon.CanOccupy(b.Position, b.Radius) ||
			q.w.Dungeon.FindRoom(a.Position) != q.arena.ID || q.w.Dungeon.FindRoom(b.Position) != q.arena.ID || a.Position.Distance(b.Position) < a.Radius+b.Radius-.12 {
			t.Fatal("pair crossed wall or collapsed into one actor", a.Position, b.Position)
		}
		for _, e := range []*simulation.Enemy{a, b} {
			_, n := config.SpearTiming(e.State)
			if n > 0 && (starts[e.ID] == 0 || last[e.ID] != e.PhaseTick) {
				w0, n0 := config.SpearTiming(e.State)
				if prevActor != 0 && e.ID != prevActor && e.TargetID == prevTarget && e.PhaseTick < prevFinish+config.SpearPairGap {
					t.Fatal("pair skipped committed recovery gap", prevActor, prevFinish, e.ID, e.PhaseTick)
				}
				prevActor, prevTarget, prevFinish = e.ID, e.TargetID, e.PhaseTick+uint64(w0+n0)
				starts[e.ID]++
				last[e.ID] = e.PhaseTick
			}
		}
		if !sawWire && starts[a.ID] > 0 && starts[b.ID] > 0 && (an > 0 || bn > 0) {
			v := q.room.snapshot()
			as, bs := spearEnemyState(t, v, a.ID), spearEnemyState(t, v, b.ID)
			q.broadcast(v, func(n p.Snapshot) {
				if !spearWireEqual(as, spearEnemyState(t, n, a.ID)) || !spearWireEqual(bs, spearEnemyState(t, n, b.ID)) {
					t.Fatal("pair wire role/aim state mismatch")
				}
			})
			resumed := q.rejoin(1, v)
			if !spearWireEqual(as, spearEnemyState(t, resumed, a.ID)) || !spearWireEqual(bs, spearEnemyState(t, resumed, b.ID)) {
				t.Fatal("reconnect changed pair attack staggering")
			}
			sawWire = true
		}
	}
	if starts[a.ID] < 2 || starts[b.ID] < 2 || reposition < 1.0 || !sawWire {
		t.Fatal("pair froze or one actor hogged every attack", starts, reposition, sawWire)
	}
	t.Logf("pair attack starts %v, waiting partner moved %.2fm during mate's attacks", starts, reposition)
}
