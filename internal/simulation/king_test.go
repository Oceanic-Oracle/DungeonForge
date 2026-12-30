package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"math"
	"slices"
	"testing"
)

func kingArena(t *testing.T, classes ...protocol.ClassID) *World {
	t.Helper()
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 15, g.Layout)
	for i, c := range classes {
		if i == 3 {
			// Future four-hero stress case. Live lobbies require three distinct classes.
			extra := *w.Players[2]
			extra.ID = 4
			extra.Name = "Fourth"
			w.Players[4] = &extra
		} else if err = w.AddPlayer(protocol.EntityID(i+1), string(c), c); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range w.Dungeon.Rooms {
		if r.Role == dungeon.RoleFinal {
			// Keep the exact accepted v11 seed-15 test arena (22 x 20 m
			// and its two original corner props) for the historical
			// isolated Morgrave combat comparisons. The v12 Lich crypt
			// has a new 24 m floor and different environment; that must
			// not silently change these earlier Morgrave fixture inputs.
			// The actual campaign Morgrave route/gates are tested separately.
			before := r.Bounds
			center := before.Center()
			half := protocol.Vec2{X: 11, Y: 10}
			r.Bounds = dungeon.Rect{Min: center.Sub(half), Max: center.Add(half)}
			w.Dungeon.Props = slices.DeleteFunc(w.Dungeon.Props, func(q dungeon.Prop) bool { return before.Contains(q.Position) })
			w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Kind: dungeon.Brazier, Position: center.Add(protocol.Vec2{X: 9, Y: -8}), Radius: .35, Yaw: 2.7934864}, dungeon.Prop{Kind: dungeon.Cage, Position: center.Add(protocol.Vec2{X: -9, Y: 8}), Radius: .6})
			for _, edge := range w.Dungeon.Neighbors(r.ID) {
				gate := w.Dungeon.Doors[edge.Exit]
				distance := float32(2)
				if gate.Inward.X != 0 {
					distance = 1
				}
				gate.Position = gate.Position.Add(gate.Inward.Mul(distance))
				corridor := &w.Dungeon.Corridors[edge.Corridor]
				switch {
				case gate.Inward.X > 0:
					corridor.Max.X = gate.Position.X
				case gate.Inward.X < 0:
					corridor.Min.X = gate.Position.X
				case gate.Inward.Y > 0:
					corridor.Max.Y = gate.Position.Y
				case gate.Inward.Y < 0:
					corridor.Min.Y = gate.Position.Y
				}
			}
			r.Spawns = []dungeon.Spawn{{Kind: protocol.Morgrave, Position: r.Bounds.Center()}}
			clearedBossApproachFixture(t, w, r)
			w.Players[1].Position = r.Bounds.Center().Add(protocol.Vec2{Y: 6})
			w.Step(config.FixedDelta)
			if w.king == nil {
				t.Fatal("missing king")
			}
			return w
		}
	}
	t.Fatal("no final")
	return nil
}
func kingSteps(w *World, n int) {
	for range n {
		w.Step(config.FixedDelta)
	}
}

// A wide fracture can be escaped radially, laterally, or by spending
// the ordinary dash. Choose a feasible route based on the visible cue and
// nearby walls, not the old narrow-lane sidestep assumption.
func kingBotEvadeCone(w *World, h *Player) {
	k := w.king
	o := k.boss.Position
	remaining := float32(k.End-w.Tick) * config.FixedDelta * config.PlayerSpeed
	safe := func(pos protocol.Vec2) float32 {
		d := pos.Sub(o)
		return max(d.Length()-config.KingHewReach, float32(math.Abs(float64(d.Dot(k.Direction.Perp()))))-d.Dot(k.Direction)*float32(math.Tan(config.KingHewHalfAngle)))
	}
	best := float32(-100)
	chosen := h.Input.Move
	dash := false
	for _, useDash := range []bool{false, true} {
		if useDash && (best > .3 || h.DashCooldown > 0 || h.Resources.Mana < config.DashManaCost) {
			continue
		}
		for i := 0; i <= 16; i++ {
			angle := float64(i) * math.Pi / 8
			dir := protocol.Vec2{X: float32(math.Cos(angle)), Y: float32(math.Sin(angle))}
			if i == 16 {
				if useDash {
					continue
				}
				dir = protocol.Vec2{}
			}
			distance := remaining
			if useDash {
				distance += config.DashDistance
			}
			end := w.Dungeon.Move(h.Position, dir.Mul(distance), config.PlayerRadius)
			score := safe(end)
			if h.Class == protocol.Guardian && score > .15 {
				// Stay near a safe melee position instead of retreating
				// across the entire room every time the fissure is cast.
				score = 20 - float32(math.Abs(float64(end.Distance(o)-2.2)))
			}
			if useDash {
				score -= .15
			}
			if score > best {
				best, chosen, dash = score, dir, useDash
			}
		}
	}
	h.Input.Move = chosen
	if dash {
		_ = w.dash(h)
	}
}

func playKing(t *testing.T, w *World) {
	t.Helper()
	start := w.Tick
	heroes := w.sortedPlayers()
	for _, p := range heroes {
		t.Log(p.Class, p.Resources.MaxHP, p.RewardHistory)
	}
	hp := w.king.boss.MaxHP
	room := w.Dungeon.Room(w.king.boss.RoomID)
	expectVictory := room.Role == dungeon.RoleFinal || w.practice != nil && room.ID == "king"
	taken := make([]float32, len(heroes))
	for w.king != nil && w.Tick-start < 3600 {
		k := w.king
		for _, p := range heroes {
			if p.Dead {
				continue
			}
			target := k.boss
			d := target.Position.Sub(p.Position)
			dir := d.Normalize()
			p.Input.Move = protocol.Vec2{}
			rangeToKeep := float32(2.2)
			if p.Class != protocol.Guardian {
				rangeToKeep = 7
			}
			if p.Class == protocol.Cleric {
				// Shorten projectile flight time for the slower staff.
				rangeToKeep = 6
			}
			if d.Length() > rangeToKeep+.25 {
				p.Input.Move = dir
			} else if d.Length() < rangeToKeep-.25 && p.Class != protocol.Guardian {
				p.Input.Move = dir.Mul(-1)
			}
			// A full retreat through the active blade, rather than stepping
			// back INTO the swing as soon as its old static sector is left.
			sweeping := k.Action == protocol.Sweep || k.Action == protocol.Recover && k.LastAction == protocol.Sweep && w.Tick-k.Contact <= config.KingSweepFollowTicks
			if sweeping && d.Length() < 5 {
				p.Input.Move = dir.Mul(-1)
				if k.Action == protocol.Sweep && d.Length() < 2.4 && p.DashCooldown <= 0 && p.AttackCooldown > 0 {
					_ = w.dash(p)
				}
			}
			// The compact free-hand cue is escaped by a short sidestep,
			// without spending dash or retreating out of melee range.
			if k.Action == protocol.KingBash && w.Tick-k.Start >= 4 && d.Length() < 3 {
				side := k.Direction.Perp()
				if d.Dot(side) > 0 {
					side = side.Mul(-1)
				}
				p.Input.Move = side
			}
			if k.Action == protocol.Pounce || k.Action == protocol.KingHew {
				side := k.Direction.Perp()
				if d.Dot(side) > 0 {
					side = side.Mul(-1)
				}
				if k.Action == protocol.KingHew {
					kingBotEvadeCone(w, p)
				} else if math.Abs(float64(d.Dot(side))) < 1.6 {
					p.Input.Move = side
				}
			}
			p.InputAge = 0
			attackDir, attackDist := dir, d.Length()
			// A melee player must lead a crossing runner, not swing at the
			// empty square it occupied nine to thirteen simulation ticks ago.
			// Estimate from the current visible velocity; no future target data.
			if p.Class == protocol.Guardian && k.Action == protocol.Pounce {
				step := p.swordStep % 3
				if w.Tick > p.swordDeadline {
					step = 0
				}
				lead := float32(math.Ceil(float64(config.SwordChain[step].Ticks)*.6)) - 1
				future := target.Position.Add(target.Velocity.Mul(lead * config.FixedDelta))
				rel := future.Sub(p.Position.Add(p.Input.Move.Mul(config.PlayerSpeed * lead * config.FixedDelta)))
				attackDir, attackDist = rel.Normalize(), rel.Length()
			}
			p.Input.Aim = attackDir
			p.Aim = attackDir
			if p.AttackCooldown <= 0 && attackDist < config.Classes[p.Class].AttackRange+target.Radius {
				_ = w.ApplyAction(p.ID, protocol.Action{Kind: protocol.ActionAttack, Sequence: p.LastActionSequence + 1})
			}
		}
		w.Step(config.FixedDelta)
		for _, hit := range w.HitEffects {
			if hit.Tick == w.Tick {
				for i, p := range heroes {
					if hit.TargetID == p.ID {
						taken[i] += hit.Damage
					}
				}
			}
		}
	}
	t.Logf("HP %.0f, %.2fs damage %v victory %v", hp, float64(w.Tick-start)/30, taken, w.Victory)
	if w.Victory != expectVictory || w.Defeat || room.State != dungeon.RoomCleared {
		t.Fatal("playthrough failed")
	}
}

func TestKingParty(t *testing.T) {
	for n := 2; n <= 4; n++ {
		w := kingArena(t, []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric, protocol.Ranger}[:n]...)
		if w.king.boss.HP != float32(900+585*(n-1)) {
			t.Fatal("hp")
		}
		playKing(t, w)
	}
}

func TestKingGeometry(t *testing.T) {
	f := protocol.Vec2{X: 1}
	if !kingSector(protocol.Vec2{X: config.KingSweepRadius}, f) || kingSector(protocol.Vec2{X: config.KingSweepRadius + .01}, f) || !kingSector(protocol.Vec2{X: 1, Y: 1.7320508}, f) || kingSector(protocol.Vec2{X: 1, Y: 1.733}, f) {
		t.Fatal("sector")
	}
	for _, mode := range []string{"walk", "dash", "hit", "shield"} {
		w := kingArena(t, protocol.Guardian)
		p, k := w.Players[1], w.king
		p.Position = k.boss.Position.Add(f.Mul(2))
		kingSteps(w, 45)
		if k.Action != protocol.Sweep || k.End != w.Tick+config.KingSweepTicks {
			t.Fatal(k)
		}
		p.InvulnerableUntil = 0
		switch mode {
		case "walk":
			p.Input.Move = f
			p.InputAge = 0
		case "dash":
			p.Input.Move = f
			if w.dash(p) != nil {
				t.Fatal("dash")
			}
		case "shield":
			p.ShieldUntil = w.Time + 2
		}
		kingSteps(w, config.KingSweepTicks)
		if math.Abs(float64(p.Resources.HP-map[string]float32{"hit": 180 - config.KingSweepDamage, "walk": 180, "dash": 180, "shield": 180 - config.KingSweepDamage*.4}[mode])) > .01 {
			t.Fatal(mode, p.Resources.HP)
		}
	}
}
func TestKingControlAndClock(t *testing.T) {
	w := kingArena(t, protocol.Guardian, protocol.Ranger, protocol.Cleric)
	k := w.king
	b := k.boss
	p := w.Players[1]
	p.Position = b.Position.Add(protocol.Vec2{X: 2})
	w.Players[3].Position = p.Position
	kingSteps(w, 45)
	origin, dir, end := b.Position, k.Direction, k.End
	w.applySkill(p, protocol.Shout, dir, p.Position)
	w.applySkill(w.Players[3], protocol.Wave, dir, p.Position)
	w.spawnProjectile(protocol.PowerArrow, 2, false, p.Position, dir.Mul(-1), 19, 15, .2, 1)
	b.RootUntil = w.Time + 2
	kingSteps(w, 5)
	if b.Position != origin || k.Direction != dir || k.End != end || b.State == "stunned" || b.HP != 2070-40-15 {
		t.Fatal(b, k)
	}
	kingSteps(w, int(end-w.Tick))
	if p.Resources.HP != 180-config.KingSweepDamage {
		t.Fatal("control cancelled swing")
	}
	w.damageEnemy(b, b.HP-b.MaxHP*.5, 1)
	if k.Phase != 2 || k.Action != protocol.Roar || k.End-k.Start != config.KingRoarTicks {
		t.Fatal("transition did not take priority", k)
	}
}
