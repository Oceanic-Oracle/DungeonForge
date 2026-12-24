package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestKingRoar(t *testing.T) {
	w := kingArena(t, p.Guardian, p.Cleric, p.Ranger)
	k := w.king
	a, b, c := w.Players[1], w.Players[2], w.Players[3]
	a.Position = w.Dungeon.Room(k.boss.RoomID).Bounds.Center().Add(p.Vec2{X: 7})
	b.setCondition(p.ControlImmunity, p.ConditionTimer{Start: w.Tick, End: w.Tick + 90})
	k.sequence = 2
	w.windKing(a)
	if k.Action != p.Roar {
		t.Fatal(k)
	}
	kingSteps(w, config.KingRoarTicks-1)
	if w.incapacitated(a) {
		t.Fatal("early roar")
	}
	c.Input.Move = p.Vec2{X: 1}
	if err := w.dash(c); err != nil {
		t.Fatal(err)
	}
	kingSteps(w, 1)
	if !w.incapacitated(a) || a.conditions[p.Stun].Source != k.ID || w.incapacitated(b) || w.incapacitated(c) {
		t.Fatal("room stun, immunity or dodge", a.conditions, b.conditions, c.conditions)
	}
	kingSteps(w, config.KingStun)
	if w.incapacitated(a) || !w.immune(a) || k.Action != p.Brace || k.End-w.Tick < 18 {
		t.Fatal("no escape window", a.conditions, k)
	}
	k.set(p.Roar, w.Tick, 1)
	kingSteps(w, 1)
	if w.incapacitated(a) {
		t.Fatal("stun chained")
	}
}

func TestKingChain(t *testing.T) {
	for _, mode := range []string{"pull", "wall", "dash", "immune", "sidestep", "disconnect", "phase", "death"} {
		t.Run(mode, func(t *testing.T) {
			w := kingArena(t, p.Guardian, p.Cleric)
			k, h := w.king, w.Players[1]
			origin := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
			k.boss.Position = origin
			k.Direction = p.Vec2{X: 1}
			h.Position = origin.Add(k.Direction.Mul(6))
			k.sequence = 1
			w.windKing(h)
			if k.Action != p.Hook || k.Hooked != h.ID {
				t.Fatal(k)
			}
			if mode == "sidestep" {
				h.Position.Y += 1
			}
			if mode == "immune" {
				h.AvatarUntil = w.Time + 2
			}
			start := h.Position
			kingSteps(w, config.KingHookTicks)
			if mode == "sidestep" || mode == "immune" {
				if k.Action != p.Recover || k.End-k.Start != config.KingMiss || h.Position != start {
					t.Fatal(k, h.Position)
				}
				return
			}
			if k.Action != p.Pull {
				t.Fatal("no hook", k)
			}
			switch mode {
			case "wall":
				w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: start.Sub(k.Direction.Mul(1.15)), Half: p.Vec2{X: .3, Y: 2}})
			case "dash":
				h.Input.Move = p.Vec2{Y: 1}
				if err := w.dash(h); err != nil {
					t.Fatal(err)
				}
				h.Input.Move = p.Vec2{}
				start = h.Position
			case "disconnect":
				w.RemovePlayer(h.ID)
			case "phase":
				w.damageEnemy(k.boss, k.boss.MaxHP*.7, 1)
			case "death":
				w.damageEnemy(k.boss, 9999, 1)
			case "pull":
				kingSteps(w, config.KingPullTicks)
				if h.Position.Distance(origin.Add(k.Direction.Mul(config.KingStopRange))) > .001 || k.Hooked != 0 || k.Action != p.Recover || k.End-k.Start != config.KingComboGap {
					t.Fatal(h.Position, k)
				}
				return
			}
			kingSteps(w, 1)
			if h.Position != start || mode == "death" && (!w.Victory || w.Snapshot().King != nil) || mode != "death" && k.Hooked != 0 {
				t.Fatal("stale hook", k, h.Position)
			}
			if mode != "phase" && mode != "death" && (k.Action != p.Recover || k.End-k.Start != config.KingMiss) {
				t.Fatal("missing recovery", k)
			}
		})
	}
}

func TestKingRifts(t *testing.T) {
	w := kingArena(t, p.Guardian, p.Ranger, p.Cleric)
	k := w.king
	a, b, c := w.Players[1], w.Players[2], w.Players[3]
	o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
	k.boss.Position = o
	k.Direction = p.Vec2{X: 1}
	w.windKing(a)
	if k.Action != p.Shockwave || len(k.Flanks) != 2 {
		t.Fatal(k)
	}
	a.Position = o.Add(k.Direction.Mul(.75))
	b.Position = o.Add(k.Flanks[0].Direction.Mul(5))
	c.Position = o.Add(k.Direction.Mul(6))
	kingSteps(w, config.KingWaveTicks)
	saved := w.Snapshot().King
	for range 10 {
		c.Input.Move = p.Vec2{Y: 1}
		c.InputAge = 0
		kingSteps(w, 1)
	}
	c.Input.Move = p.Vec2{}
	kingSteps(w, 20)
	if a.Resources.MaxHP-a.Resources.HP != config.KingWaveDamage || b.Resources.MaxHP-b.Resources.HP != config.KingWaveDamage || c.Resources.HP != c.Resources.MaxHP {
		t.Fatal(a.Resources, b.Resources, c.Resources)
	}
	if saved.Flanks[0].Distance != 0 || saved.Wave.Distance != 0 {
		t.Fatal("snapshot mutated")
	}
	w.damageEnemy(k.boss, k.boss.MaxHP*.4, 1)
	if len(k.Flanks) != 0 || k.Wave != nil {
		t.Fatal("phase left fronts")
	}
}

func TestKingShoulder(t *testing.T) {
	for _, miss := range []bool{false, true} {
		w := kingArena(t, p.Guardian)
		k, h := w.king, w.Players[1]
		o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
		k.boss.Position = o
		h.Position = o.Add(p.Vec2{X: 5})
		k.Direction = p.Vec2{X: 1}
		k.sequence, k.combo = 2, 1
		w.windKing(h)
		if k.Action != p.Brace {
			t.Fatal(k)
		}
		if miss {
			h.Position.Y += 2
		}
		kingSteps(w, config.KingBraceTicks)
		if k.boss.Position != o || k.Action != p.Shoulder {
			t.Fatal("early charge", k)
		}
		kingSteps(w, 20)
		damage := h.Resources.MaxHP - h.Resources.HP
		if !w.Dungeon.CanOccupy(k.boss.Position, k.boss.Radius) || k.Action != p.Recover || k.boss.Position.Y != o.Y || k.boss.Position == o {
			t.Fatal(k)
		}
		if miss && (k.End-k.Start != config.KingMiss || damage != 0) || !miss && damage != config.KingRushDamage {
			t.Fatal(k, damage)
		}
	}
}

func TestKingTrainingRepeat(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Hero", p.Guardian); err != nil {
		t.Fatal(err)
	}
	command := func(cmd string) {
		if err := w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Command: cmd, Choice: 2, Epoch: w.practice.Epoch, Sequence: w.Players[1].LastActionSequence + 1}); err != nil {
			t.Fatal(cmd, err)
		}
	}
	command("boss")
	w.Players[1].Position = w.Dungeon.Room("king").Bounds.Center()
	var start p.Vec2
	for run := 0; run < 2; run++ {
		kingSteps(w, 1)
		k := w.king
		if k == nil || k.Phase != 3 || k.Hooked != 0 || k.Wave != nil || k.combo != 0 || w.incapacitated(w.Players[1]) {
			t.Fatal("dirty restart", k)
		}
		if run == 0 {
			start = k.boss.Position
		} else if k.boss.Position != start {
			t.Fatal("different arena")
		}
		kingSteps(w, config.KingAdvance)
		if k.Action != p.Roar || k.End-k.Start != config.KingRoarTicks {
			t.Fatal("missing roar", k)
		}
		kingSteps(w, config.KingRoarTicks+config.KingComboGap+1)
		if k.Action != p.Brace || k.End-k.Start >= config.KingBraceTicks {
			t.Fatal("combo not accelerated", k)
		}
		kingSteps(w, config.KingStun)
		h := w.Players[1]
		h.Input.Move = k.Direction.Perp()
		if err = w.dash(h); err != nil {
			t.Fatal(err)
		}
		h.Input.Move = p.Vec2{}
		kingSteps(w, 32)
		if k.Action != p.Exposed || h.Resources.HP != h.Resources.MaxHP || k.LastAction != p.Shoulder {
			t.Fatal("no punish window", k, h.Resources)
		}
		if run == 0 {
			command("repeat")
		}
	}
}
