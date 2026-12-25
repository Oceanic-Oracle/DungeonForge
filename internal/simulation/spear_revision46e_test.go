package simulation

import (
	"testing"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func spearTick(w *World) {
	w.Tick++
	w.Time = float32(w.Tick) * config.FixedDelta
	w.updateEnemies(config.FixedDelta)
	w.resolveEnemyCollisions()
	w.resolveSpears()
}

func TestSpear46eLockedLungeAndReadableRecovery(t *testing.T) {
	w, h, e, m := spearArena(t)
	m.Dead = true
	o := w.Dungeon.Room(e.RoomID).Bounds.Center()
	e.Position = o
	h.Position = o.Add(p.Vec2{Y: 3.85})
	h.InvulnerableUntil = 0
	w.updateSpear(e, h, config.FixedDelta)
	if e.State != "spear_lunge" {
		t.Fatal(e.State)
	}
	wind, n := config.SpearTiming(e.State)
	locked := e.StrikeDirection
	hp := h.Resources.HP
	// A deliberate sidestep during the unmistakable stationary cue.
	for i := 1; i < wind+n; i++ {
		if i == wind/2 {
			h.Position = h.Position.Add(p.Vec2{X: 1.2})
		}
		spearTick(w)
		if e.StrikeDirection != locked || e.Aim.Sub(e.Position).Distance(locked) > .001 {
			t.Fatal("tracked hero after lock")
		}
		want := o.Add(locked.Mul(config.SpearAdvance("spear_lunge", float32(i))))
		if e.Position.Distance(want) > .004 {
			t.Fatal("root drive was not actual shared motion", i, e.Position, want)
		}
		if h.Resources.HP != hp {
			t.Fatal("locked spear followed sidestep")
		}
	}
	if e.Position.Distance(o.Add(locked.Mul(config.SpearLungeStep))) > .003 {
		t.Fatal("missing body drive")
	}
	end := e.Position
	spearTick(w)
	if e.State != "recover" || e.spearLast != "spear_lunge" || e.PhaseTick != 0 {
		t.Fatal("missing recovery seam")
	}
	for range config.SpearRecoveryHold {
		spearTick(w)
		if e.State != "recover" || e.Position != end || e.Velocity != (p.Vec2{}) {
			t.Fatal("no genuine stationary punishment window")
		}
	}
	if e.AttackCooldown <= 0 {
		t.Fatal("immediate repeat strike")
	}
}

func TestSpear46eCloseSweepBackstep(t *testing.T) {
	w, h, e, m := spearArena(t)
	m.Dead = true
	o := w.Dungeon.Room(e.RoomID).Bounds.Center()
	e.Position = o
	h.Position = o.Add(p.Vec2{Y: 1.2})
	h.InvulnerableUntil = 0
	w.updateSpear(e, h, config.FixedDelta)
	if e.State != "sweep" {
		t.Fatal("close range did not select sweep")
	}
	wind, n := config.SpearTiming(e.State)
	hp := h.Resources.HP
	for range wind + n {
		spearTick(w)
	}
	checkValue(t, hp-h.Resources.HP, e.Damage)
	if e.Position.Distance(o) > .001 || e.State != "recover" {
		t.Fatal("sweep should remain planted")
	}
	for range config.SpearRecoveryHold {
		spearTick(w)
	}
	if e.Position.Distance(o) > .001 {
		t.Fatal("backstep stole the advertised punish window")
	}
	for range config.SpearBackstepTicks {
		spearTick(w)
		if e.Velocity.Dot(p.Vec2{Y: 1}) >= 0 || e.Aim.Sub(e.Position).Distance(p.Vec2{Y: 1}) > .001 {
			t.Fatal("did not physically backpedal facing hero")
		}
	}
	checkValue(t, e.Position.Distance(o), config.SpearBackstepDistance)
	if hp-h.Resources.HP != e.Damage || e.AttackCooldown <= 0 {
		t.Fatal("repeat hit or no recovery")
	}
}

func TestSpear46ePairFlankAndSeparateTargets(t *testing.T) {
	w, h, a, b := spearArena(t)
	o := w.Dungeon.Room(a.RoomID).Bounds.Center()
	h.Position = o
	h.InvulnerableUntil = w.Time + 60
	a.Position = o.Add(p.Vec2{X: -2.7})
	b.Position = o.Add(p.Vec2{X: -4.3, Y: .2})
	firstB := b.Position
	var first, second, flanked bool
	for range 110 {
		spearTick(w)
		_, na := config.SpearTiming(a.State)
		_, nb := config.SpearTiming(b.State)
		if na > 0 && nb > 0 {
			t.Fatal("same-target pair overlapped committed attacks")
		}
		if na > 0 {
			first = true
			if absSpear(b.Position.Y-firstB.Y) > .5 {
				flanked = true
			}
		}
		if nb > 0 {
			second = true
		}
		if !w.Dungeon.CanOccupy(a.Position, a.Radius) || !w.Dungeon.CanOccupy(b.Position, b.Radius) || a.Position.Distance(b.Position) < a.Radius+b.Radius-.02 {
			t.Fatal("illegal flank position")
		}
	}
	if !first || !second || !flanked {
		t.Fatal("mate froze or failed to take side pressure", first, second, flanked, a.Position, b.Position)
	}
	// Independent party targets must not share a global room-wide lock.
	if err := w.AddPlayer(2, "Second", p.Cleric); err != nil {
		t.Fatal(err)
	}
	other := w.Players[2]
	other.RoomID = h.RoomID
	h.Position = o.Add(p.Vec2{X: -2, Y: -2})
	other.Position = o.Add(p.Vec2{X: 2, Y: 2})
	a.Position = h.Position.Add(p.Vec2{Y: 2.4})
	b.Position = other.Position.Add(p.Vec2{Y: -2.4})
	for _, e := range []*Enemy{a, b} {
		e.State = "move"
		e.AttackCooldown = 0
		e.spearHit = nil
		e.spearTarget = nil
	}
	a.TargetID, b.TargetID = h.ID, other.ID
	w.updateSpear(a, h, config.FixedDelta)
	w.updateSpear(b, other, config.FixedDelta)
	if a.State != "thrust" || b.State != "thrust" {
		t.Fatal("independent targets incorrectly blocked", a.State, b.State)
	}
}

func TestSpear46eFiniteSweptBladeContact(t *testing.T) {
	// A crossing between snapshots with both endpoints clear of the blade.
	state := "thrust"
	wind, _ := config.SpearTiming(state)
	age := float32(wind + 2)
	dir := p.Vec2{X: 1}
	r := float32(config.SpearWidth) + config.PlayerRadius
	clear := func(root, blade, hero p.Vec2) bool { return true }
	h0, h1 := p.Vec2{X: 1.55, Y: 1.1}, p.Vec2{X: 1.55, Y: -1.1}
	if combat.SegmentCircle(config.SpearBladeBase(state, config.SpearTip(state, dir, age)), config.SpearTip(state, dir, age), h0, r) || combat.SegmentCircle(config.SpearBladeBase(state, config.SpearTip(state, dir, age)), config.SpearTip(state, dir, age), h1, r) {
		t.Fatal("fixture endpoints not clear")
	}
	time, _, point, ok := spearBladeContact(state, dir, p.Vec2{}, p.Vec2{}, h0, h1, age, age, r, clear)
	if !ok || time <= 0 || time >= 1 || point == h0 || point == h1 {
		t.Fatal("missed physical crossing", time, point, ok)
	}
	// Union of paths overlaps, but a hero moving behind remains too far from
	// the spear's tip at all simultaneous times.
	if _, _, _, ok := spearBladeContact(state, dir, p.Vec2{}, p.Vec2{X: 1.2}, p.Vec2{}, p.Vec2{X: 1.2}, age, age, r, clear); ok {
		t.Fatal("damaged asynchronously")
	}
	if _, _, _, ok := spearBladeContact(state, dir, p.Vec2{}, p.Vec2{}, h0, h1, age, age, r, func(root, blade, hero p.Vec2) bool { return false }); ok {
		t.Fatal("occluded contact accepted")
	}
}

func TestSpear46ePhysicalWallAndTimedHit(t *testing.T) {
	for _, wall := range []bool{false, true} {
		w, h, e, m := spearArena(t)
		m.Dead = true
		o := w.Dungeon.Room(e.RoomID).Bounds.Center()
		e.Position = o
		h.Position = o.Add(p.Vec2{Y: 3.8})
		h.InvulnerableUntil = 0
		w.updateSpear(e, h, config.FixedDelta)
		if e.State != "spear_lunge" {
			t.Fatal(e.State)
		}
		if wall {
			w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: o.Add(p.Vec2{Y: .85}), Half: p.Vec2{X: 1, Y: .006}, Yaw: .12})
		}
		hp := h.Resources.HP
		wind, n := config.SpearTiming(e.State)
		for range wind + n - 1 {
			spearTick(w)
		}
		if wall {
			if h.Resources.HP != hp || e.Position.Y-o.Y > .42 {
				t.Fatal("wall did not stop the committed drive/physical blow", e.Position, h.Resources.HP)
			}
			continue
		}
		checkValue(t, hp-h.Resources.HP, e.Damage)
		if len(w.HitEffects) != 1 {
			t.Fatal("repeat hit", len(w.HitEffects))
		}
		hit := w.HitEffects[0]
		if !hit.Boss || hit.BossLead <= 0 || hit.BossLead > 1 || hit.Tick < uint64(wind) || hit.Tick >= uint64(wind+n) || hit.Position != h.Position {
			t.Fatal("damage not timed to the actual blade", hit)
		}
	}
}
