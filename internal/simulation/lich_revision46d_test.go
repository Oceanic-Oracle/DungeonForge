package simulation

import (
	"testing"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestLich46dPurposefulGlides(t *testing.T) {
	w := lichFixture(t, 1, p.Guardian)
	l, h := w.lich, w.Players[1]
	centre := l.boss.Position
	walk := func() (p.Vec2, p.Vec2) {
		t.Helper()
		l.nextCast = 1 // natural subsequent action is a fixed volley cue
		start, goal, arrival := l.Origin, l.Target, l.End
		if l.Action != p.LichGlide || l.End-l.Start != config.LichGlideDuration(l.Phase) || l.Immune || start.Distance(goal) < 1 || start.Distance(goal) > config.LichGlideDistance+.02 {
			t.Fatal("bad glide contract", l)
		}
		hp := h.Resources.HP
		last := start
		var early, peak float32
		for w.Tick < arrival {
			kingSteps(w, 1)
			at := l.boss.Position
			if !w.Dungeon.CanOccupy(at, l.boss.Radius) || w.Dungeon.FindRoom(at) != l.boss.RoomID || last.Distance(at) > .3 || h.Resources.HP != hp {
				t.Fatal("unsafe, damaging or snapping move", at, last, h.Resources)
			}
			d := at.Distance(last)
			peak = max(peak, d)
			if w.Tick == arrival-config.LichGlideDuration(l.Phase)+1 {
				early = d
			}
			if w.Tick < arrival && (l.boss.Aim != h.Position || l.boss.Velocity.Distance(at.Sub(last).Mul(p.TickRate)) > .005) {
				t.Fatal("body does not visibly move/face player", at, l.boss.Velocity, l.boss.Aim)
			}
			last = at
		}
		if last.Distance(goal) > .02 || l.Action != p.LichVolley || l.boss.Velocity.Length() > .001 || !(early < peak*.4) {
			t.Fatal("did not settle into the next readable cast", last, goal, early, peak, l.Action)
		}
		return start, last
	}
	// Close pressure may trigger one deliberate retreat, but never a
	// second consecutive escape even if the hero follows immediately.
	h.Position = centre.Add(p.Vec2{X: 2})
	requireLichCast(t, w, p.LichGlide)
	a, b := walk()
	if b.Distance(h.Position) <= a.Distance(h.Position)+.5 || !l.glideRetreated {
		t.Fatal("close pressure did not cause purposeful retreat")
	}
	h.Position = b.Add(p.Vec2{X: 2})
	requireLichCast(t, w, p.LichGlide)
	a, b = walk()
	if l.glideRetreated || b.Distance(h.Position) > a.Distance(h.Position)+1.2 {
		t.Fatal("continual unreachable retreat")
	}
	// A distant target is actively approached rather than remaining at
	// an unreachable anchor or kiting farther away.
	l.boss.Position = centre
	h.Position = centre.Add(p.Vec2{X: 9.5})
	if !w.Dungeon.CanOccupy(h.Position, config.PlayerRadius) {
		t.Fatal("distant fixture outside arena")
	}
	requireLichCast(t, w, p.LichGlide)
	a, b = walk()
	if b.Distance(h.Position) >= a.Distance(h.Position)-.5 {
		t.Fatal("far target not approached", a, b, h.Position)
	}
}

func TestLich46dGlideCollisionAndMovingProjectile(t *testing.T) {
	w := lichFixture(t, 1, p.Guardian)
	l, h := w.lich, w.Players[1]
	o := l.boss.Position
	h.Position = o.Add(p.Vec2{X: 6})
	// A real prop blocks the preferred sideways path; planning must
	// choose another valid path rather than crossing it or snapping.
	side := p.Vec2{Y: 1}
	if uint64(w.seed)%2 != 0 {
		side = side.Mul(-1)
	}
	prop := dungeon.Prop{Position: o.Add(side.Mul(1.5)), Half: p.Vec2{X: .7, Y: .02}}
	w.Dungeon.Props = append(w.Dungeon.Props, prop)
	requireLichCast(t, w, p.LichGlide)
	goal := l.Target
	if !w.lichGlidePath(l.Origin, goal) || !w.Dungeon.CanOccupy(goal, l.boss.Radius) {
		t.Fatal("blocked glide path selected", goal)
	}
	kingSteps(w, int(config.LichGlideTicks)/2)
	// At the fastest part of a real glide, a friendly arrow crosses the
	// moving body while entirely missing the previous stationary circle.
	// firstContactAt must test the actual simultaneous displacement.
	w.Tick++
	w.Time = float32(w.Tick) * config.FixedDelta
	from := l.boss.Position
	to, ok := w.lichMotionNext()
	move := to.Sub(from)
	if !ok || move.Length() < .12 {
		t.Fatal("fixture not moving", from, to)
	}
	axis := move.Normalize().Perp()
	r := l.boss.Radius + .18
	shotAt := from.Add(move.Normalize().Mul(r + .055)).Sub(axis.Mul(.42))
	shot := w.spawnProjectile(p.Arrow, h.ID, false, shotAt, axis, 19, 15, .18, 2)
	shotEnd := shot.Position.Add(shot.Velocity.Mul(config.FixedDelta))
	if combat.SegmentCircle(shot.Position, shotEnd, from, r) {
		t.Fatal("old stationary circle would already hit")
	}
	victim, contact := w.firstContactAt(shot, shotEnd, config.FixedDelta)
	if victim != l.boss || !contact.moving || contact.lead <= 0 || contact.lead >= 1 || contact.position == from || contact.position == to {
		t.Fatal("missed relative glide contact", victim, contact)
	}
	// A hit crossing threshold cancels the planned remainder at the
	// real contact, with the next cast anchored there (no backward snap).
	l.boss.HP = l.boss.MaxHP*config.LichSecond + 5
	w.updateProjectiles(config.FixedDelta)
	if l.Phase != 2 || l.Action != p.LichCrystals || l.boss.Position.Distance(contact.position) > .001 || l.Origin != l.boss.Position || l.boss.Velocity.Length() > .001 {
		t.Fatal("phase transition snapped away from actual contact", l.Action, l.Origin, l.boss.Position, contact.position)
	}
}

func TestLich46dNaturalSignatureAndGlideSequence(t *testing.T) {
	// Actual controller, no forced casts: the signature abilities must
	// appear naturally in their intended stages and move the real boss.
	for phase := 1; phase <= 3; phase++ {
		w := lichFixture(t, phase, p.Guardian)
		l, h := w.lich, w.Players[1]
		h.InvulnerableUntil = w.Time + 60 // isolate cast coverage
		seen := map[p.LichAction]bool{}
		var glideDistance, threadDistance float32
		prev := l.boss.Position
		for i := 0; i < 30*35; i++ {
			kingSteps(w, 1)
			seen[l.Action] = true
			if l.Action == p.LichGlide {
				glideDistance += l.boss.Position.Distance(prev)
			}
			if l.Action == p.LichThread {
				threadDistance += l.boss.Position.Distance(prev)
			}
			prev = l.boss.Position
			if !w.Dungeon.CanOccupy(prev, l.boss.Radius) || w.Dungeon.FindRoom(prev) != l.boss.RoomID {
				t.Fatal("boss left valid navigation", phase, prev)
			}
			if seen[p.LichGrasp] && seen[p.LichGlide] && glideDistance > 1 && (phase == 1 || seen[p.LichThread] && threadDistance > 1) {
				break
			}
		}
		if !seen[p.LichGrasp] || !seen[p.LichGlide] || glideDistance < 1 || phase >= 2 && (!seen[p.LichThread] || threadDistance < 1) {
			t.Fatal("signature/measured movement absent from real phase", phase, seen, glideDistance, threadDistance)
		}
		t.Logf("phase %d natural measured glide %.2fm, active thread movement %.2fm", phase, glideDistance, threadDistance)
	}
}

// Distinct counterplay: the shield stage does not simultaneously introduce
// a third breakable objective. Thread appears naturally once both wards fall.
func TestLich46dThreadAfterCrystalShield(t *testing.T) {
	w := lichFixture(t, 1, p.Guardian)
	l, h := w.lich, w.Players[1]
	h.InvulnerableUntil = w.Time + 60
	w.damageEnemy(l.boss, l.boss.HP-l.boss.MaxHP*config.LichSecond, h.ID)
	lichUntilEnd(w)
	if !l.Immune || len(l.crystals) != 2 || w.lichBegin(p.LichThread) {
		t.Fatal("thread overlaps ward shield")
	}
	seenHand := false
	for i := 0; i < 240; i++ {
		kingSteps(w, 1)
		if l.Thread != nil || l.Action == p.LichThread || l.phase2ThreadShown {
			t.Fatal("shielded stage produced a tether")
		}
		seenHand = seenHand || l.Action == p.LichGrasp
	}
	if !seenHand {
		t.Fatal("ward stage lost its other signature attack")
	}
	for e := range l.crystals {
		w.damageEnemy(e, 999, h.ID)
	}
	if l.Immune {
		t.Fatal("ward shield was not removed")
	}
	for i := 0; i < 150 && l.Thread == nil; i++ {
		kingSteps(w, 1)
	}
	if l.Thread == nil || l.Action != p.LichThread || !l.phase2ThreadShown || l.Thread.Anchor == 0 {
		t.Fatal("new post-ward signature cast never appeared", l.Action, l.Phase, l.phase2ThreadShown)
	}
	// The snapshot carries owned copies of transient metadata, not
	// pointers that mutate an already emitted/reconnected packet.
	s := w.Snapshot().Lich
	s.Thread.Active = 0
	if l.Thread.Active == 0 {
		t.Fatal("mutable thread escaped snapshot")
	}
}
