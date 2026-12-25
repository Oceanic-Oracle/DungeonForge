package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestLich46bWardClerics(t *testing.T) {
	w := lichFixture(t, 1, p.Guardian)
	l, hero := w.lich, w.Players[1]
	hero.InvulnerableUntil = w.Time + 60 // isolate channel mechanics from later unrelated bolts
	w.damageEnemy(l.boss, l.boss.HP-l.boss.MaxHP*config.LichSecond, hero.ID)
	if l.Action != p.LichCrystals || len(l.wardPositions) != config.LichWardClericCount || len(l.castPositions) != config.LichCrystalCount {
		t.Fatal("phase transition did not reserve the exact crystal/cleric spots", l)
	}
	warning := map[p.Vec2]bool{}
	for _, z := range w.Snapshot().Lich.Zones {
		if z.Kind == p.LichSummon && z.Impact == l.End {
			warning[z.Position] = true
		}
	}
	for _, spot := range l.wardPositions {
		if !warning[spot] {
			t.Fatal("spawn does not match advertised warning", spot)
		}
	}
	kingSteps(w, int(l.End-w.Tick)-1)
	if len(l.wardClerics) != 0 {
		t.Fatal("early ward cleric")
	}
	kingSteps(w, 1)
	if len(l.wardClerics) != 2 || !l.Immune || len(l.snapshot().Summons) != 2 {
		t.Fatal("missing active wards/clerics", l)
	}
	if w.lichBegin(p.LichSummon) || w.lichBegin(p.LichRaise) {
		t.Fatal("ordinary warrior swarm added during shielded priest stage")
	}
	l.set(p.LichIdle, w.Tick, 600, l.boss.Position, nil)
	kingSteps(w, config.HordeRise)
	var interrupted, allowed *Enemy
	for e := range l.wardClerics {
		if e.Kind != p.SkeletonCleric || e.State != "heal" || e.HealTargetID != l.ID || e.HealCharges != config.LichWardHealCount || e.PhaseTick != w.Tick || !e.targetable() || !w.lichOwns(e) {
			t.Fatal("priest was not actually channeling the shielded Lich", e)
		}
		if interrupted == nil {
			interrupted = e
		} else {
			allowed = e
		}
	}
	hp := l.boss.HP
	kingSteps(w, config.LichWardHealTicks-2)
	if hp != l.boss.HP {
		t.Fatal("healed before visible cast completed")
	}
	// Two actual damage events interrupt one channel even with no skill.
	w.damageEnemy(interrupted, config.LichWardHealInterrupt/2, hero.ID)
	if interrupted.State != "heal" {
		t.Fatal("one insufficient hit interrupted")
	}
	w.damageEnemy(interrupted, config.LichWardHealInterrupt/2, hero.ID)
	if interrupted.State == "heal" || interrupted.HealTargetID != 0 || interrupted.HealCharges != config.LichWardHealCount {
		t.Fatal("damage interrupt did not discard cast")
	}
	kingSteps(w, 1)
	if hp != l.boss.HP {
		t.Fatal("heal before contact")
	}
	kingSteps(w, 1)
	checkValue(t, l.boss.HP-hp, config.LichWardHealAmount)
	if allowed.HealCharges != config.LichWardHealCount-1 || interrupted.HealCharges != config.LichWardHealCount || !l.Immune || l.healLeft != config.LichHealBudget {
		t.Fatal("shielded heal or independent budget mismatch")
	}
	// Both priests can use their remaining finite charges, then only ordinary
	// attacks/movement. No endless healing and no boss phase regression.
	for range 500 {
		kingSteps(w, 1)
	}
	checkValue(t, l.boss.HP-hp, config.LichWardHealCount*config.LichWardClericCount*config.LichWardHealAmount)
	if interrupted.HealCharges != 0 || allowed.HealCharges != 0 || l.Phase != 2 || !l.Immune {
		t.Fatal("heal budget replenished or phase regressed")
	}
	for e := range l.crystals {
		w.damageEnemy(e, 999, hero.ID)
	}
	for e := range l.wardClerics {
		w.damageEnemy(e, 999, hero.ID)
	}
	if w.lichBegin(p.LichRaise) || w.lichBegin(p.LichCrystals) || len(l.snapshot().Summons) != 0 {
		t.Fatal("ward clerics revived or were recreated")
	}
	w.damageEnemy(l.boss, 99999, hero.ID)
	kingSteps(w, 1)
	if w.lich != nil || len(w.Enemies) != 1 || !w.Victory {
		t.Fatal("boss-owned clerics failed cleanup")
	}
}

func TestLich46bLongRelocationAndWards(t *testing.T) {
	w := lichFixture(t, 1, p.Guardian)
	l, h := w.lich, w.Players[1]
	c := l.boss.Position
	var minTeleport, maxTeleport, minGap, minWard, minSeparation float32 = 100, 0, 100, 100, 100
	for _, a := range []p.Vec2{{}, {X: 6}, {X: -6}, {Y: 6}, {Y: -6}, {X: 6, Y: 6}, {X: -6, Y: -6}} {
		l.boss.Position = c.Add(a)
		for _, b := range []p.Vec2{{X: 2}, {Y: 4}, {X: -4}, {Y: -5}} {
			h.Position = c.Add(b)
			point, ok := w.lichTeleportPoint(h)
			if !ok || !w.lichFree(point, l.boss.Radius, true) {
				t.Fatal("missing safe long teleport", a, b)
			}
			move, gap := point.Distance(l.boss.Position), point.Distance(h.Position)
			minTeleport, maxTeleport, minGap = min(minTeleport, move), max(maxTeleport, move), min(minGap, gap)
			if move < 7 || move > 13 || gap < 5.8 || gap > 10 {
				t.Fatal("not a substantial, reachable relocation", a, b, point, move, gap)
			}
			wards := w.lichCrystalPlaces()
			if len(wards) != 2 {
				t.Fatal("missing far crystal pair", a, b)
			}
			for _, q := range wards {
				minWard = min(minWard, q.Distance(l.boss.Position))
				if !w.lichFree(q, config.LichCrystalRadius, true) {
					t.Fatal("unreachable ward", q)
				}
			}
			minSeparation = min(minSeparation, wards[0].Distance(wards[1]))
			if minWard < 6.5 || minSeparation < 9 {
				t.Fatal("crystals packed near caster or each other", minWard, minSeparation)
			}
			if clerics := w.lichWardPlaces(wards); len(clerics) != 2 {
				t.Fatal("missing reachable priest positions")
			}
		}
	}
	t.Logf("28 geometry cases: teleport %.2f–%.2fm, nearest gap ≥%.2fm, crystal distance ≥%.2fm, pair separation ≥%.2fm", minTeleport, maxTeleport, minGap, minWard, minSeparation)
}

// Standing on two advertised tiles must not cancel the unique ward phase.
// They can emerge at these spots without damage or displacing the heroes.
func TestLich46bWardSpawnCannotBeSkipped(t *testing.T) {
	w := lichFixture(t, 1, p.Guardian, p.Ranger)
	l, a, b := w.lich, w.Players[1], w.Players[2]
	w.damageEnemy(l.boss, l.boss.HP-l.boss.MaxHP*config.LichSecond, a.ID)
	if len(l.castPositions) != 2 || len(l.wardPositions) != 2 {
		t.Fatal("expected actual unique phase cue")
	}
	a.Position, b.Position = l.wardPositions[0], l.castPositions[1]
	aHP, bHP := a.Resources.HP, b.Resources.HP
	lichUntilEnd(w)
	if len(l.wardClerics) != 2 || len(l.crystals) != 2 || !l.Immune || a.Resources.HP != aHP || b.Resources.HP != bHP {
		t.Fatal("body blocking wards skipped or caused damage", l)
	}
	// No more healing after phase III even if a priest survives. Finish
	// the stage with actual crystal deaths and cross the next threshold.
	l.set(p.LichIdle, w.Tick, config.HordeRise+100, l.boss.Position, nil)
	kingSteps(w, config.HordeRise)
	for e := range l.wardClerics {
		if e.State != "heal" {
			t.Fatal("expected a live active channel")
		}
	}
	for e := range l.crystals {
		w.damageEnemy(e, 999, a.ID)
	}
	w.damageEnemy(l.boss, l.boss.HP-l.boss.MaxHP*config.LichThird, a.ID)
	if l.Phase != 3 || l.Immune {
		t.Fatal("did not advance phase")
	}
	before := l.boss.HP
	l.set(p.LichIdle, w.Tick, 45, l.boss.Position, nil)
	kingSteps(w, 30)
	if l.boss.HP != before {
		t.Fatal("stale ward channel healed during phase III")
	}
	for e := range l.wardClerics {
		if e.State == "heal" || e.HealTargetID != 0 {
			t.Fatal("stale ward beam published after phase change")
		}
	}
}
