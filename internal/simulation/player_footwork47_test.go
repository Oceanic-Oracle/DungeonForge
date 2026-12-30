package simulation

import (
	"math"
	"testing"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// One actual spawned enemy and fresh starting equipment. Pin enemy translation
// so movement and impact measured here belong to the hero, not AI chasing them.
func footworkEncounter(t *testing.T, class p.ClassID, gap float32) (*World, *Player, *Enemy) {
	t.Helper()
	w, h := newTestWorld(t, class)
	r := w.Dungeon.Room("warrior")
	h.Position, h.RoomID, r.Visited = r.Bounds.Center(), r.ID, true
	r.Spawns = []dungeon.Spawn{{Kind: p.SkeletonWarrior, Position: h.Position.Add(p.Vec2{X: gap})}}
	w.startRoom(r)
	for _, e := range w.Enemies {
		if e.Kind == p.SkeletonWarrior {
			e.RootUntil = 20
			return w, h, e
		}
	}
	t.Fatal("no spawned enemy")
	return nil, nil, nil
}

func footInput(t *testing.T, w *World, h *Player, move, aim p.Vec2) {
	t.Helper()
	if err := w.ApplyInput(h.ID, p.Input{Sequence: h.Input.Sequence + 1, Move: move, Aim: aim}); err != nil {
		t.Fatal(err)
	}
}
func footAction(t *testing.T, w *World, h *Player, k p.ActionKind) {
	t.Helper()
	if err := w.ApplyAction(h.ID, p.Action{Kind: k, Sequence: h.LastActionSequence + 1}); err != nil {
		t.Fatal(err)
	}
}

func TestGuardianFootworkContactSnapshots(t *testing.T) {
	fwd := p.Vec2{X: 1}
	for i, wantTick := range []int{9, 11, 13} {
		w, h, e := footworkEncounter(t, p.Guardian, 3.33)
		h.swordStep = uint8(i)
		e.HP, e.MaxHP = 100, 100
		begin, old := h.Position, h.Position
		footInput(t, w, h, p.Vec2{}, fwd)
		footAction(t, w, h, p.ActionAttack)
		for tick := 1; tick <= wantTick+1; tick++ {
			footInput(t, w, h, p.Vec2{}, fwd)
			w.Step(config.FixedDelta)
			s := w.Snapshot()
			hero := s.Players[0]
			if hero.SwordStep != uint8(i+1) || hero.Aim.Dot(fwd) < .999 || !hero.AttackPending {
				t.Fatal("swing pose", hero)
			}
			if d := hero.Position.Sub(old); d.Distance(hero.Velocity.Mul(config.FixedDelta)) > .0001 || d.X < -.00001 {
				t.Fatalf("step %d frame %d root %v motion %v", i+1, tick, d, hero.Velocity)
			}
			old = hero.Position
			if tick == 1 && old != begin {
				t.Fatal("teleported on press")
			}
			if tick < wantTick && (e.HP != 100 || len(s.Hits) > 0) {
				t.Fatal("hit before active frame", tick)
			}
			if tick == wantTick {
				d := hero.Position.Distance(begin)
				if d < .4 || d > config.SwordAdvance[i]+.002 || e.HP != 100-[]float32{18, 20, 28}[i] {
					t.Fatalf("strike %d travel %.3f hp %.1f", i+1, d, e.HP)
				}
				if len(s.Hits) == 0 || s.Hits[0].Sword == nil || s.Hits[0].Sword.Step != uint8(i+1) || s.Hits[0].Tick != s.Tick {
					t.Fatal("missing visual contact", s.Hits)
				}
				if (e.State == "stunned") != (i == 2) {
					t.Fatal("wrong flinch", i, e.State)
				}
			}
		}
	}
}
func TestGuardianFootworkNeverDragsOrClips(t *testing.T) {
	fwd := p.Vec2{X: 1}
	for _, tc := range []string{"retreat", "wall", "tooFar", "root", "empty", "back", "occluded", "body"} {
		t.Run(tc, func(t *testing.T) {
			w, h, e := footworkEncounter(t, p.Guardian, 3.25)
			start := h.Position
			var move p.Vec2
			switch tc {
			case "retreat":
				move.X = -1
			case "wall":
				w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Radius: .35, Position: h.Position.Add(p.Vec2{X: .65, Y: .45})})
			case "occluded":
				w.Dungeon.Doors["blocked-sight"] = &dungeon.Door{Closed: true, Inward: p.Vec2{X: 1}, Width: 3, Position: h.Position.Add(p.Vec2{X: 1.55})}
			case "tooFar":
				e.Position.X += 2
			case "root":
				h.RootedUntil = 10
			case "empty":
				e.Dead = true
			case "back":
				e.Position = h.Position.Sub(p.Vec2{X: 3.25})
			case "body":
				other := w.spawnEnemy(w.Dungeon.Room(h.RoomID), dungeon.Spawn{Kind: p.SkeletonWarrior, Position: start.Add(p.Vec2{X: .8, Y: .64})})
				other.State, other.StateLeft = "stunned", 10
			}
			footInput(t, w, h, move, fwd)
			footAction(t, w, h, p.ActionAttack)
			for i := 0; i < 9; i++ {
				footInput(t, w, h, move, fwd)
				w.Step(config.FixedDelta)
			}
			d := h.Position.Sub(start)
			switch tc {
			case "retreat":
				if d.X > -config.PlayerSpeed*9*config.FixedDelta+.001 {
					t.Fatal("pulled towards enemy", d)
				}
			case "wall", "body":
				if d.X > .35 || float32(math.Abs(float64(d.Y))) > .001 {
					t.Fatal("clipped or slid", d)
				}
			default:
				if d.Length() > .0001 {
					t.Fatal("unwarranted step", d)
				}
			}
		})
	}
}
func TestGuardianFootworkEarlyAimLock(t *testing.T) {
	w, h, _ := footworkEncounter(t, p.Guardian, 3.25)
	forward := p.Vec2{X: 1}
	turned := combat.Rotate(forward, .30)
	footInput(t, w, h, p.Vec2{}, forward)
	footAction(t, w, h, p.ActionAttack)
	for i := 0; i < 4; i++ {
		footInput(t, w, h, p.Vec2{}, turned)
		w.Step(config.FixedDelta)
	}
	fixed := w.Snapshot().Players[0].Aim
	if fixed.Y <= .03 || fixed.Y > .21 {
		t.Fatal("unbounded/absent early adjustment", fixed)
	}
	for i := 0; i < 6; i++ {
		footInput(t, w, h, p.Vec2{}, p.Vec2{Y: -1})
		w.Step(config.FixedDelta)
	}
	if w.Snapshot().Players[0].Aim.Distance(fixed) > .0001 {
		t.Fatal("turned through contact")
	}
}
func TestRangerWithdrawOnlyWhenBreakingContact(t *testing.T) {
	for _, tc := range []string{"away", "side", "toward", "far", "blocked", "guardian", "cleric"} {
		t.Run(tc, func(t *testing.T) {
			class := p.Ranger
			if tc == "guardian" {
				class = p.Guardian
			}
			if tc == "cleric" {
				class = p.Cleric
			}
			w, h, e := footworkEncounter(t, class, 2)
			start := h.Position
			dir := p.Vec2{X: -1}
			switch tc {
			case "side":
				dir = p.Vec2{Y: 1}
			case "toward":
				dir.X = 1
			case "far":
				e.Position.X += 4
			case "blocked":
				w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Radius: .4, Position: start.Add(p.Vec2{X: -2.7})})
			}
			footInput(t, w, h, dir, p.Vec2{X: 1})
			mana := h.Resources.Mana
			cost, cd := config.DashStats(class, h.Upgrades)
			footAction(t, w, h, p.ActionDash)
			s := w.Snapshot()
			hero := s.Players[0]
			d := hero.Position.Distance(start)
			if tc == "away" {
				checkValue(t, d, config.DashDistance+config.RangerWithdrawExtra)
				cost -= config.RangerWithdrawRefund
			} else if tc == "blocked" {
				if d <= 0 || d >= 3 {
					t.Fatal("ignored obstruction", d)
				}
			} else {
				checkValue(t, d, config.DashDistance)
			}
			checkValue(t, mana-hero.Resources.Mana, cost)
			checkValue(t, hero.InvulnerableUntil, w.Time+config.DashInvulnerability)
			checkValue(t, hero.DashCooldown, cd)
			if len(s.Dashes) != 1 || s.Dashes[0].From != start || s.Dashes[0].To != hero.Position {
				t.Fatal("visual path mismatch", s.Dashes)
			}
		})
	}
}

func TestGuardianFootworkFinisherNeverStunsBossOrExtendStrongerStun(t *testing.T) {
	for _, kind := range []p.EnemyKind{p.Morgrave, p.Lich, p.LichCrystal, p.SkeletonWarrior} {
		w, h, e := footworkEncounter(t, p.Guardian, 1.8)
		e.Kind = kind
		h.swordStep = 2
		if kind == p.SkeletonWarrior {
			e.State, e.StateLeft = "stunned", 5
		}
		footInput(t, w, h, p.Vec2{}, p.Vec2{X: 1})
		footAction(t, w, h, p.ActionAttack)
		before := e.HP
		for i := 0; i < 13; i++ {
			w.Step(config.FixedDelta)
		}
		if e.HP >= before {
			t.Fatal("did not confirm damage", kind)
		}
		if kind == p.SkeletonWarrior {
			if e.State != "stunned" || e.StateLeft < 4.4 || e.StateLeft > 4.7 {
				t.Fatal("changed prior control", e.State, e.StateLeft)
			}
		} else if e.State == "stunned" {
			t.Fatal("stagger on protected entity", kind)
		}
	}
}

func TestRangerWithdrawPreservesMovingBasic(t *testing.T) {
	w, h, _ := footworkEncounter(t, p.Ranger, 2)
	start := h.Position
	aim := p.Vec2{X: 1}
	move := p.Vec2{Y: 1}
	footInput(t, w, h, move, aim)
	footAction(t, w, h, p.ActionAttack)
	fired := false
	for i := 0; i < 12; i++ {
		footInput(t, w, h, move, aim)
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		for _, shot := range s.Projectiles {
			if shot.Kind == p.Arrow && !shot.Hostile {
				if h.Position.Distance(start) < .4 || h.Velocity.Dot(move) < config.PlayerSpeed-.01 {
					t.Fatal("charged arrow planted ranger's feet", h.Position, h.Velocity)
				}
				fired = true
			}
		}
	}
	if !fired {
		t.Fatal("moving ranger failed to release arrow")
	}
}

func TestGuardianCountercutSoloTimingAndPartyLock(t *testing.T) {
	for _, name := range []string{"fresh", "small", "replaced", "extended", "capped", "late", "miss", "healed", "partial", "absorb", "cooldown", "multitarget", "coop", "disconnected", "fixture"} {
		t.Run(name, func(t *testing.T) {
			size := 1
			if name == "coop" || name == "disconnected" {
				size = 2
			}
			w := newDraft47(t, 42, size)
			for _, h := range w.sortedPlayers() {
				acceptDraft47(t, w, h, 1)
			}
			w.LockExpeditionParty()
			if name == "disconnected" {
				w.RemovePlayer(2)
			}
			h := w.Players[1]
			var room *dungeon.Room
			for _, r := range w.Dungeon.Rooms {
				if r.Role == dungeon.RoleCombat && len(r.Waves) == 0 {
					room = r
					break
				}
			}
			if room == nil {
				t.Fatal("no combat room")
			}
			start := room.Bounds.Center()
			room.Visited = true
			room.Spawns = []dungeon.Spawn{{Kind: p.SkeletonWarrior, Position: start.Add(p.Vec2{X: 1.75})}}
			for _, hero := range w.Players {
				hero.Position, hero.RoomID = start, room.ID
			}
			w.startRoom(room)
			if name == "multitarget" {
				w.spawnEnemy(room, dungeon.Spawn{Kind: p.SkeletonWarrior, Position: start.Add(p.Vec2{X: 1.7, Y: .6})})
			}
			for _, e := range w.Enemies {
				if name == "fixture" {
					e.Kind = p.LichCrystal
				}
				e.State, e.StateLeft, e.HP, e.MaxHP = "stunned", 30, 300, 300
			}
			aim := p.Vec2{X: 1}
			before := h.Resources.HP
			raw, want := float32(20), float32(6)
			switch name {
			case "small":
				raw, want = 8, 2.4
			case "capped":
				raw = 35
			case "late", "coop", "disconnected", "miss", "absorb", "healed", "fixture":
				want = 0
			case "partial":
				want = 2
			case "replaced":
				want = .6
			}
			if name == "absorb" {
				h.AvatarUntil, h.TemporaryHP = 20, 50
				h.Resources.HP -= min(15, h.Resources.HP/2)
			}
			w.damagePlayer(h, raw)
			if name == "replaced" {
				w.damagePlayer(h, 2)
			}
			if name == "late" {
				swarmSteps(w, 37)
			}
			if name == "extended" {
				swarmSteps(w, 26)
			}
			if name == "miss" {
				aim.X = -1
			}
			if name == "partial" {
				w.basicHeal(h, 18)
			}
			if name == "healed" {
				w.basicHeal(h, 20)
			}
			left := h.Resources.HP
			footInput(t, w, h, p.Vec2{}, aim)
			footAction(t, w, h, p.ActionAttack)
			swarmSteps(w, 9)
			got := w.Snapshot().Players[0].Resources.HP
			if float32(math.Abs(float64(got-left-want))) > .001 || got > before {
				t.Fatalf("wound rally: damage %.1f, from %.2f got %.2f want %.2f; w %v", raw, left, got, left+want, h.passive.wound)
			}
			if name == "cooldown" {
				swarmSteps(w, 6)
				w.damagePlayer(h, 20)
				left = h.Resources.HP
				footInput(t, w, h, p.Vec2{}, aim)
				footAction(t, w, h, p.ActionAttack)
				swarmSteps(w, 12)
				checkValue(t, h.Resources.HP, left)
				swarmSteps(w, 64)
				w.damagePlayer(h, 20)
				left = h.Resources.HP
				footInput(t, w, h, p.Vec2{}, aim)
				footAction(t, w, h, p.ActionAttack)
				swarmSteps(w, 13)
				checkValue(t, h.Resources.HP, left+6)
			}
		})
	}
}
