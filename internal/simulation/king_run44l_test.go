package simulation

import (
	"math"
	"testing"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Reproduce the user's charge that ended in front of a stationary hero.
// The old random 7–12m lane could finish before its own targeted plane.
// Open-ground attacks now cross and continue, even from 12m away; a
// wall immediately behind the hero instead selects a full safe chord.
func TestKingAttackCrossesTargetPlane44l(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("")
	if err = w.AddPlayer(1, "Runner", p.Guardian); err != nil {
		t.Fatal(err)
	}
	room := w.Dungeon.Room("king")
	center := room.Bounds.Center()
	h := w.Players[1]
	h.Position = center
	kingSteps(w, 1)
	k := w.king
	base := p.Vec2{X: 1}
	shortest, longest := float32(100), float32(0)
	for seed := int64(1); seed <= 10; seed++ {
		w.seed = seed
		for _, gap := range []float32{5, 8, 11.5, 12.5} {
			k.boss.Position = center.Sub(base.Mul(5))
			h.Position = k.boss.Position.Add(base.Mul(gap))
			h.RoomID = k.boss.RoomID
			k.Phase = 2
			k.Pass = 0
			k.Direction = base
			k.set(p.Approach, w.Tick, 0)
			w.kingRunToward(base, gap)
			if k.Action != p.Pounce || k.Pass != 1 || k.Direction.Dot(base) <= 0 || k.RunLength < gap/k.Direction.Dot(base)+config.KingPounceOverrun-.003 || k.RunLength > config.KingPounceAttackReach+.001 {
				t.Fatal("charge stopped before the crossing", seed, gap, k)
			}
			shortest = min(shortest, k.RunLength)
			longest = max(longest, k.RunLength)
		}
	}
	t.Logf("40 open target-plane charges: %.2f–%.2f m, every plane crossed by >=2m", shortest, longest)
	// The wall makes a legitimate target-crossing run impossible.
	k.boss.Position = center
	h.Position = center.Add(base.Mul(10.7))
	k.Pass = 0
	k.set(p.Approach, w.Tick, 0)
	w.kingRunToward(base, 10.7)
	endpoint := k.RunOrigin.Add(k.Direction.Mul(k.RunLength))
	if k.Action != p.Pounce || k.RunLength < 7 || k.RunLength > config.KingPounceReach+.001 || endpoint.Distance(h.Position) < 2.79 || !w.Dungeon.CanOccupy(endpoint, k.boss.Radius) {
		t.Fatal("wall fallback aborted in face", k, endpoint, h.Position)
	}
	t.Logf("wall fallback %.2fm, ending %.2fm clear of hero", k.RunLength, endpoint.Distance(h.Position))
}

// A return deliberately reaches the side instead of the front. Its
// endpoint remains fixed even if the hero moves after launch.
func TestKingSideReturnIsLocked44l(t *testing.T) {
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
		center := w.Dungeon.Room("king").Bounds.Center()
		h.Position = center
		kingSteps(w, 1)
		k := w.king
		k.boss.Position = center.Sub(p.Vec2{X: 6})
		k.Phase = 2
		k.Pass = config.KingPounceCount - 1
		k.boss.HP = k.boss.MaxHP * .4
		k.Direction = p.Vec2{X: 1}
		h.InvulnerableUntil = 0
		before := h.Resources.HP
		w.kingRunToward(p.Vec2{X: 1}, 6)
		endpoint := k.RunOrigin.Add(k.Direction.Mul(k.RunLength))
		relative := h.Position.Sub(endpoint)
		side := float32(math.Abs(float64(relative.Dot(k.Direction.Perp()))))
		if relative.Length() < 2.05 || relative.Length() > 2.4 || side < 1.6 || k.Pass != config.KingPounceCount || !config.KingHarmlessRun(k.Pass, k.LastAction) {
			t.Fatal("not a side punish point", seed, relative, side, k)
		}
		locked := k.Direction
		// Real movement while the boss brakes: cannot rotate or stop at the
		// new target position. The safe return never deals damage.
		h.Input.Move = p.Vec2{Y: 1}
		for k.Action == p.Pounce {
			h.InputAge = 0
			kingSteps(w, 1)
			if k.Direction != locked || h.Resources.HP != before {
				t.Fatal("homing or harmful return", k)
			}
		}
		if k.Action != p.Exposed || k.boss.Position != endpoint || k.boss.Velocity != (p.Vec2{}) {
			t.Fatal("brake missed locked side endpoint", k, endpoint)
		}
	}
}

func setupKingMovingArrow(t *testing.T, mode string) (*World, *kingFight, *Projectile, p.Vec2) {
	t.Helper()
	w := kingArena(t, p.Guardian)
	k, h := w.king, w.Players[1]
	o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
	k.boss.Position = o.Add(p.Vec2{X: -1.05})
	h.Position = o.Add(p.Vec2{Y: 5})
	h.RoomID = k.boss.RoomID
	h.InvulnerableUntil = 0
	k.Phase = 2
	k.Pass = 1
	k.boss.HP = k.boss.MaxHP * .16
	start := o.Add(p.Vec2{Y: -.30})
	switch mode {
	case "moving-away":
		k.boss.Position = o
		start = o.Add(p.Vec2{Y: -.9})
	case "wall":
		// The door clips the projectile well before the target enters its
		// original line. The boss itself remains on the safe side.
		start = o.Add(p.Vec2{Y: -1.2})
		w.Dungeon.Doors["probe"] = &dungeon.Door{ID: "probe", Inward: p.Vec2{Y: 1}, Position: o.Add(p.Vec2{Y: -.9}), Width: 4, Closed: true}
	case "boss-blocked":
		w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: o.Add(p.Vec2{X: -.15}), Half: p.Vec2{X: .08, Y: .4}})
	case "lethal":
		k.boss.HP = 10
		// If the pending charge were resolved, this stationary hero would
		// be touched. The lethal projectile must win the tick as before.
		h.Position = o
	}
	k.RunOrigin = k.boss.Position
	k.RunLength = 8
	k.Length = 8
	k.Direction = p.Vec2{X: 1}
	k.runStep = config.KingLastRunSpeed * config.FixedDelta
	k.hitUntil = make(map[*Player]uint64)
	k.set(p.Pounce, w.Tick, 8)
	arrow := w.spawnProjectile(p.Arrow, h.ID, false, start, p.Vec2{Y: 1}, 19, 15, .18, 2)
	return w, k, arrow, o
}

// Exact reported true/false fast-crossing repros, actual world projectile
// update, wall clip, moving body clip and lethal cancellation. No forced
// hit or ordinary projectile speed changes.
func TestKingMovingProjectileRelativeContact44l(t *testing.T) {
	for _, mode := range []string{"crossing", "moving-away", "wall", "boss-blocked", "lethal"} {
		t.Run(mode, func(t *testing.T) {
			w, k, arrow, o := setupKingMovingArrow(t, mode)
			old := k.boss.Position
			shotEnd := arrow.Position.Add(arrow.Velocity.Mul(config.FixedDelta))
			expect := mode == "crossing" || mode == "lethal"
			// Demonstrate the old static test really missed the fast crossing
			// and would falsely hit the moving-away fixture.
			static := combat.SegmentCircle(arrow.Position, shotEnd, old, arrow.Radius+k.boss.Radius)
			if expect && static || mode == "moving-away" && !static {
				t.Fatal("bad static comparison fixture", static, mode)
			}
			if !w.Dungeon.LineClear(arrow.Position, shotEnd) {
				shotEnd = w.clipSegment(arrow.Position, shotEnd)
			}
			target, info := w.firstContactAt(arrow, shotEnd, config.FixedDelta)
			if (target == k.boss) != expect {
				t.Fatal("relative projectile contact mismatch", mode, target, info)
			}
			if expect && (!info.moving || info.lead <= 0 || info.lead >= 1 || info.position.Distance(old) < .2) {
				t.Fatal("wrong sub-tick contact metadata", info)
			}
			before, heroBefore := k.boss.HP, w.Players[1].Resources.HP
			kingSteps(w, 1)
			if expect {
				if _, ok := w.Projectiles[arrow.ID]; ok {
					t.Fatal("projectile not consumed")
				}
				seen := false
				for _, hit := range w.HitEffects {
					if hit.TargetID == k.ID && hit.Tick == w.Tick {
						seen = true
						if hit.Position.Distance(info.position) > .001 || math.Abs(float64(hit.BossLead-info.lead)) > .001 || hit.Boss {
							t.Fatal("wrong relative hit feedback", hit, info)
						}
					}
				}
				if !seen {
					t.Fatal("missing actual boss hit")
				}
				if mode == "lethal" {
					if !w.Victory || w.Snapshot().King != nil || k.boss.Position.Distance(info.position) > .001 || w.Players[1].Resources.HP != heroBefore {
						t.Fatal("lethal relative hit failed to cancel charge", k)
					}
				} else {
					checkValue(t, before-k.boss.HP, 15)
					if k.boss.Position.Distance(old.Add(p.Vec2{X: k.runStep})) > .001 {
						t.Fatal("double or lost boss movement", k)
					}
				}
			} else if k.boss.HP != before {
				t.Fatal("phantom/occluded hit", mode, k.boss.HP)
			}
			if mode == "boss-blocked" && (!w.Dungeon.CanOccupy(k.boss.Position, k.boss.Radius) || k.boss.Position.X > o.X-.7) {
				t.Fatal("prediction forced movement through prop", k)
			}
		})
	}
}

// A wall-clipped boss can stop before the projectile, which still may
// reach the body's true stationary endpoint later in the same tick.
func TestKingProjectileAfterBodyStops44l(t *testing.T) {
	tt, _, at, ok := movingProjectileEntry(p.Vec2{Y: -2}, p.Vec2{}, p.Vec2{X: -1}, p.Vec2{}, 1, .2, .3)
	if !ok || tt < .8 || tt > 1 || at.Distance(p.Vec2{}) > .001 {
		t.Fatal("stopped-target later contact", tt, at, ok)
	}
}
