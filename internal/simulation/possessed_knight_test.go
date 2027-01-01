package simulation

import (
	c "dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
	"testing"
)

func knightArena(t *testing.T, classes ...p.ClassID) (*World, *Enemy, []*Player) {
	t.Helper()
	w, err := NewWorldWithLayout(15, d.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	if len(classes) == 1 {
		w.EnableTraining("off")
	} // multiplayer fixture uses the same legal leaf without enabling the solo-only training session
	room := w.Dungeon.Room("possessed_knight")
	var hs []*Player
	for i, class := range classes {
		id := p.EntityID(i + 1)
		if err = w.AddPlayer(id, fmt.Sprint("Duelist", i), class); err != nil {
			t.Fatal(err)
		}
		h := w.Players[id]
		h.Position = room.Bounds.Center().Add(p.Vec2{X: float32(i) * .78, Y: 2.05})
		hs = append(hs, h)
	}
	w.Step(c.FixedDelta)
	for _, e := range w.Enemies {
		if e.Kind == p.PossessedKnight {
			return w, e, hs
		}
	}
	t.Fatal("no knight in new duel leaf", w.Enemies)
	return nil, nil, nil
}
func TestKnightDuelAllClasses50C(t *testing.T) {
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		for _, wait := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/wait=%v", class, wait), func(t *testing.T) {
				w, e, heroes := knightArena(t, class)
				h := heroes[0]
				casts, windows, parries := 0, 0, 0
				prev := ""
				for ticks := 0; ticks < 5000 && !e.Dead && !h.Dead; ticks++ {
					d := e.Position.Sub(h.Position)
					dir := d.Normalize()
					var move p.Vec2
					if d.Length() > 1.75 {
						move = dir
					}
					// For wait-and-punish, leave the declared attack lane around the planted opponent.
					if wait && (e.State == c.KnightFirst || e.State == c.KnightSecond || e.State == c.KnightRiposte) {
						move = dir.Perp()
						if d.Length() > 2.25 {
							move = move.Add(dir.Mul(.6)).Normalize()
						}
					}
					if err := w.ApplyInput(h.ID, p.Input{Epoch: 1, Sequence: h.Input.Sequence + 1, Aim: dir, Move: move}); err != nil {
						t.Fatal(err)
					}
					open := e.State == c.KnightOpen || e.State == c.KnightMiss
					if open && prev != e.State {
						windows++
					}
					if e.State == c.KnightRiposte && prev != e.State {
						parries++
					}
					if (!wait || open) && h.AttackCooldown <= 0 && !h.AttackPending && (class != p.Guardian || d.Length() < 2.4) {
						if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Epoch: 1, Sequence: h.LastActionSequence + 1}); err != nil {
							t.Fatal(err)
						}
						casts++
					}
					prev = e.State
					w.Step(c.FixedDelta)
				}
				if !e.Dead || h.Dead || casts == 0 || wait && windows == 0 {
					t.Fatalf("tick%d hp %.1f knight %.1f state %s casts%d windows%d", w.Tick, h.Resources.HP, e.HP, e.State, casts, windows)
				}
				t.Logf("real Step/actions, ticks=%d HP=%.2f/%.0f attacks=%d open windows=%d ripostes=%d", w.Tick, h.Resources.HP, h.Resources.MaxHP, casts, windows, parries)
			})
		}
	}
}
func TestKnightGuardBoundariesAndSources50C(t *testing.T) {
	for _, cs := range []struct {
		age   uint64
		dir   p.Vec2
		block bool
	}{{15, p.Vec2{Y: 1}, false}, {16, p.Vec2{Y: 1}, true}, {28, p.Vec2{Y: 1}, true}, {29, p.Vec2{Y: 1}, false}, {20, p.Vec2{X: 1}, false}, {20, p.Vec2{Y: -1}, false}} {
		w, e, hs := knightArena(t, p.Guardian)
		h := hs[0]
		w.Tick = e.PhaseTick + cs.age
		w.Time = float32(w.Tick) * c.FixedDelta
		e.StrikeDirection = p.Vec2{Y: 1}
		h.Position = e.Position.Add(cs.dir.Mul(1.3))
		h.AttackRange = 2
		h.AttackAim = cs.dir.Mul(-1)
		w.swing(h, 11)
		if (e.HP == e.MaxHP) != cs.block || (e.State == c.KnightRiposte) != cs.block {
			t.Fatal(cs, e.HP, e.State)
		}
		if cs.block {
			w.swing(h, 11)
			if e.HP != e.MaxHP-11 {
				t.Fatal("second simultaneous direct contact was consumed")
			}
		}
	}
	w, e, hs := knightArena(t, p.Ranger)
	w.Tick = e.PhaseTick + c.KnightParryStart
	w.Time = float32(w.Tick) * c.FixedDelta
	// Direct and splash from the same skill must not be classified by SkillID.
	w.skillDamage(e, 3, hs[0].ID, p.PowerShot)
	w.skillDamage(e, 4, hs[0].ID, p.HolyFire)
	if e.HP != e.MaxHP-7 || e.State != c.KnightGuard {
		t.Fatal(e.HP, e.State)
	}
}
func TestKnightArrowQueueTargetsAndReconnect50C(t *testing.T) {
	for rep := 0; rep < 12; rep++ {
		w, e, hs := knightArena(t, p.Ranger, p.Cleric)
		h, other := hs[0], hs[1]
		w.Tick = e.PhaseTick + c.KnightParryStart
		w.Time = float32(w.Tick) * c.FixedDelta
		e.StrikeDirection = p.Vec2{Y: 1}
		// The older arrow comes from a distinct bearing; its owner has already moved behind.
		d := p.Vec2{X: .51, Y: .86}.Normalize()
		h.Position = e.Position.Sub(d.Mul(2))
		shot := func(o *Player, v p.Vec2, hp float32, kind p.ProjectileKind) {
			w.spawnProjectile(kind, o.ID, false, e.Position.Add(v.Mul(.72)), v.Mul(-1), 25, hp, .09, 2)
		}
		shot(h, d, 8, p.PowerArrow)
		shot(other, p.Vec2{Y: 1}, 17, p.Arrow)
		w.updateProjectiles(c.FixedDelta)
		if e.HP != e.MaxHP-17 || e.State != c.KnightRiposte || e.StrikeDirection.Distance(d) > .001 || len(w.Projectiles) != 0 {
			t.Fatal(e.HP, e.StrikeDirection, e.State, len(w.Projectiles))
		}
		fixed := e.StrikeDirection
		w.RemovePlayer(h.ID)
		if err := w.AddPlayer(44, h.Name, h.Class); err != nil {
			t.Fatal(err)
		}
		e.Taunter = other.ID
		e.TauntUntil = w.Time + 5
		other.Position = e.Position.Add(p.Vec2{X: -4})
		hp := other.Resources.HP
		for range 37 {
			w.Step(c.FixedDelta)
			if e.StrikeDirection.Distance(fixed) > .0001 {
				t.Fatal("retargeted in committed reply", e.State)
			}
		}
		if other.Resources.HP != hp || e.State != c.KnightOpen {
			t.Fatal("escaped target was hit or repeated reply", e.State, other.Resources.HP)
		}
	}
}
func TestKnightInterruptOrKillRiposte50C(t *testing.T) {
	for _, kill := range []bool{false, true} {
		w, e, hs := knightArena(t, p.Guardian)
		h := hs[0]
		w.Tick = e.PhaseTick + 20
		w.Time = float32(w.Tick) * c.FixedDelta
		if !w.knightParry(e, p.Vec2{Y: 1}, 4) {
			t.Fatal("no positive guard")
		}
		if kill {
			w.skillDamage(e, 200, h.ID, p.Wave)
		} else {
			w.applySkill(h, p.Shout, p.Vec2{Y: -1}, h.Position)
			if e.State != "stunned" {
				t.Fatal(e.State)
			}
		}
		hp := h.Resources.HP
		for range 26 {
			w.Step(c.FixedDelta)
		}
		if h.Resources.HP != hp || e.State == c.KnightRiposte {
			t.Fatal("old reply survived control", e.State, h.Resources.HP)
		}
	}
}
func TestKnightGuardianCounterStops50C(t *testing.T) {
	w, e, hs := knightArena(t, p.Guardian)
	h := hs[0]
	w.Tick = e.PhaseTick + 18
	w.Time = float32(w.Tick) * c.FixedDelta
	h.Position = e.Position.Add(p.Vec2{Y: 1.5})
	if !w.knightParry(e, p.Vec2{Y: 1}, 12) {
		t.Fatal("expected guard")
	}
	start := w.Tick
	for w.Tick < start+19 {
		w.Step(c.FixedDelta)
	}
	w.applySkill(h, p.Riposte, p.Vec2{Y: -1}, e.Position)
	before, hp := e.HP, h.Resources.HP
	for w.Tick < start+34 {
		w.Step(c.FixedDelta)
	}
	if e.State != c.KnightOpen || e.HP >= before || h.Resources.HP != hp {
		t.Fatal("mutual counters must stop after guardian's one return", e.State, e.HP, h.Resources.HP, hp)
	}
}

// Integration regression: one trajectory has one first contact even with BOTH
// v20 guard types inside this controlled room. Shield wear and riposte must never
// both be paid by the same arrow, nor allow piercing through the nearer guard.
func TestKnightAndShieldSeparateGuards50C(t *testing.T) {
	for _, knightFirst := range []bool{false, true} {
		w, h, shield, archer := guardArena(t, p.Ranger)
		room := w.Dungeon.Room(shield.RoomID)
		center := room.Bounds.Center()
		h.Position = center.Add(p.Vec2{Y: 3.1})
		archer.Position = center.Add(p.Vec2{X: -4})
		k := w.spawnEnemy(room, d.Spawn{Kind: p.PossessedKnight, Position: center.Add(p.Vec2{Y: -1.5})})
		shield.Position = center
		if knightFirst {
			k.Position, shield.Position = shield.Position, k.Position
		}
		front := p.Vec2{Y: 1}
		w.Tick = 100
		w.Time = float32(w.Tick) * c.FixedDelta
		k.State, k.PhaseTick, k.StrikeDirection, k.Aim = c.KnightGuard, 80, front, k.Position.Add(front)
		shield.State, shield.StrikeDirection, shield.Aim = c.GuardRaised, front, shield.Position.Add(front)
		shot := w.spawnProjectile(p.Arrow, h.ID, false, h.Position, front.Mul(-1), 75, 12, .06, .5)
		shot.Pierce = true
		for range 4 {
			w.updateProjectiles(c.FixedDelta)
		}
		if k.HP != k.MaxHP || len(w.Projectiles) != 0 || len(w.HitEffects) != 1 || shield.HP != shield.MaxHP {
			t.Fatal(knightFirst, k.HP, shield.HP, w.HitEffects)
		}
		if knightFirst {
			if k.State != c.KnightRiposte || shield.guardWear != 0 {
				t.Fatal("unreached shield also consumed", shield.guardWear, k.State)
			}
		} else if k.State != c.KnightGuard || shield.guardWear != 12 {
			t.Fatal("rear knight intercepted through shield", k.State, shield.guardWear)
		}
	}
}
