package simulation

import (
	"math"
	"testing"

	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestLichGrasp46dLockedContact(t *testing.T) {
	for _, phase := range []int{1, 3} {
		w := lichFixture(t, phase, p.Guardian, p.Ranger, p.Cleric)
		l := w.lich
		hero, dodge, grace := w.Players[1], w.Players[2], w.Players[3]
		if !w.lichBeginUnique(p.LichGrasp, hero) {
			t.Fatal("missing grasp plan", phase)
		}
		hand := *l.Hand
		axis := hand.Target.Sub(hand.Origin).Normalize()
		middle := lichLerp(hand.Origin, hand.Target, .45)
		if hand.Release-hand.Start != config.LichGraspWindupTicks(phase) || hand.Finish-hand.Release != config.LichGraspTravel || hand.End-hand.Finish != config.LichGraspFade || hand.Origin.Sub(hero.Position).Dot(hero.Position.Sub(l.boss.Position)) <= 0 {
			t.Fatal("bad locked behind-target cue", hand)
		}
		// The hero moves AFTER the cue, but this cast retains its original path.
		hero.Position = middle
		dodge.Position = middle.Add(axis.Perp().Mul(config.LichGraspLaneSpacing * .5)) // genuine safe gap between parallel lanes
		grace.Position = middle
		hp, dodgeHP, graceHP := hero.Resources.HP, dodge.Resources.HP, grace.Resources.HP
		kingSteps(w, int(hand.Release-w.Tick)-1)
		if hero.Resources.HP != hp || dodge.Resources.HP != dodgeHP || grace.Resources.HP != graceHP || *l.Hand != hand {
			t.Fatal("windup damage or tracking")
		}
		grace.InvulnerableUntil = w.Time + 2
		for w.Tick < hand.Finish && hero.Resources.HP == hp {
			w.Step(config.FixedDelta)
		}
		if hp-hero.Resources.HP != config.LichGraspDamage || dodge.Resources.HP != dodgeHP || grace.Resources.HP != graceHP || !l.unique.handHit[hero] || !l.unique.handHit[grace] {
			t.Fatal("incorrect physical hand contact", hero.Resources.HP, dodge.Resources.HP, grace.Resources.HP, l.unique.handHit)
		}
		name, class := hero.Name, hero.Class
		w.RemovePlayer(hero.ID)
		if err := w.AddPlayer(19, name, class); err != nil {
			t.Fatal(err)
		}
		if w.Players[19] != hero || !l.unique.handHit[hero] {
			t.Fatal("reconnect reset physical contact ledger")
		}
		// Even a second encounter with the same moving hand cannot deal damage
		// again; the invulnerability crossing is consumed too, not deferred.
		hero.Position, grace.Position = hand.Target, hand.Target
		grace.InvulnerableUntil = 0
		hp = hero.Resources.HP
		kingSteps(w, int(hand.Finish-w.Tick))
		if hero.Resources.HP != hp || grace.Resources.HP != graceHP || dodge.Resources.HP != dodgeHP || l.Action != p.LichRecover || l.LastAction != p.LichGrasp || l.Hand == nil {
			t.Fatal("repeat hit, ignored dodge or bad end")
		}
		kingSteps(w, int(hand.End-w.Tick))
		if l.Hand != nil || len(l.Hands) != 0 || w.Snapshot().Lich.Hand != nil {
			t.Fatal("expired hand persisted")
		}
	}
}

func TestLichGrasp46dSweptAndWall(t *testing.T) {
	w := lichFixture(t, 1, p.Ranger)
	l := w.lich
	h := w.Players[1]
	if !w.lichBeginUnique(p.LichGrasp, h) {
		t.Fatal("missing hand")
	}
	s := l.Hand
	w.Tick = s.Release + 10
	w.Time = float32(w.Tick) / p.TickRate
	a, b := config.LichHandPosition(s, float64(w.Tick)-1), config.LichHandPosition(s, float64(w.Tick))
	mid := lichLerp(a, b, .5)
	across := b.Sub(a).Normalize().Perp()
	// Both endpoint samples miss: the same-time sweep intersects halfway.
	from, to := mid.Add(across.Mul(-config.LichGraspLaneSpacing*.5)), mid.Add(across.Mul(config.LichGraspLaneSpacing*.5))
	h.Position = to
	hp := h.Resources.HP
	if from.Distance(a) < config.LichGraspRadius+config.PlayerRadius || to.Distance(b) < config.LichGraspRadius+config.PlayerRadius {
		t.Fatal("bad crossing fixture")
	}
	w.lichTickUnique(map[*Player]p.Vec2{h: from})
	if hp-h.Resources.HP != config.LichGraspDamage || !l.unique.handHit[h] {
		t.Fatal("missed swept contact")
	}
	marked := false
	for _, effect := range w.HitEffects {
		if effect.TargetID == h.ID && effect.Boss && effect.BossLead > 0 && effect.BossLead < 1 {
			marked = true
		}
	}
	if !marked {
		t.Fatal("damage not aligned to physical sub-tick contact")
	}
	// New solid obstruction invalidates the previously locked lane. Do not
	// clip the renderer's advertised path after release and still harm a hero.
	w = lichFixture(t, 1, p.Ranger)
	l = w.lich
	h = w.Players[1]
	if !w.lichBeginUnique(p.LichGrasp, h) {
		t.Fatal("missing blocked test plan")
	}
	s = l.Hand
	w.Tick = s.Release + 10
	w.Time = float32(w.Tick) / p.TickRate
	a, b = config.LichHandPosition(s, float64(w.Tick)-1), config.LichHandPosition(s, float64(w.Tick))
	mid = lichLerp(a, b, .5)
	w.Dungeon.Props = append(w.Dungeon.Props, d.Prop{Kind: d.Brazier, Position: mid, Radius: .1})
	h.Position = b.Add(b.Sub(a).Normalize().Mul(.4))
	hp = h.Resources.HP
	w.lichTickUnique(nil)
	if h.Resources.HP != hp || l.Hand != nil || l.Action != p.LichRecover {
		t.Fatal("hand crossed physical obstruction")
	}
}

func TestLichThread46dSameTimeFiniteBeam(t *testing.T) {
	q := p.Vec2{}
	a, b := p.Vec2{X: 4, Y: -3}, p.Vec2{X: 4, Y: 3}
	clear := func(_ float32, _, _ p.Vec2) bool { return true }
	for _, tc := range []struct {
		name       string
		from, to   p.Vec2
		hit        bool
		obstructed bool
	}{
		{"between snapshots", p.Vec2{X: 2}, p.Vec2{X: 2}, true, false},
		{"asynchronous union false positive", p.Vec2{X: 2, Y: 1}, p.Vec2{X: 2, Y: 4}, false, false},
		{"finite endpoint", p.Vec2{X: 6}, p.Vec2{X: 6}, false, false},
		{"blocked at actual contact", p.Vec2{X: 2}, p.Vec2{X: 2}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := clear
			if tc.obstructed {
				check = func(_ float32, _, _ p.Vec2) bool { return false }
			}
			tau, point, hit := movingThreadContact(q, a, b, tc.from, tc.to, .3, check)
			if hit != tc.hit {
				t.Fatal(tau, point, hit)
			}
			if hit && (tau <= 0 || tau >= 1 || point.Distance(lichLerp(tc.from, tc.to, tau)) > .3) {
				t.Fatal("nonphysical contact", tau, point)
			}
		})
	}
}

func TestLichThread46dAnchorArcBreakAndReconnect(t *testing.T) {
	for _, phase := range []int{2, 3} {
		w := lichFixture(t, phase, p.Ranger, p.Guardian)
		l := w.lich
		h, safe := w.Players[1], w.Players[2]
		if !w.lichBeginUnique(p.LichThread, h) {
			t.Fatal("missing thread plan", phase)
		}
		state := *l.Thread
		anchor := w.Enemies[state.Anchor]
		start := l.boss.Position
		if anchor == nil || anchor.Kind != p.LichAnchor || anchor.MaxHP != config.LichAnchorHP || anchor.Radius != config.LichAnchorRadius || !anchor.targetable() || state.Active-state.Start != config.LichThreadWindupTicks(phase) || state.End-state.Active != config.LichThreadTravel || state.Position != anchor.Position || w.Snapshot().Lich.Thread.Anchor != anchor.ID {
			t.Fatal("nonphysical anchor", state, anchor)
		}
		// The hero deliberately stays inside the visible dormant beam; the
		// companion stands outside its entire sweep, near the far anchor side.
		h.Position = lichLerp(state.Position, start, .6)
		away := state.Position.Sub(start).Normalize()
		safe.Position = state.Position.Add(away.Mul(1.7))
		if !w.Dungeon.CanOccupy(safe.Position, config.PlayerRadius) {
			safe.Position = state.Position.Add(away.Perp().Mul(1.7))
		}
		hp, safeHP := h.Resources.HP, safe.Resources.HP
		kingSteps(w, int(state.Active-w.Tick)-1)
		if h.Resources.HP != hp || l.boss.Position != start || anchor.Position != state.Position || l.Thread == nil {
			t.Fatal("windup damage/motion")
		}
		w.Step(config.FixedDelta)
		if h.Resources.HP != hp-config.LichThreadDamage || safe.Resources.HP != safeHP || !l.unique.threadHit[h] {
			t.Fatal("beam release wrong", hp, h.Resources.HP, safe.Resources.HP, safeHP)
		}
		copy := w.Snapshot().Lich.Thread
		if copy == l.Thread {
			t.Fatal("snapshot owns live thread pointer")
		}
		name, class := h.Name, h.Class
		w.RemovePlayer(h.ID)
		if err := w.AddPlayer(10, name, class); err != nil {
			t.Fatal(err)
		}
		if w.Players[10] != h || !l.unique.threadHit[h] {
			t.Fatal("reconnect reset beam hit")
		}
		hp = h.Resources.HP
		travel := float32(0)
		for i := 0; i < 30; i++ {
			previous := l.boss.Position
			w.Tick++
			predicted, ok := w.lichUniqueMotionNext()
			w.Tick--
			if !ok {
				t.Fatal("motion prediction invalid on legal arc", i)
			}
			// Stand at each actual next beam position: one successful hit cannot
			// be replayed by reconnecting or following the sweep.
			h.Position = lichLerp(anchor.Position, predicted, .6)
			w.Step(config.FixedDelta)
			if l.Thread == nil || l.boss.Position.Distance(predicted) > .0001 || anchor.Position != state.Position || !w.Dungeon.CanOccupy(l.boss.Position, l.boss.Radius) || !uniqueClearLine(func() *d.Dungeon { f := w.lichUniqueFloor(config.LichThreadHalfWidth + .01); return &f }(), anchor.Position, l.boss.Position) || h.Resources.HP != hp {
				t.Fatal("beam motion or duplicate damage", i)
			}
			travel += previous.Distance(l.boss.Position)
			if previous.Distance(l.boss.Position) > .001 && l.boss.Velocity.Length() < .01 {
				t.Fatal("visual glide velocity absent")
			}
		}
		if travel < 1.6 {
			t.Fatal("thread did not glide materially", travel)
		}
		w.damageEnemy(anchor, anchor.HP+1, h.ID)
		w.Step(config.FixedDelta)
		if l.Thread != nil || w.Enemies[anchor.ID] != nil || l.Action != p.LichRecover || l.LastAction != p.LichThread || l.End-w.Tick != config.LichThreadBreakRecover || l.boss.Velocity != (p.Vec2{}) || h.Resources.HP != hp {
			t.Fatal("destroyed anchor did not cancel channel immediately")
		}
		// Snapshot remains the immutable earlier cue until the next sample.
		if copy.Anchor != anchor.ID || copy.Position != state.Position {
			t.Fatal("mutated past snapshot")
		}
	}
}

func TestLichUnique46dCancellationAndExpiry(t *testing.T) {
	for _, action := range []p.LichAction{p.LichGrasp, p.LichThread} {
		for _, mode := range []string{"phase", "death"} {
			w := lichFixture(t, 2, p.Guardian)
			l := w.lich
			h := w.Players[1]
			if !w.lichBeginUnique(action, h) {
				t.Fatal("missing cast", action)
			}
			anchor := l.unique.anchor
			if mode == "death" {
				w.damageEnemy(l.boss, 10000, h.ID)
				w.Step(config.FixedDelta)
				if w.lich != nil || !w.Victory {
					t.Fatal("dead Lich cast survived", action)
				}
			} else {
				w.damageEnemy(l.boss, l.boss.HP-l.boss.MaxHP*config.LichThird+1, h.ID)
				if l.Phase != 3 || l.Hand != nil || len(l.Hands) != 0 || l.Thread != nil {
					t.Fatal("phase retained canceled unique cast", action)
				}
			}
			if anchor != nil && w.Enemies[anchor.ID] != nil {
				t.Fatal("anchor leaked across cleanup", action, mode)
			}
		}
	}
	// Breaking a windup anchor is already a useful interrupt; no subsequent
	// release, beam motion, or false damage. A natural channel also cleans up.
	for _, interrupt := range []bool{false, true} {
		w := lichFixture(t, 2, p.Ranger)
		l := w.lich
		h := w.Players[1]
		if !w.lichBeginUnique(p.LichThread, h) {
			t.Fatal("missing thread")
		}
		state := *l.Thread
		anchor := w.Enemies[state.Anchor]
		hp := h.Resources.HP
		if interrupt {
			w.damageEnemy(anchor, 10000, h.ID)
			w.Step(config.FixedDelta)
			if h.Resources.HP != hp || l.End-w.Tick != config.LichThreadBreakRecover {
				t.Fatal("windup break damaged hero")
			}
		} else {
			h.InvulnerableUntil = w.Time + 10
			lichUntilEnd(w)
		}
		if w.Enemies[anchor.ID] != nil || l.Thread != nil || l.Action != p.LichRecover || l.LastAction != p.LichThread {
			t.Fatal("thread did not end")
		}
	}
}

func TestLichUnique46dPlanClipping(t *testing.T) {
	// Probe a number of near-edge bearings in actual maze arena geometry.
	// Clipped casts must remain physical; impossible approaches may be skipped.
	w := lichFixture(t, 2, p.Ranger)
	l := w.lich
	h := w.Players[1]
	center := l.boss.Position
	bounds := w.Dungeon.Room(l.boss.RoomID).Bounds
	half := bounds.Max.Sub(center)
	hands, threads := 0, 0
	for i := 0; i < 32; i++ {
		angle := float64(i) * 2 * math.Pi / 32
		axis := p.Vec2{X: float32(math.Cos(angle)), Y: float32(math.Sin(angle))}
		h.Position = center.Add(p.Vec2{X: axis.X * (half.X - 1), Y: axis.Y * (half.Y - 1)})
		if a, b, ok := w.lichPlanHand(h); ok {
			hands++
			floor := w.lichUniqueFloor(config.LichGraspRadius + .015)
			if !uniqueClearLine(&floor, a, b) || a.Distance(b) < 4.2 || a.Distance(b) > config.LichGraspBehind+config.LichGraspFollow+.01 {
				t.Fatal("hand advertised physically impossible route", i, a, b)
			}
		}
		if q, from, sweep, ok := w.lichPlanThread(h); ok {
			threads++
			beam, body := w.lichUniqueFloor(config.LichThreadHalfWidth+.01), w.lichUniqueFloor(l.boss.Radius+.015)
			previous := center
			for j := 1; j <= config.LichThreadTravel; j++ {
				next := q.Add(combatRotateForTest(from, sweep*float32(j)/config.LichThreadTravel))
				if !uniqueClearLine(&beam, q, next) || !uniqueClearLine(&body, previous, next) {
					t.Fatal("arc crosses obstruction", i, j)
				}
				previous = next
			}
		}
	}
	t.Logf("edge fixtures: %d/32 valid locked hands, %d/32 valid clear thread arcs", hands, threads)
	if hands < 24 || threads < 24 {
		t.Fatal("signature attacks excessively unavailable near walls")
	}
}
func combatRotateForTest(v p.Vec2, a float32) p.Vec2 {
	return p.Vec2{X: v.X*float32(math.Cos(float64(a))) - v.Y*float32(math.Sin(float64(a))), Y: v.X*float32(math.Sin(float64(a))) + v.Y*float32(math.Cos(float64(a)))}
}

func TestLichThread46dPhysicalObstruction(t *testing.T) {
	w := lichFixture(t, 2, p.Ranger)
	l := w.lich
	hero := w.Players[1]
	if !w.lichBeginUnique(p.LichThread, hero) {
		t.Fatal("missing thread")
	}
	cue := *l.Thread
	anchor := w.Enemies[cue.Anchor]
	// Add a small physical obstacle intersecting the cable, not the caster's
	// body. The ground-aware strip must cancel instead of letting the cable
	// become an invisible/through-wall hurtbox.
	blocked := lichLerp(cue.Position, l.boss.Position, .4)
	w.Dungeon.Props = append(w.Dungeon.Props, d.Prop{Kind: d.Brazier, Position: blocked, Radius: .12})
	hero.Position = lichLerp(cue.Position, l.boss.Position, .7)
	hp := hero.Resources.HP
	old := l.boss.Position
	kingSteps(w, int(cue.Active-w.Tick))
	if hero.Resources.HP != hp || l.boss.Position != old || l.Thread != nil || w.Enemies[anchor.ID] != nil || l.LastAction != p.LichThread || l.Action != p.LichRecover {
		t.Fatal("blocked cable persisted or hit", cue, hero.Resources.HP, hp, l.Action)
	}
}
