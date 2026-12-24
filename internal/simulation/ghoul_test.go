package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func ghoulArena(t *testing.T, classes ...p.ClassID) (*World, *dungeon.Room, *Enemy) {
	t.Helper()
	l := dungeon.TrainingLayout(15)
	w, err := NewWorldWithLayout(15, l)
	if err != nil {
		t.Fatal(err)
	}
	r := w.Dungeon.Room("ghoul")
	r.Spawns = r.Spawns[:1]
	for i, c := range classes {
		id := p.EntityID(i + 1)
		if err := w.AddPlayer(id, string(c), c); err != nil {
			t.Fatal(err)
		}
		h := w.Players[id]
		h.Position = r.Bounds.Center().Add(p.Vec2{X: float32(i) * 2, Y: 4})
		h.RoomID = r.ID
	}
	r.Visited = true
	w.startRoom(r)
	for _, e := range w.Enemies {
		return w, r, e
	}
	t.Fatal("missing ghoul")
	return nil, nil, nil
}

func stepTo(w *World, tick uint64) {
	for w.Tick < tick {
		w.Step(config.FixedDelta)
	}
}

func TestGhoulBiteClawsAndDodge(t *testing.T) {
	w, _, e := ghoulArena(t, p.Guardian, p.Ranger)
	h := w.Players[2]
	h.Resources.HP = h.Resources.MaxHP * .6
	stepTo(w, 1)
	if e.HP != 55 || e.TargetID != h.ID || e.State != "bite_ready" || e.SwarmPoint != h.Position {
		t.Fatal(e)
	}
	pos := e.Position
	stepTo(w, 1+config.GhoulWindup)
	if e.Position != pos || h.conditions[p.Infection].End != 0 {
		t.Fatal("early bite")
	}
	stepTo(w, e.ImpactTick)
	clock := h.conditions[p.Infection]
	if clock.Start != w.Tick || clock.End != w.Tick+45*p.TickRate || clock.Source != e.ID {
		t.Fatal(clock)
	}
	hp := h.Resources.HP
	stepTo(w, w.Tick+58)
	if h.Resources.HP != hp-2*e.Damage || h.conditions[p.Infection] != clock {
		t.Fatal("two strikes", hp, h.Resources.HP, e.State)
	}
	e.LungeReadyAt = 0
	stepTo(w, w.Tick+60)
	if h.conditions[p.Infection] != clock {
		t.Fatal("bite extended clock")
	}
	w, _, e = ghoulArena(t, p.Cleric)
	h = w.Players[1]
	stepTo(w, 1)
	point := e.SwarmPoint
	h.Position.X += 3
	stepTo(w, e.ImpactTick)
	if h.Resources.HP != h.Resources.MaxHP || h.conditions[p.Infection].End != 0 || e.SwarmPoint != point {
		t.Fatal("tracked dodge")
	}
}

func TestGhoulLeadsRunAndLocksBeforeTakeoff(t *testing.T) {
	for _, tc := range []struct {
		name        string
		early, late p.Vec2
		hit         bool
	}{
		{"strafe", p.Vec2{X: 1}, p.Vec2{X: 1}, true},
		{"retreat", p.Vec2{Y: 1}, p.Vec2{Y: 1}, true},
		{"reverse", p.Vec2{X: 1}, p.Vec2{X: -1}, false},
		{"sidestep after lock", p.Vec2{}, p.Vec2{X: 1}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, hall, e := ghoulArena(t, p.Guardian)
			h := w.Players[1]
			// Start close enough that a straight retreat stays within leap range.
			h.Position = e.Position.Add(p.Vec2{Y: 2.7})
			var mark p.Vec2
			const lock = 1 + config.GhoulTrackTicks
			const hit = 1 + config.GhoulWindup + config.GhoulFlight
			for i := 1; i <= hit; i++ {
				dir := tc.early
				if i > lock {
					dir = tc.late
				}
				if err := w.ApplyInput(1, p.Input{Sequence: uint32(i), Move: dir}); err != nil {
					t.Fatal(err)
				}
				w.Step(config.FixedDelta)
				if i == lock {
					mark = e.SwarmPoint
					if tc.early != (p.Vec2{}) && mark.Sub(h.Position).Dot(tc.early) < 1 {
						t.Fatal("missing lead", mark, h.Position)
					}
				}
				if i > lock && mark != e.SwarmPoint {
					t.Fatal("mark moved after lock")
				}
				if i < hit && h.conditions.Active(p.Infection, w.Tick) {
					t.Fatal("early bite")
				}
				if !hall.Bounds.Contains(e.Position) || !w.Dungeon.CanOccupy(e.Position, e.Radius) {
					t.Fatal("unsafe leap")
				}
			}
			if e.State != "land" || h.conditions.Active(p.Infection, w.Tick) != tc.hit || (h.Resources.HP < h.Resources.MaxHP) != tc.hit {
				t.Fatal("bite", e.State, mark, h.Position, e.Position)
			}
		})
	}
}

func TestGhoulClawsKeepCommittedDirection(t *testing.T) {
	for _, tc := range []struct {
		name         string
		move         p.Vec2
		beforeSecond bool
		hits         float32
	}{
		{"stand", p.Vec2{Y: 1.55}, false, 2},
		{"sidestep", p.Vec2{X: 1, Y: .32}, false, 0},
		{"backstep", p.Vec2{Y: 1.7}, false, 0},
		{"dodge second", p.Vec2{X: -1, Y: .32}, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, _, e := ghoulArena(t, p.Guardian)
			e.LungeReadyAt = 10
			h := w.Players[1]
			h.Position = e.Position.Add(p.Vec2{Y: 1.25})
			hp := h.Resources.HP
			stepTo(w, 1)
			if e.State != "claw" {
				t.Fatal(e.State)
			}
			stepTo(w, e.ImpactTick-1)
			if hp != h.Resources.HP {
				t.Fatal("damage before contact")
			}
			if !tc.beforeSecond {
				h.Position = e.Position.Add(tc.move)
			}
			stepTo(w, e.ImpactTick)
			if e.State != "claw_return" || e.PhaseTick != w.Tick {
				t.Fatal(e.State)
			}
			if tc.beforeSecond {
				h.Position = e.Position.Add(tc.move)
			}
			stepTo(w, e.ImpactTick)
			if e.State != "rake_end" || hp-h.Resources.HP != tc.hits*e.Damage || h.conditions.Active(p.Infection, w.Tick) {
				t.Fatal(e.State, h.Resources.HP)
			}
		})
	}
}

func TestGhoulDevour(t *testing.T) {
	w, r, e := ghoulArena(t, p.Guardian)
	corpse := w.spawnEnemy(r, dungeon.Spawn{Kind: p.BoneRat, Position: e.Position.Add(p.Vec2{X: 1})})
	w.damageEnemy(corpse, 100, 1)
	visible := func() bool {
		for _, state := range w.Snapshot().Enemies {
			if state.ID == corpse.ID && state.Dead && state.Position == corpse.Position {
				return true
			}
		}
		return false
	}
	e.HP = 25
	stepTo(w, 1)
	if e.State != "devour" || !visible() || e.HealTargetID != corpse.ID || e.Aim != corpse.Position {
		t.Fatal(e.State)
	}
	stepTo(w, e.ImpactTick-1)
	w.damageEnemy(e, 1, 1)
	stepTo(w, w.Tick+1)
	if e.HP != 24 || corpse.consumed || e.HealTargetID != 0 || !visible() {
		t.Fatal("interrupted meal")
	}
	e.HealCooldown = 0
	stepTo(w, e.SwarmReadyTick)
	if e.State != "devour" {
		t.Fatal(e.State)
	}
	stepTo(w, e.ImpactTick)
	if e.HP != 48 || !corpse.consumed || w.ghoulFood(e) != nil || visible() {
		t.Fatal("meal", e.HP)
	}
}

func TestGhoulOnlyEatsVisibleEnemyRemains(t *testing.T) {
	w, room, g := ghoulArena(t, p.Guardian)
	for _, kind := range []p.EnemyKind{p.Spirit, p.ExplodingSkull, p.Zombie, p.Ghoul} {
		c := w.spawnEnemy(room, dungeon.Spawn{Kind: kind, Position: g.Position.Add(p.Vec2{X: 1})})
		w.damageEnemy(c, 100, 1)
		if !c.Dead || (w.ghoulFood(g) == c) != (kind == p.Ghoul) {
			t.Fatal("unexpected devour target", kind)
		}
	}
}

func TestInfectionSoloAndSimultaneousWipe(t *testing.T) {
	for _, classes := range [][]p.ClassID{{p.Guardian}, {p.Cleric, p.Ranger}} {
		w, r, e := ghoulArena(t, classes...)
		const deadline = 1 + config.GhoulWindup + config.GhoulFlight
		for _, h := range w.Players {
			w.applyCondition(h, p.Infection, e.ID, deadline)
		}
		stepTo(w, 1)
		// A committed bite exactly at End must not grant an extra 45 seconds.
		if e.ImpactTick != deadline {
			t.Fatal(e.ImpactTick)
		}
		stepTo(w, deadline+3)
		if !w.Defeat || w.Victory || len(w.Enemies) != 1+len(classes) || r.State != dungeon.RoomActive {
			t.Fatal(w.Defeat, len(w.Enemies))
		}
		for _, h := range w.Players {
			if !h.Dead || h.Resources.HP != 0 || !w.hasZombie(h) || h.conditions[p.Infection].End != 0 {
				t.Fatal(h)
			}
		}
		defeats := 0
		for _, ev := range w.DrainEvents() {
			if ev.Kind == p.EventDefeat {
				defeats++
			}
		}
		if defeats != 1 {
			t.Fatal(defeats)
		}
	}
}

func TestInfectionClearWinsAtDeadline(t *testing.T) {
	w, r, e := ghoulArena(t, p.Guardian, p.Ranger)
	h, offline := w.Players[1], w.Players[2]
	w.applyCondition(h, p.Infection, e.ID, 1)
	w.applyCondition(offline, p.Infection, e.ID, 100)
	w.RemovePlayer(2)
	w.Projectiles[1010] = &Projectile{ID: 1010, OwnerID: 1, Position: e.Position, Velocity: p.Vec2{X: 1}, Radius: .2, Life: 1, Damage: 120}
	stepTo(w, 4)
	if !e.Dead || r.State != dungeon.RoomCleared || h.Dead || offline.Dead || h.conditions[p.Infection].End+offline.conditions[p.Infection].End != 0 || len(w.Enemies) != 1 {
		t.Fatal("clear lost tie")
	}
}

func TestZombieReconnectRewardAndFountain(t *testing.T) {
	w, r, e := ghoulArena(t, p.Guardian, p.Ranger, p.Cleric)
	h, other := w.Players[2], w.Players[3]
	w.Players[1].Resources.MaxOrdinary = 6
	w.Players[1].Resources.Ordinary = 0
	w.applyCondition(h, p.Infection, e.ID, 2)
	w.applyCondition(other, p.Infection, e.ID, 5)
	w.RemovePlayer(h.ID)
	stepTo(w, 3)
	if !h.Dead || other.Dead || !w.hasZombie(h) || other.conditions[p.Infection].End != 5 {
		t.Fatal("parallel timers")
	}
	if err := w.AddPlayer(8, h.Name, h.Class); err != nil {
		t.Fatal(err)
	}
	if w.ApplyAction(8, p.Action{Kind: p.ActionAttack, Sequence: 1}) == nil {
		t.Fatal("attacked while transformed")
	}
	w.discoverFountain(w.Dungeon.Room("spring1"))
	if !h.Dead {
		t.Fatal("early revive")
	}
	w.damageEnemy(e, 100, 1)
	stepTo(w, 6)
	if !other.Dead || w.Defeat || !w.hasZombie(other) || r.State != dungeon.RoomActive {
		t.Fatal("second timer")
	}
	var zombies int
	for _, state := range w.Snapshot().Enemies {
		if state.Kind != p.Zombie {
			continue
		}
		former := w.Players[state.FormerID]
		if former == nil || state.FormerName != former.Name || state.FormerClass != former.Class {
			t.Fatal(state)
		}
		zombies++
	}
	stepTo(w, 90)
	if zombies != 2 || w.Players[1].Resources.HP == w.Players[1].Resources.MaxHP {
		t.Fatal("zombies did not attack")
	}
	for _, z := range w.Enemies {
		w.damageEnemy(z, 200, 1)
	}
	stepTo(w, 95)
	if r.State != dungeon.RoomCleared || !h.Dead || !other.Dead || w.Players[1].Resources.Ordinary != 2 {
		t.Fatal("reward or early revival")
	}
	clears := 0
	for _, ev := range w.DrainEvents() {
		if ev.Kind == p.EventCombatEnd {
			clears++
		}
	}
	if clears != 1 {
		t.Fatal("clear count", clears)
	}
	w.discoverFountain(w.Dungeon.Room("spring2"))
	for _, hero := range []*Player{h, other} {
		if hero.Dead || hero.Resources.HP != hero.Resources.MaxHP*.3 {
			t.Fatal("revive", hero)
		}
	}
}

func TestInfectionWavePauseIsNotClear(t *testing.T) {
	w, r, e := ghoulArena(t, p.Guardian)
	r.Waves = w.Dungeon.Room("horde").Waves
	w.wave = p.WaveState{RoomID: r.ID, Number: 1, Total: len(r.Waves), Phase: p.WaveActive, NextTick: 500}
	w.applyCondition(w.Players[1], p.Infection, e.ID, 2)
	w.damageEnemy(e, 100, 1)
	stepTo(w, 2)
	if w.wave.Phase != p.WavePause || !w.Defeat || !w.hasZombie(w.Players[1]) {
		t.Fatal(w.wave)
	}
}

func TestZombieLastEnemySingleChest(t *testing.T) {
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 15, g.Layout)
	for i, c := range []p.ClassID{p.Cleric, p.Ranger} {
		if err := w.AddPlayer(p.EntityID(i+1), string(c), c); err != nil {
			t.Fatal(err)
		}
	}
	r := w.Dungeon.Room("m01")
	w.Players[1].Position = r.Bounds.Center()
	stepTo(w, 1)
	w.applyCondition(w.Players[2], p.Infection, 0, 1)
	stepTo(w, 2)
	var z *Enemy
	for _, e := range w.Enemies {
		if e.Kind == p.Zombie {
			z = e
			continue
		}
		w.damageEnemy(e, 1000, 1)
	}
	stepTo(w, 4)
	if z == nil || w.combatClears != 0 || len(w.chests) != 0 || r.State != dungeon.RoomActive {
		t.Fatal("premature clear")
	}
	w.damageEnemy(z, 1000, 1)
	w.damageEnemy(z, 1000, 1)
	stepTo(w, 8)
	if w.combatClears != 1 || len(w.chests) != 1 || len(w.Players[1].pending) != 1 || len(w.Players[2].pending) != 1 {
		t.Fatal("duplicate or lost chest")
	}
}

func TestGhoulTrainingRetry(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err := w.AddPlayer(1, "Hero", p.Guardian); err != nil {
		t.Fatal(err)
	}
	act := func(cmd string) error {
		return w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Command: cmd, Sequence: w.Players[1].LastActionSequence + 1, Epoch: w.practice.Epoch})
	}
	if act("infect_ally") == nil || act("immortal") != nil {
		t.Fatal("hub")
	}
	w.Players[1].Position = w.Dungeon.Room("ghoul").Bounds.Center().Add(p.Vec2{Y: 5})
	for attempt := 0; attempt < 3; attempt++ {
		w.Step(config.FixedDelta)
		if !w.inCombat() || len(w.Players) != 1 {
			t.Fatal("retry", attempt)
		}
		if attempt == 2 {
			stepTo(w, w.Tick+48*p.TickRate)
			if !w.Defeat || !w.hasZombie(w.Players[1]) {
				t.Fatal("immortality blocked solo transformation")
			}
			break
		}
		if act("infect_ally") != nil || act("infect_ally") == nil || len(w.Players) != 2 {
			t.Fatal("ally")
		}
		ally := w.sortedPlayers()[1]
		if attempt == 0 {
			for _, e := range w.Enemies {
				w.damageEnemy(e, 500, 1)
			}
		}
		stepTo(w, w.Tick+8*p.TickRate)
		if ally.Dead != (attempt == 1) || w.hasZombie(ally) != ally.Dead || ally.conditions[p.Infection].End != 0 {
			t.Fatal(attempt, ally)
		}
		if err := act("repeat"); err != nil {
			t.Fatal(err)
		}
	}
	if act("repeat") != nil || w.Defeat || w.Players[1].Dead {
		t.Fatal("solo retry")
	}
}
