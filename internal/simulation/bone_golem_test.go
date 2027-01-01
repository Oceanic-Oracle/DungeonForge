package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"

	"fmt"

	"testing"
)

func golemArena(t *testing.T, classes ...p.ClassID) (*World, *dungeon.Room, *Enemy) {
	t.Helper()
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	if len(classes) == 1 {
		w.EnableTraining("off")
	}
	r := w.Dungeon.Room("bone_golem")
	for i, class := range classes {
		id := p.EntityID(1 + i)
		if err = w.AddPlayer(id, string(class), class); err != nil {
			t.Fatal(err)
		}
		w.Players[id].Position = r.Bounds.Center().Add(p.Vec2{X: float32(i-1) * 1.3, Y: 4})
	}
	w.Step(config.FixedDelta)
	for _, e := range w.Enemies {
		if e.Kind == p.BoneGolem {
			return w, r, e
		}
	}
	t.Fatal("no golem in its own hall")
	return nil, nil, nil
}
func golemShards(w *World) []*Enemy {
	var a []*Enemy
	for _, e := range w.Enemies {
		if e.golemShard {
			a = append(a, e)
		}
	}
	return a
}
func TestGolemThresholds50E(t *testing.T) {
	for _, tc := range []struct {
		name string
		hits []float32
		bits uint8
		adds int
	}{{"above65", []float32{94.49}, 0, 0}, {"exact65", []float32{94.5}, 1, 1}, {"above30", []float32{188.99}, 1, 1}, {"exact30", []float32{189}, 3, 2}, {"two-at-once", []float32{255}, 3, 2}, {"lethal", []float32{270}, 3, 0}, {"lethal-after-split", []float32{95, 175}, 3, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			w, r, e := golemArena(t, p.Guardian)
			for _, d := range tc.hits {
				w.damageEnemy(e, d, 1)
			}
			adds := golemShards(w)
			if e.golemBreaks != tc.bits || len(adds) != tc.adds {
				t.Fatalf("bits/adds=%d/%d want %d/%d", e.golemBreaks, len(adds), tc.bits, tc.adds)
			}
			for _, m := range adds {
				if m.Kind != p.SkeletonWarrior || m.Elite || m.HP != config.Monsters[p.SkeletonWarrior].MaxHP || m.RoomID != r.ID || m.raisedBy != 0 || !w.Dungeon.CanOccupy(m.Position, m.Radius) || m.Position.Distance(e.Position) <= m.Radius+e.Radius {
					t.Fatal("illegal shard")
				}
			}
			h := w.Players[1]
			if h.stats.Damage != e.MaxHP-e.HP {
				t.Fatal("damage credit", h.stats.Damage, e.HP)
			}
			for range 4 {
				s := w.Snapshot()
				buf, err := p.EncodeDatagram(p.Datagram{Snapshot: &s})
				if err != nil {
					t.Fatal(err)
				}
				recv, err := p.DecodeDatagram(buf)
				if err != nil || recv.Snapshot == nil {
					t.Fatal("decode", err)
				}
				decoded := recv.Snapshot
				found := false
				for _, v := range decoded.Enemies {
					if v.ID == e.ID {
						found = true
						if v.GolemBreaks != tc.bits || v.GolemMantleTick != e.golemMantleTick || v.GolemBreastTick != e.golemBreastTick {
							t.Fatal("wire state")
						}
					}
				}
				if !found {
					t.Fatal("gone")
				}
			}
			if !e.Dead && e.golemBreaks == 3 {
				e.HP = e.MaxHP
				w.damageEnemy(e, e.MaxHP-1, 1)
				if len(golemShards(w)) != tc.adds {
					t.Fatal("healing rearmed")
				}
			}
		})
	}
}
func TestGolemClearCapAndReset50E(t *testing.T) {
	all := []p.ClassID{p.Guardian, p.Ranger, p.Cleric}
	for n := 1; n <= 3; n++ {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			w, r, e := golemArena(t, all[:n]...)
			w.damageEnemy(e, 189, 1)
			w.damageEnemy(e, 808, 1)
			w.checkCombatEnd()
			if r.State != dungeon.RoomActive || w.totals.Rooms != 0 || w.Players[1].stats.Kills != 1 {
				t.Fatal("early clear")
			}
			adds := golemShards(w)
			if len(adds) != 2 {
				t.Fatal("expected 2")
			}
			// Test corpses and kill credit; ordinary full-HP warriors must emerge first.
			for _, m := range adds {
				m.State = "move"
				w.damageEnemy(m, 200, 1)
				w.damageEnemy(m, 200, 1)
			}
			w.checkCombatEnd()
			w.checkCombatEnd()
			if r.State != dungeon.RoomCleared || w.totals.Rooms != 1 || w.Players[1].stats.Kills != 3 || w.Players[1].stats.Damage != 510 {
				t.Fatalf("clear/credit %s %+v %+v", r.State, w.totals, w.Players[1].stats)
			}
			if n == 1 {
				h := w.Players[1]
				if err := w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Command: "repeat", Epoch: w.practice.Epoch, Sequence: h.LastActionSequence + 1}); err != nil {
					t.Fatal(err)
				}
				// Re-enter the hall after resetting. Do not silently pass an empty room.
				w.Players[1].Position = w.Dungeon.Room("bone_golem").Bounds.Center().Add(p.Vec2{Y: 3})
				w.Step(config.FixedDelta)
				found := false
				for _, ee := range w.Enemies {
					if ee.Kind == p.BoneGolem {
						found = true
						if ee.golemBreaks != 0 || ee.HP != ee.MaxHP {
							t.Fatal("rearm failed")
						}
						w.damageEnemy(ee, 189, 1)
						if len(golemShards(w)) != 2 {
							t.Fatal("fresh life")
						}
					}
				}
				if !found {
					t.Fatal("missing repeated encounter")
				}
			}
			w, r, e = golemArena(t, all[:n]...)
			for j := 1; j < config.MazeWaveLimit(n); j++ {
				w.spawnEnemy(r, dungeon.Spawn{Kind: p.BoneRat, Position: r.Bounds.Center().Add(p.Vec2{Y: 6, X: float32(j) - 2})})
			}
			w.damageEnemy(e, 189, 1)
			if e.golemBreaks != 3 || len(golemShards(w)) != 0 {
				t.Fatal("cap")
			}
			for _, m := range w.Enemies {
				if m != e {
					m.Dead = true
				}
			}
			e.HP = e.MaxHP
			w.damageEnemy(e, 200, 1)
			if len(golemShards(w)) != 0 {
				t.Fatal("blocked release delayed")
			}
		})
	}
	w, r, e := golemArena(t, p.Guardian)
	w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Kind: dungeon.Column, Position: e.Position, Radius: 4})
	w.damageEnemy(e, 189, 1)
	if len(golemShards(w)) != 0 || e.golemBreaks != 3 {
		t.Fatal("no floor must fizzle")
	}
	_ = r
}
func TestGolemLaneAndCounters50E(t *testing.T) {
	w, r, e := golemArena(t, p.Guardian, p.Ranger, p.Cleric)
	c := r.Bounds.Center()
	h := w.Players[1]
	// Approach from the opposite side of a real cylindrical column; keep radius.
	col := dungeon.Prop{Kind: dungeon.Column, Position: c.Add(p.Vec2{Y: 3}), Radius: .82}
	w.Dungeon.Props = append(w.Dungeon.Props, col)
	e.Position = c
	for _, pl := range w.Players {
		pl.Position = c.Add(p.Vec2{Y: 6})
		pl.RoomID = r.ID
	}
	for range 270 {
		w.Step(config.FixedDelta)
		if !w.Dungeon.CanOccupy(e.Position, e.Radius) {
			t.Fatal("overlap", e.Position)
		}
		if e.ImpactTick != 0 {
			break
		}
	}
	if e.ImpactTick == 0 {
		t.Fatalf("cannot route past column: %v vs %v", e.Position, h.Position)
	}
	// At an edge, slam hits standing hero, not the side or rear. Check sweep
	// across all six sub-arcs likewise, never striking one hero multiple times.
	for _, attack := range []string{config.GolemSlam, config.GolemSweep} {
		w, r, e = golemArena(t, p.Guardian, p.Ranger, p.Cleric)
		e.Position = p.Vec2{X: r.Bounds.Min.X + e.Radius + .3, Y: r.Bounds.Center().Y}
		e.StrikeDirection = p.Vec2{X: 1}
		e.Aim = e.Position.Add(e.StrikeDirection)
		e.State = attack
		e.ImpactTick = w.Tick + 8
		e.PhaseTick = w.Tick
		e.golemHurt = nil
		places := []p.Vec2{{Y: 1.55}, {X: 2.55, Y: 1.5}, {Y: -1}}
		for i, q := range places {
			w.Players[p.EntityID(i+1)].Position = golemWorld(e, q)
		}
		before := w.Players[1].Resources.HP
		for range 10 {
			w.Tick++
			w.resolveGolems()
		}
		d := before - w.Players[1].Resources.HP
		if d <= 0 || d > e.Damage*1.45 {
			t.Fatalf("%s damage %.1f", attack, d)
		}
		for _, id := range []p.EntityID{2, 3} {
			if w.Players[id].Resources.HP != w.Players[id].Resources.MaxHP {
				t.Fatal("side or rear hit", attack, id)
			}
		}
	}
}
func TestGolemPlayerInputs50E(t *testing.T) {
	groups := [][]p.ClassID{{p.Guardian}, {p.Ranger}, {p.Cleric}, {p.Guardian, p.Ranger}, {p.Guardian, p.Ranger, p.Cleric}}
	for _, group := range groups {
		t.Run(fmt.Sprint(group), func(t *testing.T) {
			w, r, _ := golemArena(t, group...)
			c := r.Bounds.Center()
			epoch := uint64(0)
			if w.practice != nil {
				epoch = w.practice.Epoch
			}
			for i := 1; i < 30*130 && r.State == dungeon.RoomActive && !w.Defeat; i++ {
				for _, h := range w.sortedPlayers() {
					if h.Dead {
						continue
					}
					var target *Enemy
					nearest := float32(1e6)
					for _, e := range w.Enemies {
						if e.Dead || e.RoomID != r.ID || !e.targetable() {
							continue
						}
						d := e.Position.Distance(h.Position)
						if d < nearest || d == nearest && target != nil && e.ID < target.ID {
							nearest, target = d, e
						}
					}
					aim := h.Aim
					move := p.Vec2{}
					if target != nil {
						aim = target.Position.Sub(h.Position).Normalize()
						if h.Class == p.Guardian {
							if nearest > 2.42 {
								move = aim
							} else if nearest < 1.6 {
								move = aim.Mul(-.48).Add(aim.Perp().Mul(.72))
							} else {
								move = aim.Perp().Mul(.73)
							}
						} else {
							radial := h.Position.Sub(c)
							if radial.Length() < .01 {
								radial = p.Vec2{Y: 1}
							}
							move = radial.Normalize().Perp().Add(radial.Normalize().Mul(max(-.7, min(.7, (6.5-radial.Length())*.65))))
						}
					}
					seq := uint32(i)
					if err := w.ApplyInput(h.ID, p.Input{Epoch: epoch, Sequence: seq, Move: move, Aim: aim}); err != nil {
						t.Fatal(err)
					}
					if target != nil && h.AttackCooldown <= 0 && !w.incapacitated(h) && (h.Class != p.Guardian || nearest < 3.12) {
						_ = w.ApplyAction(h.ID, p.Action{Epoch: epoch, Kind: p.ActionAttack, Sequence: h.LastActionSequence + 1, AimPoint: target.Position, HasAim: true})
					}
				}
				w.Step(config.FixedDelta)
			}
			if r.State != dungeon.RoomCleared || w.totals.Rooms != 1 {
				for _, e := range w.Enemies {
					t.Log(e.Kind, e.HP)
				}
				for _, h := range w.Players {
					t.Log(h.Class, h.Resources.HP)
				}
				t.Fatalf("failed %s %d", r.State, w.Tick)
			}
			for _, h := range w.sortedPlayers() {
				t.Logf("%s %.1fs HP %.1f damage %.1f, %d kills", h.Class, float64(w.Tick)/p.TickRate, h.Resources.HP, h.stats.Damage, h.stats.Kills)
			}

		})
	}
}

// Open-room test of a three-part exit route around the golem AND a column.
// Walk with the real player movement/collision solver; the fixed fixture
// records clearance against both discs, not their screen-space silhouettes.
func TestGolemBypassExit50E(t *testing.T) {
	w, r, e := golemArena(t, p.Guardian)
	h := w.Players[1]
	door := w.Dungeon.Opening(w.Dungeon.Neighbors(r.ID)[0])
	c := r.Bounds.Center()
	in := door.Inward
	side := in.Perp()
	col := dungeon.Prop{Kind: dungeon.Column, Position: c.Add(side.Mul(2.40)), Radius: .82}
	w.Dungeon.Props = append(w.Dungeon.Props, col)
	e.Position = c
	h.Position = c.Add(in.Mul(3.2))
	margin := float32(100)
	measured := 0
	entry := door.Position.Add(in.Mul(1.40))
	for _, q := range []p.Vec2{c.Add(in.Mul(3.2)).Sub(side.Mul(2.55)), c.Sub(side.Mul(2.55)).Sub(in.Mul(3.2)), entry} {
		for i := 0; h.Position.Distance(q) > .151 && i < 300; i++ {
			d := q.Sub(h.Position)
			step := d.Normalize().Mul(min(.14, d.Length()))
			next := w.Dungeon.Move(h.Position, step, config.PlayerRadius)
			if next == h.Position || !w.Dungeon.CanOccupy(next, config.PlayerRadius) {
				t.Fatalf("blocked at %v -> %v", next, q)
			}
			h.Position = next
			space := min(next.Distance(e.Position)-e.Radius-config.PlayerRadius, next.Distance(col.Position)-col.Radius-config.PlayerRadius)
			margin = min(margin, space)
			measured++
		}
		if h.Position.Distance(q) > .151 {
			t.Fatal("unreachable exit")
		}
	}
	if margin < .3 || measured < 90 {
		t.Fatal("insufficient walkable clearance", margin, measured)
	}
	t.Logf("column radius %.2fm, body %.2fm, hero %.2fm; %d steps, minimum extra clearance %.3fm to exit", col.Radius, e.Radius, config.PlayerRadius, measured, margin)
}

func TestGolemShardsCannotBeRaised50E(t *testing.T) {
	w, r, e := golemArena(t, p.Guardian)
	h := w.Players[1]
	w.damageEnemy(e, 189, 1)
	w.damageEnemy(e, 100, 1)
	for _, m := range golemShards(w) {
		m.State = "move"
		w.damageEnemy(m, 200, 1)
	}
	// Control the spell choice by keeping the player out of corpse-blast reach.
	c := r.Bounds.Center()
	h.Position = c.Add(p.Vec2{Y: 8})
	n := w.spawnEnemy(r, dungeon.Spawn{Kind: p.Necromancer, Position: c.Add(p.Vec2{Y: 2})})
	if m, k := w.graveTarget(n, h); m != nil || k != "" {
		t.Fatal("spent bones raise themselves", m, k)
	}
	ordinary := w.spawnEnemy(r, dungeon.Spawn{Kind: p.SkeletonWarrior, Position: c.Add(p.Vec2{X: 3})})
	w.damageEnemy(ordinary, 200, 1)
	if m, k := w.graveTarget(n, h); m != ordinary || k != p.RaiseDead {
		t.Fatal("ordinary corpse rule changed", m, k)
	}
}
func TestGolemYieldsContactAtWall50E(t *testing.T) {
	for _, nearEdge := range []bool{false, true} {
		w, r, e := golemArena(t, p.Guardian)
		h := w.Players[1]
		at := r.Bounds.Center()
		if nearEdge {
			at.X = r.Bounds.Min.X + e.Radius + .04
			at.Y = r.Bounds.Min.Y + e.Radius + .04
		}
		e.Position = at
		h.Position = at
		e.StrikeDirection = p.Vec2{X: 1, Y: 1}.Normalize()
		for range 130 {
			w.Step(config.FixedDelta)
			if e.ImpactTick != 0 {
				break
			}
		}
		if e.ImpactTick == 0 || e.Position.Distance(h.Position) < 1.22 || h.Position != at || !w.Dungeon.CanOccupy(e.Position, e.Radius) {
			t.Fatalf("golem centre is a stationary safe spot, edge=%t d=%.2f", nearEdge, e.Position.Distance(h.Position))
		}
	}
}

// Exercise the final-wave empty check on an isolated authored fixture.
// Production wave generation is deliberately untouched by this stage.
func TestGolemShardsHoldLastWave50E(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Test", p.Guardian); err != nil {
		t.Fatal(err)
	}
	r := w.Dungeon.Room("bone_golem")
	c := r.Bounds.Center()
	r.Spawns = nil
	r.Waves = []dungeon.Wave{{Kinds: []p.EnemyKind{p.BoneGolem}, Count: [p.MaxParty]int{1, 1, 1}, Points: []p.Vec2{c, c.Add(p.Vec2{X: 3}), c.Add(p.Vec2{X: -3})}, Pause: 10, Interval: 30}}
	w.Players[1].Position = c.Add(p.Vec2{Y: 6})
	w.Step(config.FixedDelta)
	var golem *Enemy
	for _, e := range w.Enemies {
		if e.Kind == p.BoneGolem {
			golem = e
		}
	}
	if golem == nil || w.wave.Number != 1 {
		t.Fatal("last wave not started")
	}
	for range int(config.HordeRise) + 1 {
		w.Step(config.FixedDelta)
	}
	w.damageEnemy(golem, 189, 1)
	w.damageEnemy(golem, 999, 1)
	w.checkCombatEnd()
	adds := golemShards(w)
	if len(adds) != 2 || w.wave.Phase != p.WaveActive || r.State != dungeon.RoomActive || w.totals.Rooms != 0 {
		t.Fatal("premature final-wave reward")
	}
	for range int(config.HordeRise) + 1 {
		w.Step(config.FixedDelta)
	}
	w.damageEnemy(adds[0], 999, 1)
	w.checkCombatEnd()
	if w.wave.Phase != p.WaveActive || r.State != dungeon.RoomActive {
		t.Fatal("last minion was not counted")
	}
	w.damageEnemy(adds[1], 999, 1)
	w.checkCombatEnd()
	w.checkCombatEnd()
	if w.wave.Phase != p.WaveComplete || r.State != dungeon.RoomCleared || w.totals.Rooms != 1 {
		t.Fatal("final wave/room committed more or less than once")
	}
}
