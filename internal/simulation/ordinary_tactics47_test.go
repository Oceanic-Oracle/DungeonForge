package simulation

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestOrdinaryPriestHealCanBeBrokenWithoutControl47(t *testing.T) {
	w, h, e, a := clericTestWorld(t)
	w.updateCleric(e, h, config.FixedDelta)
	w.damageEnemy(e, 11, h.ID)
	w.updateCleric(e, h, config.FixedDelta)
	if a.HP != 40 || e.State == "heal" || e.HealTargetID != 0 || e.HealCharges != 3 || e.HealCooldown < 4 {
		t.Fatalf("free heal/instant retry: %v", e)
	}
	for i := 0; i < 33; i++ {
		w.updateCleric(e, h, config.FixedDelta)
	}
	if a.HP != 40 || e.HealCharges != 3 {
		t.Fatal("healed after interruption")
	}
}
func TestRatPairWidensBeforeContact47(t *testing.T) {
	w, h, a := swarmFight(t, p.BoneRat)
	h.Position = a.Position.Add(p.Vec2{Y: 6})
	h.Velocity = p.Vec2{Y: 2}
	a.TargetID = h.ID
	b := *a
	b.ID = w.newID()
	w.Enemies[b.ID] = &b
	w.updateSwarm(a, h, config.FixedDelta)
	w.updateSwarm(&b, h, config.FixedDelta)
	if a.Velocity.X*b.Velocity.X >= 0 || a.Velocity.Y <= 0 || b.Velocity.Y <= 0 {
		t.Fatal("rats did not claim distinct wings", a.Velocity, b.Velocity)
	}
}
func TestOrdinaryHunterCutsAcrossStride47(t *testing.T) {
	for _, kind := range []p.EnemyKind{p.Ghoul, p.Spirit, p.ExplodingSkull} {
		for _, sgn := range []float32{-1, 1} {
			w, h, e := swarmFight(t, kind)
			h.Position = e.Position.Add(p.Vec2{Y: 6.5})
			h.Velocity = p.Vec2{X: sgn * 3}
			e.TargetID = h.ID
			switch kind {
			case p.Ghoul:
				w.updateUndead(e, h, config.FixedDelta)
			case p.Spirit:
				e.DodgeCooldown = 0
				w.updateSpirit(e, h, config.FixedDelta)
			case p.ExplodingSkull:
				w.updateSwarm(e, h, config.FixedDelta)
			}
			if e.Velocity.X*sgn <= 0 {
				t.Fatalf("%s didn't anticipate move (heading %v, v %v)", kind, sgn, e.Velocity)
			}
			if kind == p.Spirit {
				orig := e.StrikeDirection
				h.Velocity.X *= -1
				w.updateSpirit(e, h, config.FixedDelta)
				if e.StrikeDirection != orig {
					t.Fatal("veil changes course after commitment")
				}
			}
		}
	}
}

// A normal running hero reaches the patch when it becomes armed, not seven
// ticks before. Reversing during the throw must cleanly beat the same placement.
func TestSnareThreatensStrideButCanBeDodged47(t *testing.T) {
	for _, turn := range []bool{false, true} {
		w, h, e := swarmFight(t, p.SkeletonArcher)
		r := w.Dungeon.Room(e.RoomID)
		e.Position = r.Bounds.Center().Add(p.Vec2{Y: 3})
		h.Position = r.Bounds.Center().Add(p.Vec2{X: -4, Y: -2})
		h.Velocity = p.Vec2{X: config.PlayerSpeed}
		point, ok := w.archerTrapLanding(e, h)
		if !ok {
			t.Fatal("no forward patch in clear fixture")
		}
		snare := &Trap{ID: w.newID(), Position: point, OwnerID: e.ID, Hostile: true, Life: 20, ArmTime: config.ArcherTrapWindup + config.ArcherTrapArming}
		w.Traps[snare.ID] = snare
		for i := range 53 {
			if turn && i == 14 {
				h.Velocity = p.Vec2{Y: config.PlayerSpeed}
			}
			h.Position = w.Dungeon.Move(h.Position, h.Velocity.Mul(config.FixedDelta), config.PlayerRadius)
			w.updateTraps(config.FixedDelta)
		}
		if snare.Triggered == turn {
			t.Fatalf("turn %v, triggered %v, landing %v, final pos %v", turn, snare.Triggered, point, h.Position)
		}
	}
}

func TestSpiritAndGhoulWaitOutShieldWindup47(t *testing.T) {
	for _, kind := range []p.EnemyKind{p.Spirit, p.Ghoul} {
		w, h, e := swarmFight(t, kind)
		e.DodgeCooldown = 4
		e.TargetID = h.ID
		guard := &Enemy{ID: w.newID(), Kind: p.SkeletonWarrior, RoomID: e.RoomID, Position: e.Position.Add(p.Vec2{X: 1}), TargetID: h.ID, State: "stun_attack", AttackPending: true, AttackStuns: true}
		w.Enemies[guard.ID] = guard
		if kind == p.Spirit {
			w.updateSpirit(e, h, config.FixedDelta)
		} else {
			w.updateUndead(e, h, config.FixedDelta)
		}
		if e.State == "scream" || e.State == "bite_ready" {
			t.Fatal("overlapped shield windup:", kind)
		}
	}
}

func TestSpiritPairSharesOneHeavyWindup47(t *testing.T) {
	w, h, lead := spiritArena(t, true)
	stepTo(w, 1)
	if lead.State != "scream" || lead.ImpactTick != 1+config.SpiritScreamWindup || lead.TargetID != h.ID {
		t.Fatalf("expected deterministic first caster: %v", lead)
	}
	for _, other := range w.Enemies {
		if other != lead && (other.State != "cast_orb" || other.TargetID != h.ID || other.ImpactTick != 1+config.SpiritOrbWindup) {
			t.Fatalf("second spirit didn't use its weaker attack: %v", other)
		}
	}
	for w.Tick < 1+config.SpiritScreamWindup {
		if w.incapacitated(h) {
			t.Fatal("fear during warning")
		}
		for _, other := range w.Enemies {
			if other != lead && other.State == "scream" {
				t.Fatal("second simultaneous fear")
			}
		}
		w.Step(config.FixedDelta)
	}
	if fear := h.conditions[p.Fear]; fear.Source != lead.ID || fear.Start != w.Tick || fear.End != w.Tick+config.SpiritFearTicks {
		t.Fatal("fear timing/source changed", fear)
	}
}
