package simulation

import (
	"math"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Two strokes from opposite sides, a planted floor smash, then a return
// to the first side. The first blade advances several footfalls but never
// rotates toward a sidestep or drifts during its actual contact frame.
func TestKingAlternatingPursuit(t *testing.T) {
	w := kingArena(t, p.Guardian)
	k, h := w.king, w.Players[1]
	o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
	k.boss.Position = o
	h.InvulnerableUntil = w.Time + 60
	face := p.Vec2{X: 1}
	for i, want := range []p.KingAction{p.Sweep, p.Sweep, p.KingHew, p.Sweep} {
		h.Position = k.boss.Position.Add(face.Mul(3.55))
		k.End = w.Tick
		w.kingApproach()
		if k.Action != want || k.Direction != face {
			t.Fatalf("attack %d: %+v", i, k)
		}
		start := k.boss.Position
		startTick := w.Tick
		distance := float32(0)
		if want == p.Sweep {
			if k.SwingSide != []int8{1, -1, 0, 1}[i] || k.End-startTick != config.KingSweepTicks {
				t.Fatal("wrong timing/side", k)
			}
			h.Position.Y += 2.2 // attempt to bait tracking
			for n := 0; n < config.KingStepTicks; n++ {
				before := k.boss.Position
				kingSteps(w, 1)
				if k.Direction != face || k.boss.Position.Y != start.Y || k.boss.Position.Distance(before) < .12 {
					t.Fatal("stutter/tracking", k)
				}
			}
			distance = k.boss.Position.Distance(start)
			if math.Abs(float64(distance-config.KingStepReach)) > .025 {
				t.Fatal("bad forward step budget", distance)
			}
		}
		kingSteps(w, int(k.End-w.Tick))
		if k.Action != p.Recover || k.Contact != w.Tick || k.LastAction != want || math.Abs(float64(k.boss.Position.Distance(start)-distance)) > .001 {
			t.Fatal("contact/recovery drift", k)
		}
		recover := []uint64{config.KingRecovery, config.KingComboRecovery, config.KingHewRecovery, config.KingRecovery}[i]
		if k.End-k.Start != recover {
			t.Fatalf("attack %d recovery %d want %d", i, k.End-k.Start, recover)
		}
		kingSteps(w, int(k.End-w.Tick))
	}
}

func TestKingFracturePersistsAtContact(t *testing.T) {
	w := kingArena(t, p.Guardian, p.Ranger, p.Cleric)
	k := w.king
	o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
	k.boss.Position = o
	k.Direction = p.Vec2{X: 1}
	k.set(p.KingHew, w.Tick, 1)
	hs := w.sortedPlayers()
	for i, v := range []p.Vec2{{X: 5, Y: -2}, {X: 5, Y: 2}, {X: 1, Y: 2}} {
		hs[i].Position = o.Add(v)
		hs[i].RoomID = k.boss.RoomID
		hs[i].InvulnerableUntil = 0
	}
	// A needle-thin slab on just the middle player's ray. The opposite
	// wing of the cone remains damaging; the third hero is outside it.
	w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: o.Add(p.Vec2{X: 2.555, Y: 1.022}), Half: p.Vec2{X: .007, Y: .1}, Yaw: .5})
	kingSteps(w, 1)
	want := []float32{config.KingHewDamage, 0, 0}
	for i, h := range hs {
		if h.Resources.MaxHP-h.Resources.HP != want[i] {
			t.Fatalf("party fan damage %d: %v", i, h.Resources.HP)
		}
		h.InvulnerableUntil = w.Time + 10
	}
	f := k.snapshot().Fracture
	if f == nil || f.Origin != o || f.Direction != (p.Vec2{X: 1}) || f.Contact != w.Tick {
		t.Fatal("bad contact", f)
	}
	w.damageEnemy(k.boss, k.boss.MaxHP*.51, 1)
	k.boss.Position = o.Add(p.Vec2{X: -1}) // force displacement independent of debris
	kingSteps(w, config.KingFractureTicks-1)
	if k.Fracture == nil || *k.Fracture != *f || k.Fracture == f {
		t.Fatal("moving or shared replica floor", k.Fracture, f)
	}
	kingSteps(w, 1)
	if k.Fracture != nil || k.Interrupted == nil || k.Interrupted.Action != p.Recover || k.Interrupted.LastAction != p.KingHew || k.Interrupted.Contact != f.Contact {
		t.Fatal("bad expiry/interruption", k)
	}
}

func TestKingRunBoundaryGraceAndRest(t *testing.T) {
	w := kingArena(t, p.Guardian, p.Ranger)
	k, h := w.king, w.Players[1]
	startTestHunt(t, w)
	h.Position = k.RunOrigin.Add(k.Direction.Mul(k.RunLength - .35))
	h.RoomID = k.boss.RoomID
	kingSteps(w, int(k.End-w.Tick)+1)
	if k.Pass != 2 || h.Resources.MaxHP-h.Resources.HP != config.KingPounceDamage {
		t.Fatal("double-hit instantly on reversal", k, h.Resources)
	}
	for k.Pass < config.KingPounceCount {
		kingSteps(w, 1)
	}
	h.Position = k.RunOrigin.Add(k.Direction.Mul(k.RunLength / 2))
	before := h.Resources.HP
	kingSteps(w, int(k.End-w.Tick))
	if k.Pass != config.KingPounceCount || k.Action != p.Exposed || h.Resources.HP != before {
		t.Fatal("harmless return did damage or skipped the rest", k, h.Resources)
	}
	pos := k.boss.Position
	kingSteps(w, config.KingExposed-1)
	if h.Resources.HP != before || k.boss.Position != pos || k.boss.Velocity != (p.Vec2{}) {
		t.Fatal("damage or drift during rest", k, h.Resources)
	}
	kingSteps(w, 1)
	if k.Pass != config.KingPounceCount+1 || k.Action != p.Pounce || h.Resources.HP != before {
		t.Fatal("failed clean restart", k, h.Resources)
	}
}

func TestKingRunReconnectSamePass(t *testing.T) {
	w := kingArena(t, p.Guardian, p.Ranger)
	k, h := w.king, w.Players[1]
	startTestHunt(t, w)
	h.Position = k.RunOrigin.Add(k.Direction.Mul(2))
	for !k.struck[h] && k.Pass == 1 {
		kingSteps(w, 1)
	}
	before := h.Resources.HP
	if before != h.Resources.MaxHP-config.KingPounceDamage {
		t.Fatal("missing initial contact")
	}
	w.RemovePlayer(1)
	if err := w.AddPlayer(7, h.Name, h.Class); err != nil {
		t.Fatal(err)
	}
	if w.Players[7] != h {
		t.Fatal("not reattached")
	}
	h.Position = k.boss.Position.Add(k.Direction.Mul(2))
	kingSteps(w, 4)
	if k.Pass != 1 || h.Resources.HP != before {
		t.Fatal("duplicated same-pass contact on reconnect", k)
	}
}

func TestKingShuttleLastStandTakesEffectNextLeg(t *testing.T) {
	w := kingArena(t, p.Guardian)
	k, h := w.king, w.Players[1]
	startTestHunt(t, w)
	h.InvulnerableUntil = w.Time + 10
	v := k.runStep
	w.damageEnemy(k.boss, k.boss.MaxHP*.23, 1)
	kingSteps(w, 1)
	if k.Pass != 1 || k.runStep != v {
		t.Fatal("retimed underway leg")
	}
	kingSteps(w, int(k.End-w.Tick))
	if k.Pass != 2 || k.runStep < 1.02 || k.runStep > config.KingLastRunSpeed*config.FixedDelta+.001 {
		t.Fatal("last stand did not accelerate next leg", k.runStep)
	}
}

func TestKingTrainingShuttleSpan(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("")
	if err = w.AddPlayer(1, "Runner", p.Guardian); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	w.practice.Boss = 2
	h.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{X: 3})
	kingSteps(w, 1)
	k := w.king
	if k == nil || k.Action != p.Pounce || k.Pass != 1 {
		t.Fatal("training hunt shortcut started with a stationary mark", k)
	}
	h.InvulnerableUntil = w.Time + 20
	// Place a stationary target only centimetres away from the first end
	// to reproduce the original bug: "target distance plus a little" made
	// the follow-up a tiny pounce rather than a traverse across the arena.
	h.Position = k.RunOrigin.Add(k.Direction.Mul(k.RunLength - .1))
	kingSteps(w, int(k.End-w.Tick))
	if k.Pass != 2 || k.RunLength < 5 || k.RunLength > config.KingPounceReach {
		t.Fatal("short return in demonstration arena", k)
	}
	t.Logf("near-end reversal: %.2fm in %.3fs", k.RunLength, float64(k.End-k.Start)/p.TickRate)
	lastPos := k.boss.Position
	for k.Pass == 2 {
		kingSteps(w, 1)
		if k.boss.Position.Distance(lastPos) < .5 || !w.Dungeon.CanOccupy(k.boss.Position, k.boss.Radius) {
			t.Fatal("stalled or left floor", k)
		}
		lastPos = k.boss.Position
	}
}

// A clear training arena should produce a genuine fan of near-player
// passes, not one exact aiming ray with random fallback only on collision.
func TestKingShuttleSeededSpread(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("")
	if err = w.AddPlayer(1, "Runner", p.Guardian); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	room := w.Dungeon.Room("king")
	h.Position = room.Bounds.Center().Add(p.Vec2{X: 6})
	kingSteps(w, 1)
	k := w.king
	if k == nil {
		t.Fatal("missing king")
	}
	o := room.Bounds.Center().Sub(p.Vec2{X: 6})
	base := p.Vec2{X: 1}
	gap := h.Position.Distance(o)
	launch := func(seed int64, pass uint32) p.Vec2 {
		w.seed = seed
		k.boss.Position = o
		k.Phase = 2
		k.Pass = pass
		k.Direction = base.Mul(-1)
		w.kingRunToward(base, gap)
		if k.Pass != pass+1 || k.Action != p.Pounce || k.RunLength < config.KingPounceMinReach-.001 || k.RunLength > config.KingPounceAttackReach+.001 {
			t.Fatal("not a long clear lane", k)
		}
		// Nominal speed remains essentially 30 m/s on a locked leg.
		if k.boss.Velocity.Length() < 26 || k.boss.Velocity.Length() > config.KingPounceSpeed+.001 {
			t.Fatal("pace", k.boss.Velocity.Length())
		}
		return k.Direction
	}
	left, right, near, miss := 0, 0, 0, 0
	for i := uint32(0); i < 64; i++ {
		n := uint32(2*config.KingPounceCount+1) + 2*config.KingPounceCount*i
		dir := launch(15, n)
		// Independent of everything that consumed the normal combat RNG.
		_ = w.rng.Int63()
		if dir != launch(15, n) {
			t.Fatal("nondeterministic lane", n)
		}
		signed := dir.Dot(base.Perp()) / dir.Dot(base) * gap
		if math.Abs(float64(signed)) > config.KingPounceSpread+.001 {
			t.Fatal("excessive deviation", signed)
		}
		if signed < -.1 {
			left++
		}
		if signed > .1 {
			right++
		}
		if math.Abs(float64(gap*dir.Dot(base.Perp()))) < config.KingPounceHalf {
			near++
		}
		if math.Abs(float64(signed)) > 1.3 {
			miss++
		}
	}
	if left < 15 || right < 15 || near < 10 || miss < 10 || launch(15, 13) == launch(16, 13) {
		t.Fatal("lack of meaningful signed variation", left, right, near, miss)
	}
	t.Logf("64 seeded clear passes: %d left, %d right; %d inside contact band, %d more than 1.3m off-axis", left, right, near, miss)
}

func TestKingShuttleRandomLanesStayLong(t *testing.T) {
	for seed := int64(1); seed <= 5; seed++ {
		w, err := NewWorldWithLayout(seed, dungeon.TrainingLayout(seed))
		if err != nil {
			t.Fatal(err)
		}
		w.EnableTraining("")
		if err = w.AddPlayer(1, "Runner", p.Guardian); err != nil {
			t.Fatal(err)
		}
		h := w.Players[1]
		h.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{X: 3})
		w.practice.Boss = 2
		kingSteps(w, 1)
		k := w.king
		h.InvulnerableUntil = w.Time + 120
		shortest, longest := float32(100), float32(0)
		rests, leaps := 0, 0
		furthestRest := float32(0)
		for tick := 0; k.Pass < 37 && tick < 1200; tick++ {
			action, pass, dir, origin, last := k.Action, k.Pass, k.Direction, k.RunOrigin, k.boss.Position
			kingSteps(w, 1)
			if !w.Dungeon.CanOccupy(k.boss.Position, k.boss.Radius) {
				t.Fatal("left floor", seed, k)
			}
			if action == p.Exposed || action == p.Recover {
				if k.boss.Position != last {
					t.Fatal("moving while recovering", seed, k)
				}
				continue
			}
			if action == p.KingLeap {
				if k.Action == p.KingLeap {
					age := w.Tick - k.Start
					if k.Direction != dir || k.boss.Position.Sub(origin).Dot(dir.Perp()) > .001 || (age <= config.KingLeapWindup && k.boss.Position != origin) {
						t.Fatal("moving during locked cue or directing midair", k)
					}
				} else {
					leaps++
					if k.Action != p.Recover || k.LastAction != p.KingLeap || pass%(2*config.KingPounceCount) != config.KingLeapSlot || k.LeapImpact == nil || k.LeapImpact.Origin != k.boss.Position {
						t.Fatal("wrong leap landing", k)
					}
				}
				continue
			}
			if k.Action == p.Exposed {
				rests++
				if pass%config.KingPounceCount != 0 || k.End-k.Start != config.KingExposed {
					t.Fatal("wrong burst length", seed, k)
				}
				furthestRest = max(furthestRest, h.Position.Distance(k.boss.Position))
				continue
			}
			if (k.Action != p.Pounce && k.Action != p.KingLeap) || (pass%config.KingPounceCount != 0 && k.boss.Position.Distance(last) < .6) {
				t.Fatal("stalled ordinary leg", seed, k)
			}
			if k.Pass == pass {
				if k.Direction != dir || math.Abs(float64(k.boss.Position.Sub(origin).Dot(dir.Perp()))) > .001 {
					t.Fatal("midrun steering", k)
				}
			} else if pass%config.KingPounceCount != 0 {
				length := k.boss.Position.Distance(origin)
				shortest, longest = min(shortest, length), max(longest, length)
				if length < 4 || length > config.KingPounceAttackReach+.001 {
					t.Fatal("active dash length", seed, pass, length)
				}
			}
		}
		if k.Pass < 37 || rests != 6 || leaps < 2 || leaps > 3 || furthestRest > 3.1 {
			t.Fatal("wrong number/reach of punish windows or leaps", seed, rests, leaps, furthestRest, k)
		}
		t.Logf("seed %d: ordinary legs %.2f–%.2f m; %d leaps, %d rests, furthest rest distance %.2f m", seed, shortest, longest, leaps, rests, furthestRest)
	}
}

// On an accelerated leg the player can be outside either end-of-tick body
// circle but still be crossed by the boss. Keep swept volume tests at the
// actual new speed, not merely the old .66m/tick fixture.
func TestKingFastPassBetweenTickContact(t *testing.T) {
	a, b := p.Vec2{}, p.Vec2{X: config.KingLastRunSpeed * config.FixedDelta}
	hero := p.Vec2{X: b.X * .5, Y: .84}
	if hero.Distance(a) <= config.KingPounceHalf || hero.Distance(b) <= config.KingPounceHalf {
		t.Fatal("bad fixture")
	}
	_, hit := rushContact(a, b, hero, hero)
	if !hit {
		t.Fatal("tunneled past player between ticks")
	}
	hero.Y = config.KingPounceHalf + .01
	if _, hit := rushContact(a, b, hero, hero); hit {
		t.Fatal("hit a player outside the swept volume")
	}
}

// Both mirrored attacks must damage the windward player, the player
// straight ahead, and then the leeward player, in that exact visual order.
// Formerly all three were damaged simultaneously at End of the windup.
func TestKingSweepMatchesBladeOrder(t *testing.T) {
	for _, side := range []int8{1, -1} {
		w := kingArena(t, p.Guardian, p.Ranger, p.Cleric)
		k := w.king
		o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
		k.boss.Position = o
		k.Direction = p.Vec2{X: 1}
		k.SwingSide = side
		k.stepBudget = 0
		hs := w.sortedPlayers()
		for i, age := range []float32{6.5, 10, 12.5} {
			_, tip := config.KingSweepBlade(config.KingSweepAngle(side, age))
			hs[i].Position = o.Add(k.Direction.Mul(tip.Y)).Sub(k.Direction.Perp().Mul(tip.X))
			hs[i].RoomID = k.boss.RoomID
			hs[i].InvulnerableUntil = 0
		}
		k.set(p.Sweep, w.Tick, config.KingSweepTicks)
		begin := w.Tick
		kingSteps(w, config.KingSweepLoadTicks)
		for _, h := range hs {
			if h.Resources.HP != h.Resources.MaxHP {
				t.Fatal("damage on windup", side, h.Resources)
			}
		}
		kingSteps(w, config.KingSweepTicks+config.KingSweepFollowTicks-config.KingSweepLoadTicks)
		seen := map[p.EntityID]float64{}
		for _, hit := range w.HitEffects {
			if !hit.Boss || hit.BossLead < 0 || hit.BossLead > 1 {
				t.Fatal("missing or invalid authoritative contact time", hit)
			}
			if hit.Damage != config.KingSweepDamage {
				t.Fatal("wrong slash damage", hit)
			}
			if _, ok := seen[hit.TargetID]; ok {
				t.Fatal("multiple contacts per slash", hit)
			}
			seen[hit.TargetID] = float64(hit.Tick-begin) - float64(hit.BossLead)
			h := w.Players[hit.TargetID]
			if hit.Position.Distance(h.Position) > .001 {
				t.Fatal("contact position mismatch", hit)
			}
		}
		first, center, last := seen[hs[0].ID], seen[hs[1].ID], seen[hs[2].ID]
		if len(seen) != 3 || first >= center || center >= last || first < config.KingSweepLoadTicks || last <= config.KingSweepTicks {
			t.Fatal("not chronological blade contacts", side, seen)
		}
		t.Logf("side %d contact ages %.3f, %.3f, %.3f", side, first, center, last)
	}
}

// A stationary target in open ground must not cause every pass to target
// its exact position. Even legs are deliberate side dashes with varied
// bearings and lengths. Every fourth leg now moves toward a recovery spot.
func TestKingEvenPassesChooseSides(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("")
	if err = w.AddPlayer(1, "Runner", p.Guardian); err != nil {
		t.Fatal(err)
	}
	o := w.Dungeon.Room("king").Bounds.Center()
	w.Players[1].Position = o.Add(p.Vec2{X: 8})
	kingSteps(w, 1)
	k := w.king
	left, right := 0, 0
	shortest, longest := float32(100), float32(0)
	for n := uint32(config.KingPounceCount + 2); n < config.KingPounceCount*33+2; n += config.KingPounceCount {
		k.Pass = n
		k.boss.Position = o
		k.Direction = p.Vec2{X: 1}
		k.Phase = 2
		w.kingRunToward(p.Vec2{X: 1}, 8)
		if k.Pass != n+1 || k.Action != p.Pounce || k.Direction.X > .62 || k.Direction.X < -.40 || k.RunLength < config.KingPounceMinReach-.001 || k.RunLength > config.KingPounceReach+.001 {
			t.Fatal("side lane collapsed into targeted charge", k)
		}
		if k.Direction.Y > 0 {
			left++
		} else {
			right++
		}
		shortest = min(shortest, k.RunLength)
		longest = max(longest, k.RunLength)
	}
	if left < 6 || right < 6 || longest-shortest < 3 {
		t.Fatal("insufficient lateral variation", left, right, shortest, longest)
	}
	t.Logf("32 flank legs: %d / %d directions, %.2f–%.2f m", left, right, shortest, longest)
}

// Prove that a normal Guardian attack (not a damage bypass) fits into both
// the second cut's opening and the heavy cut's longer recovery.
func TestKingPhaseOnePunishWindows(t *testing.T) {
	for _, heavy := range []bool{false, true} {
		w := kingArena(t, p.Guardian)
		k, h := w.king, w.Players[1]
		o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
		k.boss.Position = o
		k.Direction = p.Vec2{X: 1}
		h.Position = o.Add(p.Vec2{X: -2})
		h.RoomID = k.boss.RoomID
		h.InvulnerableUntil = 0
		k.blows = 2
		active, wind, recovery := p.Sweep, config.KingSweepTicks, config.KingComboRecovery
		if heavy {
			active, wind, recovery = p.KingHew, config.KingHewTicks, config.KingHewRecovery
		}
		k.set(active, w.Tick, uint64(wind))
		kingSteps(w, wind)
		if k.Action != p.Recover || k.End-k.Start != uint64(recovery) {
			t.Fatal("wrong opening", k)
		}
		if !heavy {
			kingSteps(w, config.KingSweepFollowTicks)
		}
		// Attack from the rear and within the model's melee reach.
		h.Position = o.Add(p.Vec2{X: -2})
		h.Aim = p.Vec2{X: 1}
		h.Input.Aim = h.Aim
		before, heroBefore := k.boss.HP, h.Resources.HP
		if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Sequence: h.LastActionSequence + 1}); err != nil {
			t.Fatal(err)
		}
		step := config.SwordChain[0]
		kingSteps(w, int(step.Ticks))
		if k.Action != p.Recover || k.boss.Position != o || h.Resources.HP != heroBefore {
			t.Fatal("no safe honest melee window", k)
		}
		checkValue(t, before-k.boss.HP, step.Damage)
	}
}

func TestKingExhaustionPunishableEvenAtLastStand(t *testing.T) {
	for _, low := range []bool{false, true} {
		w := kingArena(t, p.Guardian)
		k, h := w.king, w.Players[1]
		o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
		k.boss.Position = o
		h.Position = o.Add(p.Vec2{X: 7})
		h.RoomID = k.boss.RoomID
		h.InvulnerableUntil = 0
		k.Direction = p.Vec2{X: 1}
		k.Phase = 2
		k.Pass = config.KingPounceCount - 1
		k.boss.HP = k.boss.MaxHP * .4
		window := uint64(config.KingExposed)
		if low {
			k.boss.HP = k.boss.MaxHP * .16
			window = config.KingLastExposed
		}
		w.kingRunToward(p.Vec2{X: 1}, 7)
		hp := h.Resources.HP
		kingSteps(w, int(k.End-w.Tick))
		if k.Action != p.Exposed || k.End-k.Start != window || h.Resources.HP != hp {
			t.Fatal("failed safe placement/opening", k)
		}
		if gap := h.Position.Distance(k.boss.Position); math.Abs(float64(gap-config.KingRestGap)) > .05 {
			t.Fatal("recovery out of melee reach", gap)
		}
		h.Aim = k.boss.Position.Sub(h.Position).Normalize()
		h.Input.Aim = h.Aim
		before, pos := k.boss.HP, k.boss.Position
		if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Sequence: h.LastActionSequence + 1}); err != nil {
			t.Fatal(err)
		}
		kingSteps(w, int(config.SwordChain[0].Ticks))
		if k.Action != p.Exposed || k.boss.Position != pos || h.Resources.HP != hp {
			t.Fatal("impossible to punish without getting hit", k)
		}
		checkValue(t, before-k.boss.HP, config.SwordChain[0].Damage*config.KingMultiplier)
		kingSteps(w, int(k.End-w.Tick))
		if k.Action != p.Pounce || k.Pass != config.KingPounceCount+1 || k.LastAction != p.Exposed {
			t.Fatal("did not resume hunt", k)
		}
	}
}

// A player punishing the recovery is not hit immediately by the restart.
// This remains true even if they stand directly on the breakaway lane;
// the following genuine attack still hurts if they stay on its trajectory.
func TestKingBreakawayHarmlessThenAttack(t *testing.T) {
	w := kingArena(t, p.Guardian)
	k, h := w.king, w.Players[1]
	o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
	k.boss.Position = o
	k.Direction = p.Vec2{X: 1}
	h.Position = o.Add(p.Vec2{X: 2})
	h.RoomID = k.boss.RoomID
	h.InvulnerableUntil = 0
	k.Phase = 2
	k.Pass = 2 * config.KingPounceCount
	k.boss.HP = k.boss.MaxHP * .4
	k.set(p.Exposed, w.Tick, 1)
	kingSteps(w, 1)
	if k.Action != p.Pounce || k.Pass != 2*config.KingPounceCount+1 || k.LastAction != p.Exposed || k.Direction.X >= 0 || k.RunLength > 9.501 {
		t.Fatal("not a diagonal breakaway", k)
	}
	h.Position = k.RunOrigin.Add(k.Direction.Mul(2))
	before := h.Resources.HP
	kingSteps(w, int(k.End-w.Tick))
	if k.Pass != 2*config.KingPounceCount+2 || k.Action != p.Pounce || k.LastAction == p.Exposed || h.Resources.HP != before {
		t.Fatal("breakaway struck hero or skipped next charge", k)
	}
	h.Position = k.RunOrigin.Add(k.Direction.Mul(min(float32(2), k.RunLength*.5)))
	kingSteps(w, int(k.End-w.Tick))
	checkValue(t, before-h.Resources.HP, config.KingPounceDamage)
}

// Validate the actual server curve, not a stand-alone easing example:
// endpoint, velocity, no damage, exact phase boundary, and steep late
// braking. At low HP the initial pace may be faster but still decelerates.
func TestKingFinalReturnBrakesNonlinearly(t *testing.T) {
	for _, low := range []bool{false, true} {
		w := kingArena(t, p.Guardian)
		k, h := w.king, w.Players[1]
		o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
		h.Position = o.Add(p.Vec2{X: 7})
		h.RoomID = k.boss.RoomID
		h.InvulnerableUntil = 0
		k.boss.Position = o
		k.Phase = 2
		k.Pass = config.KingPounceCount - 1
		k.Direction = p.Vec2{X: 1}
		speed := float32(config.KingPounceSpeed)
		k.boss.HP = k.boss.MaxHP * .4
		if low {
			speed = config.KingLastRunSpeed
			k.boss.HP = k.boss.MaxHP * .16
		}
		w.kingRunToward(p.Vec2{X: 1}, 7)
		origin, dir, length, duration := k.RunOrigin, k.Direction, k.RunLength, k.End-k.Start
		if k.Action != p.Pounce || k.Pass != config.KingPounceCount || length < 4 || k.boss.Velocity.Length() > speed+.001 || duration < uint64(math.Ceil(float64(length/(speed*config.FixedDelta*config.KingBrakeAverage)))) {
			t.Fatal("bad brake initiation", k)
		}
		end := origin.Add(dir.Mul(length))
		startHP := h.Resources.HP
		v0 := k.boss.Velocity.Length()
		last := v0
		early, late := float32(0), float32(0)
		for i := uint64(1); i <= duration; i++ {
			kingSteps(w, 1)
			u := float32(i) / float32(duration)
			expect := origin.Add(dir.Mul(length * config.KingBrakeDistance(u)))
			v := k.boss.Velocity.Length()
			if k.boss.Position.Distance(expect) > .001 || math.Abs(float64(v-v0*config.KingBrakeSpeed(u)/config.KingBrakeSpeed(0))) > .01 || v > last+.001 || h.Resources.HP != startHP {
				t.Fatal("nonanalytic/brake contact", i, k, v, last)
			}
			if i == 1 {
				early = v0 - v
			}
			if i == duration {
				late = last - v
			}
			last = v
		}
		if late < early*5 || k.Action != p.Exposed || k.boss.Position != end || k.boss.Velocity != (p.Vec2{}) {
			t.Fatal("not steep braking to exact stop", early, late, k)
		}
		t.Logf("low=%v %.2f m, %d ticks, launch %.2fm/s, first vs last deceleration %.3f / %.3fm/s per tick", low, length, duration, v0, early, late)
	}
}

// A party may stand on the old path, near the impact, and just outside
// the compact radius. Only the hero actually in the landing footprint
// takes one hit, on the scheduled landing tick.
func TestKingLeapLockedLanding(t *testing.T) {
	w := kingArena(t, p.Guardian, p.Ranger, p.Cleric)
	k := w.king
	o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
	k.boss.Position = o
	k.Phase = 2
	k.Pass = config.KingLeapSlot - 1
	k.boss.HP = k.boss.MaxHP * .4
	k.Direction = p.Vec2{X: 1}
	hs := w.sortedPlayers()
	for i, v := range []p.Vec2{{X: 6}, {X: 3}, {X: 6, Y: config.KingLeapRadius + .02}} {
		hs[i].Position = o.Add(v)
		hs[i].RoomID = k.boss.RoomID
		hs[i].InvulnerableUntil = 0
	}
	w.kingRunToward(p.Vec2{X: 1}, 6)
	begin := w.Tick
	end := o.Add(p.Vec2{X: 6})
	if k.Action != p.KingLeap || k.Pass != config.KingLeapSlot || k.End-k.Start != config.KingLeapWindup+config.KingLeapAir || k.RunOrigin != o || math.Abs(float64(k.RunLength-6)) > .001 {
		t.Fatal("missing locked leap", k)
	}
	for age := 1; age < config.KingLeapWindup+config.KingLeapAir; age++ {
		kingSteps(w, 1)
		u := max(float32(0), float32(age-config.KingLeapWindup)/config.KingLeapAir)
		if k.Action != p.KingLeap || k.boss.Position.Distance(o.Add(p.Vec2{X: 6 * u})) > .001 || k.LeapImpact != nil {
			t.Fatal("trajectory/contact before landing", age, k)
		}
		for _, h := range hs {
			if h.Resources.HP != h.Resources.MaxHP {
				t.Fatal("midair/path damage", age, h.Resources)
			}
		}
	}
	kingSteps(w, 1)
	if k.Action != p.Recover || k.LastAction != p.KingLeap || k.Contact != w.Tick || k.End-k.Start != config.KingLeapRecovery || k.boss.Position.Distance(end) > .001 || k.LeapImpact == nil || k.LeapImpact.Origin != k.boss.Position || k.LeapImpact.Contact != begin+config.KingLeapWindup+config.KingLeapAir {
		t.Fatal("late/early landing", k)
	}
	for i, h := range hs {
		damage := float32(0)
		if i == 0 {
			damage = config.KingLeapDamage
		}
		checkValue(t, h.Resources.MaxHP-h.Resources.HP, damage)
	}
	hits := 0
	for _, hit := range w.HitEffects {
		if hit.Tick == w.Tick {
			hits++
			if !hit.Boss || hit.BossLead != 0 {
				t.Fatal("imprecise contact metadata", hit)
			}
		}
	}
	if hits != 1 {
		t.Fatal("duplicated landing damage", hits)
	}
	impact := k.snapshot().LeapImpact
	if impact == k.LeapImpact {
		t.Fatal("aliased event pointer")
	}
	hp := hs[0].Resources.HP
	kingSteps(w, config.KingLeapRecovery-1)
	if k.boss.Position.Distance(end) > .001 || hs[0].Resources.HP != hp || *k.LeapImpact != *impact {
		t.Fatal("landing recovery drift", k)
	}
	kingSteps(w, 1)
	if k.Pass != config.KingLeapSlot+1 || k.Action != p.Pounce || k.LastAction != p.KingLeap || k.Contact != w.Tick {
		t.Fatal("missing landing-to-run seam", k)
	}
	kingSteps(w, config.KingLeapImpactTicks-config.KingLeapRecovery)
	if k.LeapImpact != nil {
		t.Fatal("stale landing VFX", k)
	}
}

func TestKingLeapStrafeLead(t *testing.T) {
	for _, tc := range []struct {
		name     string
		velocity p.Vec2
		wantY    float32
	}{
		{"strafe", p.Vec2{Y: 2}, 2 * config.KingLeapLeadSeconds},
		{"dash", p.Vec2{Y: -30}, -config.KingLeapMaxLead},
		{"retreat", p.Vec2{X: 5}, 0},
		{"blocked", p.Vec2{Y: 5}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := kingArena(t, p.Guardian)
			k, h := w.king, w.Players[1]
			o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
			k.boss.Position = o
			k.Phase, k.Pass = 2, config.KingLeapSlot-1
			h.RoomID, h.Position, h.Velocity = k.boss.RoomID, o.Add(p.Vec2{X: 6}), tc.velocity
			if tc.name == "blocked" {
				w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{
					Position: o.Add(p.Vec2{X: 5, Y: 1}), Half: p.Vec2{X: .08, Y: .08},
				})
			}
			w.kingApproach()
			want := h.Position.Add(p.Vec2{Y: tc.wantY})
			if k.Action != p.KingLeap || k.RunOrigin.Add(k.Direction.Mul(k.RunLength)).Distance(want) > .001 {
				t.Fatalf("unexpected leap toward %+v, length %f", k.Direction, k.RunLength)
			}
			h.Velocity = h.Velocity.Mul(-1)
			h.Position = o.Add(p.Vec2{Y: -4})
			for w.Tick < k.End && k.Action == p.KingLeap {
				w.Tick++
				w.kingLeap()
			}
			if k.LeapImpact == nil || k.LeapImpact.Origin.Distance(want) > .001 {
				t.Fatal("leap followed a late dodge")
			}
		})
	}
}

// A late sidestep succeeds while an unanticipated prop clips the actual
// flight. Neither case retargets the boss, and a lethal hit cancels landing.
func TestKingLeapDodgeWallAndCancel(t *testing.T) {
	for _, mode := range []string{"walk", "wall", "death"} {
		t.Run(mode, func(t *testing.T) {
			w := kingArena(t, p.Guardian)
			k, h := w.king, w.Players[1]
			o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
			k.boss.Position = o
			h.Position = o.Add(p.Vec2{X: 6})
			h.RoomID = k.boss.RoomID
			h.InvulnerableUntil = 0
			k.Phase = 2
			k.Pass = config.KingLeapSlot - 1
			k.boss.HP = k.boss.MaxHP * .4
			w.kingRunToward(p.Vec2{X: 1}, 6)
			if k.Action != p.KingLeap {
				t.Fatal("not leap", k)
			}
			end, dir := k.End, k.Direction
			kingSteps(w, 10)
			if mode == "walk" {
				h.Input.Move = dir.Perp()
			}
			if mode == "wall" {
				w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: o.Add(p.Vec2{X: 3}), Half: p.Vec2{X: .08, Y: 1}})
			}
			if mode == "death" {
				w.damageEnemy(k.boss, 99999, h.ID)
			}
			for w.Tick < end {
				h.InputAge = 0
				kingSteps(w, 1)
				if w.king != nil && !w.Dungeon.CanOccupy(k.boss.Position, k.boss.Radius) {
					t.Fatal("leap through obstacle", k)
				}
			}
			if h.Resources.HP != h.Resources.MaxHP {
				t.Fatal("avoidable or occluded landing hit", h.Resources)
			}
			if mode == "death" {
				if !w.Victory || w.Snapshot().King != nil {
					t.Fatal("landing persisted after death")
				}
				return
			}
			if k.Action != p.Recover || k.LeapImpact == nil || k.LeapImpact.Contact != end || k.Direction != dir {
				t.Fatal("retargeted or mistimed landing", k)
			}
			if mode == "walk" && k.LeapImpact.Origin.Distance(o.Add(dir.Mul(6))) > .001 {
				t.Fatal("homed on fleeing hero", k)
			}
			if mode == "wall" && (k.LeapImpact.Origin.X >= o.X+2.5 || k.LeapImpact.Origin != k.boss.Position) {
				t.Fatal("wrong clipped landing", k)
			}
		})
	}
}
