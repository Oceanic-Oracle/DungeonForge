package simulation

import (
	"math"
	"testing"

	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func lichEnteringArena(t *testing.T, classes ...p.ClassID) *World {
	t.Helper()
	g, err := d.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 15, g.Layout)
	for i, c := range classes {
		if err = w.AddPlayer(p.EntityID(i+1), string(c), c); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range w.Dungeon.Rooms {
		if r.Role == d.RoleFinal {
			// These are combat fixtures, not a bypass of the actual
			// entrance seal. Establish the cleared real approach first;
			// the independent route test still walks the whole campaign.
			if w.Dungeon.CampaignBossReady(r) || r.Visited || w.lich != nil {
				t.Fatal("final accessible before its approach")
			}
			w.Step(config.FixedDelta)
			if w.lich != nil || r.Visited {
				t.Fatal("materialization began before entrance")
			}
			for _, state := range w.Snapshot().Rooms {
				if state.ID == r.ID && state.Boss == p.Lich {
					t.Fatal("undiscovered boss leaked before entrance")
				}
			}
			neighbors := w.Dungeon.Neighbors(r.ID)
			if len(neighbors) != 1 {
				t.Fatal("missing unique final approach")
			}
			approach := w.Dungeon.Room(neighbors[0].To)
			approach.Visited, approach.State = true, d.RoomCleared
			w.Dungeon.SetCampaignBossLocks()
			if w.Dungeon.CampaignBossReady(r) {
				t.Fatal("cleared approach bypassed missing crypt key")
			}
			grantCryptKeyFixture(w)
			if !w.Dungeon.CampaignBossReady(r) {
				t.Fatal("clear approach did not open final")
			}
			h := w.Players[1]
			h.Position = r.Bounds.Center().Add(p.Vec2{Y: 6})
			h.RoomID = r.ID
			w.Step(config.FixedDelta)
			if w.lich == nil || w.lich.boss.Kind != p.Lich || w.king != nil {
				t.Fatal("actual final did not start Lich")
			}
			return w
		}
	}
	t.Fatal("no final arena")
	return nil
}
func lichArena(t *testing.T, classes ...p.ClassID) *World {
	t.Helper()
	w := lichEnteringArena(t, classes...)
	kingSteps(w, int(w.lich.IntroEnd-w.Tick))
	if w.lich.Action == p.LichIntro || !w.lich.boss.targetable() {
		t.Fatal("authoritative Lich reveal never completed")
	}
	return w
}
func lichFixture(t *testing.T, phase int, classes ...p.ClassID) *World {
	t.Helper()
	w := lichArena(t, classes...)
	l := w.lich
	room := w.Dungeon.Room(l.boss.RoomID)
	l.boss.Position = room.Bounds.Center()
	l.Phase = phase
	if phase == 2 {
		l.boss.HP = l.boss.MaxHP * .5
	}
	if phase == 3 {
		l.boss.HP = l.boss.MaxHP * .25
	}
	for i, h := range w.sortedPlayers() {
		h.Position = l.boss.Position.Add([]p.Vec2{{X: 3}, {Y: 4}, {X: -4}}[i])
		h.RoomID = l.boss.RoomID
		h.InvulnerableUntil = 0
		h.Aim = p.Vec2{X: 1}
		h.Input.Aim = h.Aim
	}
	return w
}
func lichUntilEnd(w *World) { kingSteps(w, int(w.lich.End-w.Tick)) }
func requireLichCast(t *testing.T, w *World, action p.LichAction) {
	t.Helper()
	if !w.lichBegin(action) {
		t.Fatalf("cast unavailable %s: %+v", action, w.lich)
	}
}

// Exact HP thresholds, party HP scaling, shield and two killable crystal
// placements. Killing the second crystal restores normal damage.
func TestLichThresholdsCrystals46(t *testing.T) {
	for n := 1; n <= 3; n++ {
		w := lichArena(t, []p.ClassID{p.Guardian, p.Ranger, p.Cleric}[:n]...)
		l := w.lich
		checkValue(t, l.boss.MaxHP, float32(config.LichHP)*(1+float32(n-1)*config.LichExtra))
		if l.Phase != 1 || l.Action != p.LichIdle {
			t.Fatal(l)
		}
		w.damageEnemy(l.boss, l.boss.HP-l.boss.MaxHP*config.LichSecond, 1)
		if l.Phase != 2 || l.Action != p.LichCrystals || l.Immune {
			t.Fatal("wrong crystal cue", l)
		}
		before := l.End
		kingSteps(w, int(l.End-w.Tick)-1)
		if len(l.crystals) != 0 {
			t.Fatal("crystal before release")
		}
		kingSteps(w, 1)
		if l.Action != p.LichRecover || l.LastAction != p.LichCrystals || l.Contact != before || len(l.crystals) != config.LichCrystalCount || !w.Snapshot().Lich.Immune {
			t.Fatal("missing shield", l)
		}
		hp := l.boss.HP
		w.damageEnemy(l.boss, 30, 1)
		if l.boss.HP != hp {
			t.Fatal("shield ignored")
		}
		alive := len(l.crystals)
		for e := range l.crystals {
			if !w.Dungeon.CanOccupy(e.Position, e.Radius) || e.RoomID != l.boss.RoomID || !e.targetable() {
				t.Fatal("unreachable crystal", e)
			}
			w.damageEnemy(e, 999, 1)
			alive--
			if w.Snapshot().Lich.Immune != (alive > 0) {
				t.Fatal("incorrect last crystal shield state")
			}
		}
		w.damageEnemy(l.boss, 10, 1)
		checkValue(t, hp-l.boss.HP, 10)
		w.damageEnemy(l.boss, l.boss.HP-l.boss.MaxHP*config.LichThird, 1)
		if l.Phase != 3 || l.Action != p.LichCollapse || l.Immune {
			t.Fatal("third phase transition", l)
		}
		// Healing after the threshold cannot reintroduce a previous phase.
		l.boss.HP = l.boss.MaxHP
		w.lichPhase()
		if l.Phase != 3 || l.Action != p.LichCollapse {
			t.Fatal("phase was not monotone", l)
		}
	}
}

// Actual combat with a basic weapon (not damageEnemy) breaks the prison
// and restores mobility even with no teammate. All three professions
// have a valid target between their body and their aim/muzzle.
func TestLichSoloPrisonEscape46(t *testing.T) {
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		t.Run(string(class), func(t *testing.T) {
			w := lichFixture(t, 2, class)
			l, h := w.lich, w.Players[1]
			requireLichCast(t, w, p.LichPrisonCast)
			lichUntilEnd(w)
			if len(l.prisons) != 1 || h.conditions[p.Root].End-w.Tick != config.LichPrisonHold || w.incapacitated(h) {
				t.Fatal("wrong prison control", l, h.conditions)
			}
			var prison *Enemy
			for _, b := range l.prisons {
				prison = b.entity
			}
			if prison == nil || !prison.targetable() || prison.Position.Distance(h.Position) > config.LichPrisonSocket+.01 || prison.Position == h.Position || prison.SwarmPoint != h.Position {
				t.Fatal("unattackable prison placement", prison)
			}
			impact := w.Tick
			start := h.Position
			h.Input.Move = p.Vec2{Y: 1}
			h.InputAge = 0
			kingSteps(w, 1)
			if h.Position != start {
				t.Fatal("root did not restrain movement")
			}
			h.Input.Move = p.Vec2{}
			for !prison.Dead && w.Tick-impact < config.LichPrisonHold-1 {
				h.Aim = prison.Position.Sub(h.Position).Normalize()
				h.Input.Aim = h.Aim
				h.InputAge = 0
				if h.AttackCooldown <= 0 {
					if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Sequence: h.LastActionSequence + 1}); err != nil {
						t.Fatal(err)
					}
				}
				kingSteps(w, 1)
			}
			if !prison.Dead || h.conditions.Active(p.Root, w.Tick) || len(l.prisons) != 0 || w.Tick-impact >= config.LichPrisonHold || h.Dead {
				t.Fatal("solo could not actually break prison", class, w.Tick-impact, prison, h.conditions)
			}
			t.Logf("basic attack broke prison in %.2fs", float64(w.Tick-impact)/p.TickRate)
		})
	}
}

func TestLichPrisonReconnectAndDeadline46(t *testing.T) {
	w := lichFixture(t, 2, p.Guardian, p.Ranger)
	l := w.lich
	requireLichCast(t, w, p.LichPrisonCast)
	captive := l.target
	lichUntilEnd(w)
	var gate *Enemy
	for _, b := range l.prisons {
		gate = b.entity
	}
	if gate == nil {
		t.Fatal("missing prison")
	}
	old := captive.ID
	w.RemovePlayer(old)
	if err := w.AddPlayer(7, captive.Name, captive.Class); err != nil {
		t.Fatal(err)
	}
	if w.Players[7] != captive || captive.conditions[p.Root].Source != gate.ID {
		t.Fatal("reconnect lost prison identity", captive.conditions)
	}
	w.damageEnemy(gate, 9999, 7)
	if captive.conditions.Active(p.Root, w.Tick) || len(l.prisons) != 0 {
		t.Fatal("reconnect prison failed to release")
	}
	// A new prison cannot remain forever even if deliberately left unbroken.
	captive.conditions = p.Conditions{}
	captive.RootedUntil, captive.ControlImmuneUntil = 0, 0
	l.controlUntil = map[*Player]uint64{}
	for _, h := range w.sortedPlayers() {
		h.InvulnerableUntil = 0
		h.Position = l.boss.Position.Add(p.Vec2{X: 3})
	}
	requireLichCast(t, w, p.LichPrisonCast)
	captive = l.target
	lichUntilEnd(w)
	if len(l.prisons) != 1 {
		t.Fatal("second fixture missing gate")
	}
	// Isolate the deadline rather than a new cast.
	l.set(p.LichIdle, w.Tick, config.LichPrisonHold+1, l.boss.Position, nil)
	kingSteps(w, config.LichPrisonHold)
	if len(l.prisons) != 0 || captive.conditions.Active(p.Root, w.Tick) {
		t.Fatal("endless unbroken prison")
	}
}

func TestLichDrainInterruptEscapeAndHeal46(t *testing.T) {
	for _, mode := range []string{"interrupt", "escape", "complete"} {
		t.Run(mode, func(t *testing.T) {
			w := lichFixture(t, 2, p.Guardian)
			l, h := w.lich, w.Players[1]
			requireLichCast(t, w, p.LichDrain)
			if l.End-l.Start != config.LichDrainTicks {
				t.Fatal("bad drain cue", l)
			}
			hp, heal := h.Resources.HP, l.boss.HP
			end := l.End
			kingSteps(w, 10)
			switch mode {
			case "interrupt":
				damage := float32(config.LichDrainInterruptDamage)
				w.damageEnemy(l.boss, damage, h.ID)
				if l.Action != p.LichRecover || l.LastAction != p.LichDrain || l.Contact != 0 {
					t.Fatal("not interrupted", l)
				}
				heal -= damage
			case "escape":
				// Break the channel's range during the visible windup.
				h.Position = l.boss.Position.Add(p.Vec2{X: 10})
			}
			kingSteps(w, int(end-w.Tick))
			if mode == "complete" {
				checkValue(t, hp-h.Resources.HP, config.LichDrainDamage)
				checkValue(t, l.boss.HP-heal, config.LichDrainHeal)
				if l.Contact != end || l.healLeft != config.LichHealBudget-config.LichDrainHeal {
					t.Fatal("wrong drain contact/budget")
				}
			} else if hp != h.Resources.HP || heal != l.boss.HP || l.healLeft != config.LichHealBudget {
				t.Fatal("interrupted/escaped drain still hit or healed", l, h.Resources)
			}
		})
	}
}

func TestLichVolleyOneHitAndCurseControl46(t *testing.T) {
	w := lichFixture(t, 1, p.Guardian)
	l, h := w.lich, w.Players[1]
	h.Position = l.boss.Position.Add(p.Vec2{X: 1.35})
	requireLichCast(t, w, p.LichVolley)
	kingSteps(w, config.LichVolleyTicks-1)
	if len(w.Projectiles) != 0 {
		t.Fatal("early magical volley")
	}
	kingSteps(w, 1)
	if len(w.Projectiles) != config.LichVolleyCount {
		t.Fatal("volley missing shots")
	}
	hp := h.Resources.HP
	kingSteps(w, 12)
	checkValue(t, hp-h.Resources.HP, config.LichVolleyDamage)
	// Separate cue after volley: fear only at impact, no stun chaining.
	h.Position = l.boss.Position.Add(p.Vec2{X: 4})
	requireLichCast(t, w, p.LichCurse)
	kingSteps(w, config.LichCurseTicks-1)
	if h.conditions.Active(p.Fear, w.Tick) {
		t.Fatal("early curse")
	}
	kingSteps(w, 1)
	impact := w.Tick
	if h.conditions[p.Fear] != (p.ConditionTimer{Source: l.ID, Start: impact, End: impact + config.LichCurseFear}) {
		t.Fatal("missing fear", h.conditions)
	}
	kingSteps(w, config.LichCurseFear)
	if w.incapacitated(h) || !w.immune(h) {
		t.Fatal("fear did not release")
	}
	// Forbid a fresh control during the same per-hero cooldown even
	// when the next cast is a different type.
	if w.lichControl(h, p.Silence, l.ID, config.LichCurseSilence) {
		t.Fatal("infinite control chain")
	}
	// Separate fresh phase-two player: curse also teaches silence and
	// persistent zone damage without applying fear again on each pulse.
	w = lichFixture(t, 2, p.Ranger)
	l, h = w.lich, w.Players[1]
	requireLichCast(t, w, p.LichCurse)
	lichUntilEnd(w)
	if !h.conditions.Active(p.Silence, w.Tick) || h.conditions.Active(p.Fear, w.Tick) {
		t.Fatal("phase two silence missing", h.conditions)
	}
	h.Input.Move = p.Vec2{}
	hp = h.Resources.HP
	kingSteps(w, config.LichCursePulse)
	checkValue(t, hp-h.Resources.HP, config.LichCursePulseDamage)
	if h.conditions.Active(p.Silence, w.Tick) {
		t.Fatal("zone pulse reapplied silence")
	}
}

func TestLichTeleportAndBoundedServants46(t *testing.T) {
	w := lichFixture(t, 2, p.Guardian)
	l, h := w.lich, w.Players[1]
	requireLichCast(t, w, p.LichTeleport)
	origin, target, end := l.Origin, l.Target, l.End
	kingSteps(w, int(l.End-w.Tick)-1)
	if l.boss.Position != origin {
		t.Fatal("early teleport")
	}
	kingSteps(w, 1)
	if l.boss.Position != target || l.Contact != end || l.LastAction != p.LichTeleport || !w.Dungeon.CanOccupy(target, l.boss.Radius) {
		t.Fatal("teleport seam", l)
	}
	// The finite summon allowance is consumed regardless of failed spots.
	for l.summonsMade < config.LichSummonLimit {
		requireLichCast(t, w, p.LichSummon)
		lichUntilEnd(w)
		if w.lichLivingMinions() > config.LichSummonAlive {
			t.Fatal("summon cap")
		}
		// Rising servants are intentionally untargetable until they
		// finish the ordinary emergence cue. Wait for actual bodies.
		l.set(p.LichIdle, w.Tick, config.HordeRise+1, l.boss.Position, nil)
		kingSteps(w, config.HordeRise)
		for e := range l.servants {
			if !e.Dead {
				w.damageEnemy(e, 999, h.ID)
			}
		}
	}
	if w.lichBegin(p.LichSummon) || len(l.servants) > config.LichSummonLimit {
		t.Fatal("unbounded summoning")
	}
	requireLichCast(t, w, p.LichRaise)
	lichUntilEnd(w)
	if l.raisesMade != 1 || w.lichLivingMinions() != 1 {
		t.Fatal("no revived servant")
	}
	l.set(p.LichIdle, w.Tick, config.HordeRise+1, l.boss.Position, nil)
	kingSteps(w, config.HordeRise)
	for e := range l.servants {
		if !e.Dead {
			w.damageEnemy(e, 999, h.ID)
		}
	}
	if w.lichBegin(p.LichRaise) {
		t.Fatal("unlimited resurrection")
	}
}

func TestLichCollapseSafePathAndReap46(t *testing.T) {
	w := lichFixture(t, 3, p.Guardian, p.Cleric)
	l := w.lich
	room := w.Dungeon.Room(l.boss.RoomID)
	c := room.Bounds.Center()
	// All four persistent hazards form disjoint quadrants outside a
	// connected, central safe cross, with room for an outer bypass.
	for range config.LichCollapseMax {
		requireLichCast(t, w, p.LichCollapse)
		lichUntilEnd(w)
	}
	if w.lichBegin(p.LichCollapse) {
		t.Fatal("endless collapse")
	}
	count := 0
	for _, z := range l.zones {
		if z.Kind != p.LichCollapse {
			continue
		}
		count++
		off := z.Position.Sub(c)
		if !z.active || z.End != 0 || float32(math.Abs(float64(off.X)))-z.Radius < config.LichSafeCross || float32(math.Abs(float64(off.Y)))-z.Radius < config.LichSafeCross ||
			room.Bounds.Max.X-z.Position.X-z.Radius < config.LichSafeOuter-.01 || z.Position.X-room.Bounds.Min.X-z.Radius < config.LichSafeOuter-.01 ||
			room.Bounds.Max.Y-z.Position.Y-z.Radius < config.LichSafeOuter-.01 || z.Position.Y-room.Bounds.Min.Y-z.Radius < config.LichSafeOuter-.01 {
			t.Fatal("unsafe persistent collapse corridor", z)
		}
	}
	if count != config.LichCollapseMax {
		t.Fatal("missing collapse zones", count)
	}
	a, b := w.Players[1], w.Players[2]
	a.Position = c
	b.Position = l.zones[0].Position
	hpA, hpB := a.Resources.HP, b.Resources.HP
	l.set(p.LichIdle, w.Tick, config.LichCollapsePulse+1, l.boss.Position, nil)
	kingSteps(w, config.LichCollapsePulse)
	if a.Resources.HP != hpA || hpB-b.Resources.HP != config.LichCollapseDamage {
		t.Fatal("hazard affected safe path or failed pulse", a.Resources, b.Resources)
	}
	b.Position = c.Add(p.Vec2{X: 6})
	a.Position = l.boss.Position.Add(p.Vec2{X: 2})
	// Isolate this cast from unrelated pulse hits, while preserving the
	// previous checks against the authentic zone list.
	l.zones = nil
	requireLichCast(t, w, p.LichReap)
	hpA = a.Resources.HP
	kingSteps(w, int(l.End-w.Tick)-1)
	if a.Resources.HP != hpA {
		t.Fatal("early reap")
	}
	kingSteps(w, 1)
	if a.Resources.HP != hpA {
		t.Fatal("launch hit a hero before the moving wave reached it")
	}
	kingSteps(w, config.LichReapWaveTicks)
	checkValue(t, hpA-a.Resources.HP, config.LichReapDamage)
}

func TestLichDeathCancelsAndCleans46(t *testing.T) {
	for _, wipe := range []bool{false, true} {
		w := lichFixture(t, 3, p.Guardian)
		l, h := w.lich, w.Players[1]
		requireLichCast(t, w, p.LichSummon)
		lichUntilEnd(w)
		requireLichCast(t, w, p.LichCollapse)
		lichUntilEnd(w)
		requireLichCast(t, w, p.LichReap)
		kingSteps(w, int(l.End-w.Tick)-1)
		hp := h.Resources.HP
		if wipe {
			w.damagePlayer(h, 99999)
		} else {
			w.damageEnemy(l.boss, 99999, h.ID)
		}
		kingSteps(w, 1)
		if w.Snapshot().Lich != nil || w.lich != nil || w.Defeat != wipe || w.Victory == wipe || (!wipe && h.Resources.HP != hp) {
			t.Fatal("failed cleanup/outcome or cast after death", w.Victory, w.Defeat, h.Resources)
		}
		if len(w.Enemies) > 1 || len(w.Projectiles) != 0 || len(w.Traps) != 0 {
			t.Fatal("encounter objects leaked", len(w.Enemies))
		}
		count := 0
		for _, e := range w.DrainEvents() {
			if e.Kind == p.EventVictory || e.Kind == p.EventDefeat {
				count++
			}
		}
		kingSteps(w, 90)
		for _, e := range w.DrainEvents() {
			if e.Kind == p.EventVictory || e.Kind == p.EventDefeat {
				count++
			}
		}
		if count != 1 {
			t.Fatal("duplicate completion", count)
		}
	}
}
