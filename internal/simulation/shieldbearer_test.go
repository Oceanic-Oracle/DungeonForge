package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"math"
	"testing"
)

func guardArena(t *testing.T, class p.ClassID) (*World, *Player, *Enemy, *Enemy) {
	t.Helper()
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("")
	if err = w.AddPlayer(1, "Hero", class); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	r := w.Dungeon.Room("shieldbearer")
	h.Position = r.Bounds.Center().Add(p.Vec2{X: 5})
	w.Step(config.FixedDelta)
	var g, a *Enemy
	for _, e := range w.Enemies {
		if e.Kind == p.Shieldbearer {
			g = e
		} else if e.Kind == p.SkeletonArcher {
			a = e
		}
	}
	if g == nil || a == nil {
		t.Fatalf("missing training pair: %+v", w.Enemies)
	}
	return w, h, g, a
}
func TestGuardBoardAndDamage50A(t *testing.T) {
	w, h, g, archer := guardArena(t, p.Ranger)
	c := g.Position
	g.Aim = c.Add(p.Vec2{Y: 1})
	archer.Position = c.Add(p.Vec2{Y: -1.6})
	g.State = config.GuardRaised
	for _, tc := range []struct {
		name         string
		deg, lateral float64
		cross        bool
	}{{"front", 0, 0, true}, {"inside", 54.99, .45, true}, {"outside", 55.01, 0, false}, {"leftInside", -54.99, -.48, true}, {"leftOutside", -55.01, -.4, false}, {"parallel", 90, 0, false}, {"back", 180, 0, false}, {"missEdge", 0, .53, false}} {
		rad := tc.deg * math.Pi / 180
		dir := p.Vec2{X: float32(math.Sin(rad)), Y: float32(math.Cos(rad))}
		b := c.Add(p.Vec2{X: config.GuardOffset + float32(tc.lateral), Y: config.GuardFront})
		if _, ok := shieldCrossing(g, b.Add(dir.Mul(2)), b.Sub(dir.Mul(2))); ok != tc.cross {
			t.Fatal(tc.name, ok)
		}
	}
	fire := func(x, y, aim float32, kind p.ProjectileKind, pierce bool) {
		t.Helper()
		shot := w.spawnProjectile(kind, h.ID, false, c.Add(p.Vec2{X: x, Y: y}), p.Vec2{Y: aim}, 75, 12, .06, .5)
		shot.Pierce = pierce
		for i := 0; i < 3; i++ {
			w.updateProjectiles(config.FixedDelta)
		}
		if _, ok := w.Projectiles[shot.ID]; ok {
			t.Fatal("unresolved shot")
		}
	}
	hp, other := g.HP, archer.HP
	h.Position = c.Add(p.Vec2{Y: 3})
	fire(0, 2.1, -1, p.Arrow, true)
	if len(w.HitEffects) != 1 || w.HitEffects[0].Absorbed != 12 || g.HP != hp || g.guardWear != 12 || archer.HP != other {
		t.Fatal("duplicate/ignored intercepted hit", w.HitEffects, g.guardWear)
	}
	// Same segment, but nearer body wins before the board.
	archer.Position = c.Add(p.Vec2{Y: 1.55})
	fire(0, 2.5, -1, p.Arrow, false)
	if archer.HP != other-12 || g.guardWear != 12 {
		t.Fatal("shield overrode a nearer body")
	}
	archer.Position = c.Add(p.Vec2{X: 2})
	// A sidewise ray travelling along the board cannot be intercepted. From behind,
	// neither the board nor the direct-damage sector may protect the wielder.
	h.Position = c.Add(p.Vec2{Y: -2.3})
	fire(0, -2, 1, p.Arrow, false)
	if g.HP != hp-12 || g.guardWear != 12 {
		t.Fatal("rear projectile blocked")
	}
	w.skillDamage(g, 10, h.ID, p.Cleave)
	if g.HP != hp-22 || g.guardWear != 12 {
		t.Fatal("area inherited directional guard")
	}
	h.Position = c.Add(p.Vec2{Y: 2})
	fire(0, 2, -1, p.Bolt, false)
	if g.guardWear != 24 || g.HP >= hp-22 || g.HP <= hp-34 {
		t.Fatal("bolt should hit body with partial protection")
	}
	// A point-blank muzzle already behind the board starts at the player, and
	// one arrow has one outcome even on the breaking hit.
	shot := w.spawnProjectile(p.Arrow, h.ID, false, c.Add(p.Vec2{Y: .63}), p.Vec2{Y: -1}, 30, 20, .06, 1)
	if shot.Position != h.Position {
		t.Fatal("muzzle skipped a crossed board")
	}
	for range 3 {
		w.updateProjectiles(config.FixedDelta)
	}
	if g.State != config.GuardBreak || len(w.HitEffects) != 6 {
		t.Fatal(g.State, len(w.HitEffects))
	}
	base := w.Tick
	for i := 1; i < config.GuardBreakTicks; i++ {
		w.Tick = base + uint64(i)
		w.updateShieldbearer(g, h, config.FixedDelta)
		if g.State != config.GuardBreak {
			t.Fatal("shortened break", i)
		}
	}
	w.Tick++
	w.updateShieldbearer(g, h, config.FixedDelta)
	if g.State != config.GuardRaised || g.guardWear != 0 {
		t.Fatal("guard not recovered")
	}
}
func TestGuardFormationAndLimitedBash50A(t *testing.T) {
	w, h, g, a := guardArena(t, p.Guardian)
	c := w.Dungeon.Room("shieldbearer").Bounds.Center()
	f := p.Vec2{X: 1}
	h.Position = c.Add(f.Mul(6))
	a.Position = c.Sub(f.Mul(4))
	g.Position = c.Add(p.Vec2{Y: 3})
	g.Aim = g.Position.Add(p.Vec2{Y: 1})
	g.State = config.GuardRaised
	first := shieldForward(g)
	w.Tick++
	w.updateShieldbearer(g, h, config.FixedDelta)
	if first.Dot(shieldForward(g)) < .9982 || first == shieldForward(g) {
		t.Fatal("turn teleported or froze")
	}
	for range 79 {
		w.Tick++
		w.updateShieldbearer(g, h, config.FixedDelta)
	}
	if g.Position.Distance(a.Position.Add(f.Mul(2.15))) > .25 {
		t.Fatal("failed to cover archer", g.Position, a.Position)
	}
	a.Dead = true
	if w.guardWard(g) != nil {
		t.Fatal("dead ward retained")
	}
	h.Position = g.Position.Add(shieldForward(g).Mul(1.13))
	baseHP := h.Resources.HP
	w.Tick++
	w.updateShieldbearer(g, h, config.FixedDelta)
	if g.State != config.GuardBash {
		t.Fatal(g.State)
	}
	start := w.Tick
	for i := 1; i < config.GuardWindTicks+config.GuardDriveTicks-1; i++ {
		w.Tick++
		w.updateShieldbearer(g, h, config.FixedDelta)
		if h.Resources.HP != baseHP {
			t.Fatal("invisible early contact", i)
		}
	}
	w.Tick++
	w.updateShieldbearer(g, h, config.FixedDelta)
	if h.Resources.HP == baseHP {
		t.Fatal("visible shield missed")
	}
	for j := 0; j < config.GuardOpenTicks; j++ {
		w.Tick++
		w.updateShieldbearer(g, h, config.FixedDelta)
		if g.State != config.GuardOpen {
			t.Fatal("front closed early", w.Tick-start)
		}
	}
	w.Tick++
	w.updateShieldbearer(g, h, config.FixedDelta)
	if g.State != config.GuardRaised {
		t.Fatal("never recovered")
	}
	// Two guards don't protect one another as wards. At range, even without
	// damage each must set the pavise down for the full recovery.
	b := w.spawnEnemy(w.Dungeon.Room(g.RoomID), dungeon.Spawn{Kind: p.Shieldbearer, Position: g.Position.Add(p.Vec2{Y: .9})})
	h.Position = c.Add(p.Vec2{X: 6})
	g.RootUntil, b.RootUntil = 1e6, 1e6
	g.Aim = g.Position.Add(f)
	b.Aim = b.Position.Add(f)
	g.PhaseTick, b.PhaseTick = w.Tick, w.Tick
	g.State, b.State = config.GuardRaised, config.GuardRaised
	bothOpen := 0
	for range config.GuardMaxHold + config.GuardOpenTicks {
		w.Tick++
		w.updateEnemies(config.FixedDelta)
		if g.State == config.GuardOpen && b.State == config.GuardOpen {
			bothOpen++
		}
	}
	if bothOpen != config.GuardOpenTicks || w.guardWard(b) != nil {
		t.Fatal("stacking guards locked out", bothOpen)
	}
}
func TestGuardBasicOnlyTraining50A(t *testing.T) {
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		t.Run(string(class), func(t *testing.T) {
			w, err := NewWorldWithLayout(p.TrainingSeed, dungeon.TrainingLayout(p.TrainingSeed))
			if err != nil {
				t.Fatal(err)
			}
			w.EnableTraining("")
			if err = w.AddPlayer(1, "Watch", class); err != nil {
				t.Fatal(err)
			}
			h := w.Players[1]
			input := func(move, aim p.Vec2) {
				t.Helper()
				if err := w.ApplyInput(h.ID, p.Input{Sequence: h.Input.Sequence + 1, Move: move, Aim: aim, Epoch: w.practice.Epoch}); err != nil {
					t.Fatal(err)
				}
			}
			// Start at the real hub. Skirt the two stone basins on the east edge, return
			// to the centre line for each doorway, then turn left at gallery I.
			for _, goal := range []p.Vec2{{Y: -11}, {X: 2.4, Y: -14}, {X: 2.4, Y: -22}, {Y: -25}, {Y: -29}, {X: 2.4, Y: -32}, {X: 2.4, Y: -40}, {Y: -43}, {Y: -58}, {Y: -83}, {X: -14, Y: -83}} {
				for i := 0; h.Position.Distance(goal) > .25; i++ {
					if i > 400 {
						t.Fatalf("blocked route at %v towards %v: %s", h.Position, goal, h.RoomID)
					}
					dir := goal.Sub(h.Position).Normalize()
					input(dir, dir)
					w.Step(config.FixedDelta)
				}
			}
			r := w.Dungeon.Room("shieldbearer")
			if r.State != dungeon.RoomActive || len(w.Enemies) != 2 {
				t.Fatal("no encounter via normal walk", r.State, w.Enemies)
			}
			start := w.Tick
			casts := 0
			battle := func() {
				for i := 0; i < 30*55; i++ {
					if r.State == dungeon.RoomCleared {
						return
					}
					if h.Dead || w.Players[1] != h {
						t.Fatal("died/moved to centre", class, w.Tick-start)
					}
					var target *Enemy
					for _, e := range w.Enemies {
						if e.Dead {
							continue
						}
						if target == nil || e.Position.Distance(h.Position) < target.Position.Distance(h.Position) {
							target = e
						}
					}
					if target == nil {
						w.Step(config.FixedDelta)
						continue
					}
					delta := target.Position.Sub(h.Position)
					dist := delta.Length()
					aim := delta.Normalize()
					move := p.Vec2{}
					if class == p.Guardian {
						if dist > 1.16 {
							move = aim
						} else {
							move = aim.Perp()
						}
					} else {
						if dist > 5.0 {
							move = aim
						}
						if dist < 3.1 {
							move = aim.Perp()
						}
					}
					if class != p.Guardian {
						aim = delta.Add(target.Velocity.Mul(min(.3, dist/19))).Normalize()
					}
					input(move, aim)
					if h.AttackCooldown <= 0 && dist < config.Classes[class].AttackRange+target.Radius {
						if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Sequence: h.LastActionSequence + 1, Epoch: w.practice.Epoch}); err == nil {
							casts++
						}
					}
					w.Step(config.FixedDelta)
				}
				t.Fatal("basic-only fight timed out")
			}
			battle()
			t.Logf("%s ordinary input hub→gallery→fight; clear in %.2fs with %.1f/%.1f HP; %d basics", class, float64(w.Tick-start)/30, h.Resources.HP, h.Resources.MaxHP, casts)
			if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionTraining, Sequence: h.LastActionSequence + 1, Epoch: w.practice.Epoch, Command: "repeat"}); err != nil {
				t.Fatal(err)
			}
			w.Step(config.FixedDelta)
			if w.Dungeon.Room("shieldbearer").State != dungeon.RoomActive || len(w.Enemies) != 2 {
				t.Fatal("ordinary Repeat lost formation")
			}
		})
	}
}

// Matched two-enemy room: prioritise the archer, strafe toward its flank, dash
// sideways only to evade an incoming arrow. No innate skill, upgrade or
// immortal mode; no hero/enemy mutation after entering the starting fixture.
func TestGuardTacticalPairs50A(t *testing.T) {
	for _, seed := range []int64{1, 15, 42} {
		for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
			for _, kind := range []p.EnemyKind{p.SkeletonWarrior, p.Shieldbearer} {
				layout := dungeon.TrainingLayout(seed)
				for _, r := range layout.Rooms {
					if r.ID == "shieldbearer" {
						r.Spawns[0].Kind = kind
					}
				}
				w, err := NewWorldWithLayout(seed, layout)
				if err != nil {
					t.Fatal(err)
				}
				w.EnableTraining("")
				if err := w.AddPlayer(1, "Watch", class); err != nil {
					t.Fatal(err)
				}
				h := w.Players[1]
				r := w.Dungeon.Room("shieldbearer")
				h.Position = r.Bounds.Center().Add(p.Vec2{X: 5.6})
				w.Step(config.FixedDelta)
				side := float32(1)
				evades := 0
				start := w.Tick
				attacks := 0
				for i := 0; i < 30*55; i++ {
					if r.State == dungeon.RoomCleared {
						break
					}
					if h.Dead || w.Players[1] != h {
						t.Fatalf("%d %s %s died after %d", seed, class, kind, w.Tick-start)
					}
					s := w.Snapshot()
					var target p.EnemyState
					for _, e := range s.Enemies {
						if !e.Dead && (target.ID == 0 || e.Kind == p.SkeletonArcher) {
							target = e
						}
					}
					if target.ID == 0 {
						w.Step(config.FixedDelta)
						continue
					}
					delta := target.Position.Sub(h.Position)
					dist := delta.Length()
					dir := delta.Normalize()
					reach := float32(4.0)
					if class == p.Guardian {
						reach = 1.38
					}
					tangent := dir.Perp().Mul(side)
					if !w.Dungeon.CanOccupy(h.Position.Add(tangent.Mul(1.25)), config.PlayerRadius) {
						side = -side
						tangent = dir.Perp().Mul(side)
					}
					move := tangent.Mul(.98)
					if dist > reach {
						move = tangent.Mul(.70).Add(dir.Mul(.92)).Normalize()
					} else if dist < .9 {
						move = tangent.Sub(dir.Mul(.52)).Normalize()
					}
					// React to an actual arrow, not a future attack. Choose whichever
					// lateral escape has more free floor (the same collision model as dash).
					hazard := false
					for _, shot := range s.Projectiles {
						if !shot.Hostile || shot.Kind != p.Arrow {
							continue
						}
						incoming := shot.Velocity.Normalize()
						rel := h.Position.Sub(shot.Position)
						ahead := rel.Dot(incoming)
						if ahead < .2 || ahead > 4.9 || math.Abs(float64(rel.Dot(incoming.Perp()))) > .72 {
							continue
						}
						dodge := incoming.Perp()
						if dodge.Dot(move) < 0 {
							dodge = dodge.Mul(-1)
						}
						if w.Dungeon.Move(h.Position, dodge.Mul(2), config.PlayerRadius).Distance(h.Position) < 1.3 {
							dodge = dodge.Mul(-1)
						}
						move = dodge
						hazard = true
						break
					}
					aim := dir
					if class != p.Guardian {
						aim = delta.Add(target.Velocity.Mul(min(.3, dist/19))).Normalize()
					}
					if err := w.ApplyInput(h.ID, p.Input{Sequence: h.Input.Sequence + 1, Move: move, Aim: aim, Epoch: w.practice.Epoch}); err != nil {
						t.Fatal(err)
					}
					act := func(k p.ActionKind) bool {
						return w.ApplyAction(h.ID, p.Action{Kind: k, Sequence: h.LastActionSequence + 1, Epoch: w.practice.Epoch}) == nil
					}
					if hazard && h.DashCooldown <= 0 && act(p.ActionDash) {
						evades++
					}
					if h.AttackCooldown <= 0 && dist < config.Classes[class].AttackRange+config.Monsters[target.Kind].Radius && act(p.ActionAttack) {
						attacks++
					}
					w.Step(config.FixedDelta)
				}
				if r.State != dungeon.RoomCleared {
					t.Fatal("failed", seed, class, kind, r.State, h.Resources.HP)
				}
				t.Logf("seed=%d pair=%s+archer class=%s t=%.2f HP=%.1f/%.0f basics=%d actual_dashes=%d", seed, kind, class, float64(w.Tick-start)/30, h.Resources.HP, h.Resources.MaxHP, attacks, evades)
			}
		}
	}
}
func TestGuardNarrowLaneAndRaiseOnce50A(t *testing.T) {
	w, h, g, a := guardArena(t, p.Guardian)
	r := w.Dungeon.Room(g.RoomID)
	// Two actual collidable cage props leave a narrow walkable aisle. The
	// guard may prefer its support but must never tunnel through that cover.
	c := r.Bounds.Center()
	for _, s := range []float32{-1, 1} {
		w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Kind: dungeon.Cage, Radius: 1.55, Position: c.Add(p.Vec2{X: 2 * s})})
	}
	a.Position = c.Add(p.Vec2{Y: 3.2})
	h.Position = c.Add(p.Vec2{Y: -5.5})
	g.Position = c.Add(p.Vec2{Y: -2.2})
	g.Aim = g.Position.Add(p.Vec2{Y: -1})
	g.State = config.GuardRaised
	for range 75 {
		w.Tick++
		prev := g.Position
		w.updateShieldbearer(g, h, config.FixedDelta)
		if !w.Dungeon.CanOccupy(g.Position, g.Radius) || prev.Distance(g.Position) > .083 {
			t.Fatal("unphysical narrow passage", prev, g.Position)
		}
	}
	if g.Position.Distance(c.Add(p.Vec2{Y: 1.05})) > .35 {
		t.Fatal("failed narrow aisle", g.Position)
	}
	w.damageEnemy(g, 9999, h.ID)
	caster := w.spawnEnemy(r, dungeon.Spawn{Kind: p.Necromancer, Position: c.Add(p.Vec2{Y: 4.7})})
	caster.State = p.RaiseDead
	caster.HealTargetID = g.ID
	caster.ImpactTick = w.Tick
	w.resolveDarkCasts()
	var raised *Enemy
	for _, it := range w.Enemies {
		if it.raisedBy == caster.ID && it.Kind == p.Shieldbearer {
			raised = it
		}
	}
	if !g.consumed || raised == nil || raised.State != p.Emerging || raised.HP != raised.MaxHP*.7 {
		t.Fatal("unexpected resurrection")
	}
	raised.State = config.GuardOpen
	w.damageEnemy(raised, 9999, h.ID)
	if target, kind := w.graveTarget(caster, h); target != nil && kind == p.RaiseDead {
		t.Fatal("double resurrection")
	}
}
func TestGuardSimultaneousArrowsAndInterrupt50A(t *testing.T) {
	w, h, g, a := guardArena(t, p.Ranger)
	c := g.Position
	g.Aim = c.Add(p.Vec2{Y: 1})
	g.State = config.GuardRaised
	g.guardWear = config.GuardCapacity - 1
	h.Position = c.Add(p.Vec2{Y: 4})
	a.Position = c.Add(p.Vec2{Y: -1.6})
	base := g.HP
	for _, dmg := range []float32{8, 20} {
		w.spawnProjectile(p.Arrow, h.ID, false, c.Add(p.Vec2{Y: 1.55}), p.Vec2{Y: -1}, 80, dmg, .08, 1)
	}
	w.updateProjectiles(config.FixedDelta)
	if g.State != config.GuardBreak || g.HP != base-20 || len(w.HitEffects) != 2 || w.HitEffects[0].Absorbed != 8 || w.HitEffects[1].Damage != 20 {
		t.Fatal(g.State, g.HP, w.HitEffects)
	}
	g.interrupt(w.Tick)
	w.Tick++
	w.updateShieldbearer(g, h, config.FixedDelta)
	if g.State != config.GuardBreak {
		t.Fatal("external interrupt shortened break")
	}
}
