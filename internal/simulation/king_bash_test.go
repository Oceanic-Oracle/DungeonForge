package simulation

import (
	"math"
	"reflect"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// In the genuine training encounter, the stationary centre-line target
// sees the new skill without forcing actions or changing the boss's HP.
func TestKingBashNaturalTraining(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Runner", p.Guardian); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	h.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{Y: 3})
	kingSteps(w, 1)
	k := w.king
	for n := 0; n < 450 && k.Action != p.KingBash; n++ {
		kingSteps(w, 1)
	}
	if k.Action != p.KingBash || k.Phase != 1 || k.End-k.Start != config.KingBashTicks {
		t.Fatal("bash did not appear naturally", k)
	}
	start := k.Start
	kingSteps(w, int(k.End-w.Tick))
	for _, hit := range w.HitEffects {
		if hit.BossAction == p.KingBash && hit.Tick == w.Tick && hit.TargetID == h.ID {
			if hit.Damage != config.KingBashDamage || hit.BossPush.Length() < config.KingBashPush-.01 || k.Action != p.Recover || k.LastAction != p.KingBash || h.conditions[p.Stun] != (p.ConditionTimer{Source: k.ID, Start: w.Tick, End: w.Tick + config.KingBashStun}) {
				t.Fatal("natural incorrect contact", k, hit)
			}
			t.Logf("first naturally selected bash: tick %d, %.2fs; damage %.0f, shove %.3fm", start, float64(start)/p.TickRate, hit.Damage, hit.BossPush.Length())
			return
		}
	}
	t.Fatal("stationary centre-line victim missed", k, h.Position)
}

// A seeded decision replaces normal cuts only, with no extra action count,
// no repeat spam, and an upper bound on eligible opportunities without it.
func TestKingBashVariesMeleeCadence(t *testing.T) {
	var patterns [][]p.KingAction
	for _, seed := range []int64{1, 2, 15, 37, 42} {
		w := kingArena(t, p.Guardian)
		w.seed = seed
		k, h := w.king, w.Players[1]
		k.boss.Position = w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
		h.InvulnerableUntil = w.Time + 120
		last, count := -10, 0
		var actions []p.KingAction
		for i := 0; i < 18; i++ {
			h.Position = k.boss.Position.Add(p.Vec2{X: 1.75})
			h.RoomID = k.boss.RoomID
			k.set(p.Approach, w.Tick, 0)
			w.kingApproach()
			action := k.Action
			actions = append(actions, action)
			if i%3 == 2 {
				if action != p.KingHew {
					t.Fatal("bash stole fissure slot", seed, i, action)
				}
			} else if action != p.Sweep && action != p.KingBash {
				t.Fatal("unexpected attack", seed, i, action)
			}
			if action == p.KingBash {
				if i == 0 || i-last < 3 {
					t.Fatal("repeat spam or opening changed", seed, i, last)
				}
				last, count = i, count+1
			}
			kingSteps(w, int(k.End-w.Tick))
			kingSteps(w, int(k.End-w.Tick))
		}
		if count < 2 || count > 6 {
			t.Fatal("lack of useful variety", seed, actions)
		}
		if k.blows != 18 {
			t.Fatal("extra attack pressure", seed, k.blows)
		}
		patterns = append(patterns, actions)
		t.Log(seed, count, actions)
	}
	same := true
	for _, q := range patterns[1:] {
		if !reflect.DeepEqual(q, patterns[0]) {
			same = false
		}
	}
	if same {
		t.Fatal("identical scripted patterns")
	}
}

// Raise, commit, and hammer: exact contact frame, physical socket, multiple
// close party targets, one miss just to the side, and a real melee punish
// during the long planted recovery. The hit event retains pre-shove centre.
func TestKingBashPhysicalContact(t *testing.T) {
	w := kingArena(t, p.Guardian, p.Ranger, p.Cleric)
	k := w.king
	o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
	k.boss.Position = o
	k.Direction = p.Vec2{X: 1}
	k.stepBudget = 0
	local := config.KingBashFist()
	fist := o.Add(k.Direction.Mul(local.Y)).Sub(k.Direction.Perp().Mul(local.X))
	hs := w.sortedPlayers()
	offsets := []p.Vec2{{X: .35}, {Y: config.KingBashRadius + config.PlayerRadius + .025}, {Y: -.65}}
	starts := make(map[p.EntityID]p.Vec2)
	for i, h := range hs {
		h.Position = fist.Add(offsets[i])
		h.RoomID = k.boss.RoomID
		h.InvulnerableUntil = 0
		starts[h.ID] = h.Position
	}
	k.set(p.KingBash, w.Tick, config.KingBashTicks)
	end := k.End
	kingSteps(w, config.KingBashTicks-1)
	for _, h := range hs {
		if h.Resources.HP != h.Resources.MaxHP || h.Position != starts[h.ID] || w.incapacitated(h) {
			t.Fatal("early fist contact", h.ID)
		}
	}
	kingSteps(w, 1)
	if k.Action != p.Recover || k.LastAction != p.KingBash || k.Contact != end || k.End-k.Start != config.KingBashRecovery {
		t.Fatal("incorrect contact/recovery clock", k)
	}
	hits := 0
	for _, hit := range w.HitEffects {
		if hit.Tick == end {
			hits++
			if !hit.Boss || hit.BossAction != p.KingBash || hit.BossLead != 0 || hit.Position != starts[hit.TargetID] || hit.BossPush.Distance(k.Direction.Mul(config.KingBashPush)) > .002 || hit.Incoming != k.Direction {
				t.Fatal("bad contact/shove metadata", hit)
			}
		}
	}
	if hits != 2 {
		t.Fatal("unexpected fist volume", hits)
	}
	for i, h := range hs {
		damage, push := float32(config.KingBashDamage), float32(config.KingBashPush)
		if i == 1 {
			damage, push = 0, 0
		}
		checkValue(t, h.Resources.MaxHP-h.Resources.HP, damage)
		if h.Position.Distance(starts[h.ID].Add(k.Direction.Mul(push))) > .002 || w.incapacitated(h) != (i != 1) {
			t.Fatal("wrong shove or crowd control", h.ID, h.Position)
		}
		if i != 1 && h.conditions[p.Stun] != (p.ConditionTimer{Source: k.ID, Start: end, End: end + config.KingBashStun}) {
			t.Fatal("wrong stun clock", h.ID, h.conditions)
		}
	}
	// Control is denied during exactly these nine ticks; a new action
	// and normal movement are permitted after expiry. This also proves
	// the remaining opening fits the actual basic attack contact.
	h := hs[0]
	pushed := h.Position
	if err := w.ApplyInput(h.ID, p.Input{Sequence: h.Input.Sequence + 1, Move: p.Vec2{X: 1}, Aim: p.Vec2{X: -1}}); err != nil {
		t.Fatal(err)
	}
	if h.Input.Move != (p.Vec2{}) {
		t.Fatal("movement accepted while stunned")
	}
	if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Sequence: h.LastActionSequence + 1}); err == nil {
		t.Fatal("attack accepted while stunned")
	}
	kingSteps(w, config.KingBashStun-1)
	if !w.incapacitated(h) || h.Position != pushed {
		t.Fatal("stun expired too soon or movement during stun")
	}
	kingSteps(w, 1)
	if w.Tick != end+config.KingBashStun || w.incapacitated(h) || !w.immune(h) {
		t.Fatal("control failed to return on deadline", h.conditions)
	}
	if err := w.ApplyInput(h.ID, p.Input{Sequence: h.Input.Sequence + 1, Move: p.Vec2{}, Aim: o.Sub(h.Position).Normalize()}); err != nil {
		t.Fatal(err)
	}

	h.Aim = o.Sub(h.Position).Normalize()
	h.Input.Aim = h.Aim
	before, hp := k.boss.HP, h.Resources.HP
	if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Sequence: h.LastActionSequence + 1}); err != nil {
		t.Fatal(err)
	}
	kingSteps(w, config.KingBashRecovery-config.KingBashStun-1)
	checkValue(t, before-k.boss.HP, config.SwordChain[0].Damage)
	if h.Resources.HP != hp || k.Action != p.Recover || k.boss.Position != o {
		t.Fatal("no genuine recovery window", k)
	}
}

// A late walk can escape the locked bearing. A dash never gets pushed,
// a wall stops fist or shove at the correct side, and threshold cancellation
// removes the pending contact.
func TestKingBashDodgeWallAndCancel(t *testing.T) {
	for _, mode := range []string{"walk", "dash", "fist-wall", "shove-wall", "threshold", "death"} {
		t.Run(mode, func(t *testing.T) {
			w := kingArena(t, p.Guardian)
			k, h := w.king, w.Players[1]
			o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
			k.boss.Position = o
			dir := p.Vec2{X: 1}
			k.Direction = dir
			k.stepBudget = config.KingBashStepReach
			h.Position = o.Add(p.Vec2{X: 2.18})
			h.RoomID = k.boss.RoomID
			h.InvulnerableUntil = 0
			k.set(p.KingBash, w.Tick, config.KingBashTicks)
			kingSteps(w, config.KingBashStepTicks)
			if k.Direction != dir || math.Abs(float64(k.boss.Position.Distance(o)-config.KingBashStepReach)) > .002 {
				t.Fatal("not locked small step", k)
			}
			planted := k.boss.Position
			start := h.Position
			switch mode {
			case "walk":
				h.Input.Move = dir.Perp()
			case "dash":
				h.Input.Move = dir.Perp()
				if err := w.dash(h); err != nil {
					t.Fatal(err)
				}
				h.Input.Move = p.Vec2{}
			case "fist-wall":
				w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: planted.Add(dir.Mul(.87)), Half: p.Vec2{X: .04, Y: .5}})
			case "shove-wall":
				w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: start.Add(dir.Mul(config.PlayerRadius + .17)), Half: p.Vec2{X: .04, Y: 1}})
			case "threshold":
				w.damageEnemy(k.boss, k.boss.MaxHP*.51, h.ID)
			case "death":
				w.damageEnemy(k.boss, 99999, h.ID)
			}
			for n := config.KingBashStepTicks; n < config.KingBashTicks; n++ {
				h.InputAge = 0
				kingSteps(w, 1)
			}
			if mode == "shove-wall" {
				if h.Resources.MaxHP-h.Resources.HP != config.KingBashDamage || h.Position.Distance(start) >= config.KingBashPush-.1 || !w.Dungeon.CanOccupy(h.Position, config.PlayerRadius) {
					t.Fatal("shove not clipped on near wall", h.Position, h.Resources)
				}
				for _, hit := range w.HitEffects {
					if hit.BossAction == p.KingBash && hit.BossPush.Distance(h.Position.Sub(start)) > .001 {
						t.Fatal("unclipped event vector", hit)
					}
				}
			} else if h.Resources.HP != h.Resources.MaxHP {
				t.Fatal("avoidable or occluded hit", h.Resources)
			}
			if w.incapacitated(h) != (mode == "shove-wall") {
				t.Fatal("incorrect stun on dodge/wall/cancel", mode, h.conditions)
			}
			if mode == "death" {
				if !w.Victory || w.Snapshot().King != nil {
					t.Fatal("pending contact after death")
				}
			} else if mode == "threshold" {
				if k.Action != p.Roar || k.Phase != 2 {
					t.Fatal("threshold failed", k)
				}
			} else if k.Direction != dir || k.boss.Position != planted || k.LastAction != p.KingBash {
				t.Fatal("steered or failed to recover", k)
			}
		})
	}
}

// A physical hit can still damage/shove a protected hero, but must obey
// the game's ordinary control immunity (including the Guardian Avatar).
// Invulnerability is different: it prevents hit, shove and stun together.
func TestKingBashStunRespectsProtection(t *testing.T) {
	for _, mode := range []string{"immune", "avatar", "invulnerable", "shield", "lethal"} {
		t.Run(mode, func(t *testing.T) {
			w := kingArena(t, p.Guardian)
			k, h := w.king, w.Players[1]
			o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
			k.boss.Position = o
			k.Direction = p.Vec2{X: 1}
			k.stepBudget = 0
			h.Position = o.Add(p.Vec2{X: 1.55})
			h.RoomID = k.boss.RoomID
			h.InvulnerableUntil = 0
			switch mode {
			case "immune":
				h.setCondition(p.ControlImmunity, p.ConditionTimer{Start: w.Tick, End: w.Tick + 60, Source: 7})
			case "avatar":
				h.AvatarUntil = w.Time + 2
				h.TemporaryHP = 20
			case "invulnerable":
				h.InvulnerableUntil = w.Time + 2
			case "shield":
				h.ShieldUntil = w.Time + 2
			case "lethal":
				h.Resources.HP = 3
			}
			start, hp := h.Position, h.Resources.HP
			k.set(p.KingBash, w.Tick, config.KingBashTicks)
			kingSteps(w, config.KingBashTicks)
			wantStun := mode == "shield"
			if w.incapacitated(h) != wantStun {
				t.Fatal("protection/standard shield policy", mode, h.conditions)
			}
			if mode == "invulnerable" && (h.Resources.HP != hp || h.Position != start) {
				t.Fatal("invulnerable hero hit or shoved", h.Resources, h.Position)
			}
			if mode == "immune" && (hp-h.Resources.HP != config.KingBashDamage || h.Position == start) {
				t.Fatal("control immunity incorrectly blocks physical hit", h.Resources, h.Position)
			}
			if mode == "avatar" && (hp != h.Resources.HP || h.TemporaryHP != 20-config.KingBashDamage || h.Position == start) {
				t.Fatal("avatar absorption/protection mismatch", h.Resources, h.TemporaryHP)
			}
			if mode == "shield" {
				checkValue(t, hp-h.Resources.HP, config.KingBashDamage*.4)
			}
			if mode == "lethal" && (!h.Dead || h.conditions[p.Stun].End != 0) {
				t.Fatal("dead player control", h.conditions)
			}
		})
	}
}
