package simulation

import (
	"math"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func spiritArena(t *testing.T, pair bool) (*World, *Player, *Enemy) {
	t.Helper()
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Ariadne", p.Guardian); err != nil {
		t.Fatal(err)
	}
	r := w.Dungeon.Room("spirits")
	if len(r.Spawns) != 2 || r.Spawns[0].Kind != p.Spirit || r.Spawns[1].Kind != p.Spirit {
		t.Fatal(r.Spawns)
	}
	if !pair {
		r.Spawns = r.Spawns[:1]
	}
	h := w.Players[1]
	h.RoomID, h.Position = r.ID, r.Bounds.Center().Add(p.Vec2{X: 1.5, Y: 3})
	r.Visited = true
	w.startRoom(r)
	e := w.Enemies[w.Snapshot().Enemies[0].ID]
	if e.HP != 45 {
		t.Fatal(e.HP)
	}
	return w, h, e
}

func TestSpiritDoubleScream(t *testing.T) {
	for _, clean := range []bool{false, true} {
		w, h, e := spiritArena(t, true)
		stepTo(w, 1)
		// The AI no longer double-commits a scream against one hero. Two
		// players can still attract different screams which resolve together
		// in overlapping areas. Exercise that simultaneous-impact case.
		for _, sp := range w.Enemies {
			sp.State, sp.PhaseTick, sp.ImpactTick = "scream", w.Tick, w.Tick+config.SpiritScreamWindup
			sp.Velocity = p.Vec2{}
			sp.StunCooldown = 9
		}
		end := e.ImpactTick
		stepTo(w, end-1)
		if w.incapacitated(h) {
			t.Fatal("fear during warning")
		}
		stepTo(w, end)
		fear := h.conditions[p.Fear]
		if fear.Source != e.ID || fear.Start != end || fear.End != end+54 {
			t.Fatal(fear)
		}
		if w.attack(h) == nil {
			t.Fatal("attack in fear")
		}
		start := h.Position
		stepTo(w, end+1)
		for _, sp := range w.Enemies {
			if h.Position.Distance(sp.Position) <= start.Distance(sp.Position) {
				t.Fatal("approached one of two spirits")
			}
		}
		if clean {
			if !w.cleanse(h) {
				t.Fatal("cleanse failed")
			}
		} else {
			stepTo(w, fear.End-1)
			if !w.incapacitated(h) {
				t.Fatal("early release")
			}
			stepTo(w, fear.End)
		}
		if w.incapacitated(h) || h.conditions[p.ControlImmunity].End != w.Tick+120 {
			t.Fatal(h.conditions)
		}
		e.State, e.ImpactTick, e.Position = "scream", w.Tick, h.Position
		w.resolveSpirits()
		if w.incapacitated(h) {
			t.Fatal("chained fear")
		}
		dir := w.Dungeon.Room(h.RoomID).Bounds.Center().Sub(h.Position).Normalize()
		start = h.Position
		if err := w.ApplyInput(h.ID, p.Input{Move: dir, Aim: dir, Sequence: 1}); err != nil {
			t.Fatal(err)
		}
		w.Step(config.FixedDelta)
		if h.Position.Sub(start).Dot(dir) <= 0 || w.attack(h) != nil {
			t.Fatal("control did not return", h.Position)
		}
	}
}

func TestSpiritFearAtDoorAndWall(t *testing.T) {
	for _, sign := range []float32{-1, 1} {
		w, h, e := spiritArena(t, false)
		r := w.Dungeon.Room(h.RoomID)
		w.Dungeon.SetRoomDoors(r, false)
		h.Position.X = r.Bounds.Center().X + sign*(9-config.PlayerRadius-.01)
		h.Position.Y = r.Bounds.Center().Y
		e.Position = h.Position.Sub(p.Vec2{X: sign * 2})
		start := h.Position
		stepTo(w, 1+config.SpiritScreamWindup)
		if !w.incapacitated(h) {
			t.Fatal("no fear")
		}
		for range config.SpiritFearTicks {
			w.Step(config.FixedDelta)
			if sign*(h.Position.X-r.Bounds.Center().X) > 9-config.PlayerRadius {
				t.Fatal("entered doorway", h.Position)
			}
			if h.RoomID != r.ID || !w.Dungeon.CanOccupy(h.Position, config.PlayerRadius) {
				t.Fatal("escaped", h.Position)
			}
		}
		if h.Position.Distance(start) < 1 {
			t.Fatal("stuck", sign)
		}
	}
}

func TestSpiritAvoidScream(t *testing.T) {
	for _, mode := range []string{"avatar", "range", "interrupt", "kill"} {
		w, h, e := spiritArena(t, false)
		stepTo(w, config.SpiritScreamWindup)
		switch mode {
		case "avatar":
			h.AvatarUntil = w.Time + 2
		case "range":
			h.Position = e.Position.Add(p.Vec2{Y: 6})
		case "interrupt":
			e.interrupt(w.Tick)
		case "kill":
			w.spawnProjectile(p.Arrow, h.ID, false, e.Position, p.Vec2{X: 1}, 1, 99, .1, 1)
		}
		w.Step(config.FixedDelta)
		if w.incapacitated(h) || mode == "kill" && !e.Dead {
			t.Fatal(mode)
		}
	}
}

func TestSpiritVeilAndSafeExit(t *testing.T) {
	w, h, e := spiritArena(t, false)
	r := w.Dungeon.Room(h.RoomID)
	w.Dungeon.SetRoomDoors(r, false)
	e.Position.X = r.Bounds.Min.X + .55
	h.Position = e.Position.Add(p.Vec2{Y: -1})
	e.DodgeCooldown = 0
	stepTo(w, 1)
	if e.State != "veil" || e.targetable() {
		t.Fatal(e.State)
	}
	e.StrikeDirection = p.Vec2{X: -1}
	exit := e.PhaseTick + config.SpiritVeilTicks
	for w.Tick < exit-1 {
		w.damageEnemy(e, 100, h.ID)
		shot := &Projectile{Position: e.Position, Radius: .2}
		if w.firstContact(shot, e.Position) != nil || e.HP != 45 || e.ImpactTick != 0 || len(w.Projectiles) > 0 || w.incapacitated(h) {
			t.Fatal("interaction in veil")
		}
		w.Step(config.FixedDelta)
		if !r.Bounds.Contains(e.Position) || !w.Dungeon.CanOccupy(e.Position, e.Radius) {
			t.Fatal(e.Position)
		}
	}
	h.Position = e.Position
	w.Step(config.FixedDelta)
	if !e.targetable() || e.Position.Distance(h.Position) < config.PlayerRadius+e.Radius || !w.Dungeon.CanOccupy(e.Position, e.Radius) || w.Dungeon.FindRoom(e.Position) != r.ID {
		t.Fatal("unsafe exit", e.Position)
	}
	w.damageEnemy(e, 10, h.ID)
	if e.HP != 35 {
		t.Fatal("immunity lingered")
	}
}

func TestSpiritOrbDriftAndTurnLimit(t *testing.T) {
	w, h, e := spiritArena(t, false)
	h.Position = e.Position.Add(p.Vec2{Y: 7})
	stepTo(w, 1)
	if e.State != "cast_orb" {
		t.Fatal(e.State)
	}
	stepTo(w, e.ImpactTick)
	if len(w.Projectiles) != 1 {
		t.Fatal("orb missing")
	}
	for _, orb := range w.Projectiles {
		if orb.Kind != p.SpiritOrb || !orb.Hostile || orb.OwnerID != e.ID {
			t.Fatal(orb)
		}
		h.Position = e.Position.Add(p.Vec2{X: 7})
		start := e.Position
		stepTo(w, w.Tick+20)
		angle := math.Atan2(float64(orb.Velocity.X), float64(orb.Velocity.Y)) * 180 / math.Pi
		if math.Abs(angle-80) > .01 || math.Abs(float64(orb.Velocity.Length())-4.2) > .001 || e.Position.Y == start.Y {
			t.Fatal(angle, orb.Velocity, e.Position)
		}
		if orb.guidedTarget != h {
			t.Fatal("orb lost its target in open space")
		}
		h.Position = orb.Position.Add(orb.Velocity.Mul(.12))
		hp := h.Resources.HP
		w.Step(config.FixedDelta)
		if h.Resources.HP >= hp || len(w.Projectiles) != 0 {
			t.Fatal("orb missed")
		}
	}
}

func TestSpiritOrbLosesLock(t *testing.T) {
	for _, reason := range []string{"dead", "gone", "wall"} {
		w, h, e := spiritArena(t, false)
		orb := &Projectile{Position: e.Position, Velocity: p.Vec2{X: 4.2}, guidedTarget: h}
		start := h.Position
		switch reason {
		case "dead":
			h.Dead = true
		case "gone":
			delete(w.Players, h.ID)
		case "wall":
			h.Position = e.Position.Add(p.Vec2{X: 18, Y: 7})
		}
		w.guideSpiritOrb(orb)
		h.Position, h.Dead, w.Players[h.ID] = start, false, h
		w.guideSpiritOrb(orb)
		if orb.guidedTarget != nil || orb.Velocity != (p.Vec2{X: 4.2}) {
			t.Fatal("orb reacquired target", reason)
		}
	}
}

func TestSpiritSimultaneousExit(t *testing.T) {
	w, h, first := spiritArena(t, true)
	room := w.Dungeon.Room(h.RoomID)
	at := room.Bounds.Center()
	for _, e := range w.Enemies {
		e.Position, e.State, e.DodgeCooldown = at, "veil", 5
	}
	w.Tick = config.SpiritVeilTicks - 1
	w.Step(config.FixedDelta)
	if first.Position != at {
		t.Fatal("lower ID lost its position")
	}
	for _, e := range w.Enemies {
		if !e.targetable() || !room.Bounds.Contains(e.Position) || !w.Dungeon.CanOccupy(e.Position, e.Radius) || e != first && e.Position.Distance(at) < e.Radius+first.Radius {
			t.Fatal("overlapping or invalid exit", e.ID, e.Position)
		}
	}
}

func TestSpiritTrainingCleanseAndRetry(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("")
	if err = w.AddPlayer(1, "Ariadne", p.Guardian); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	h.Position = w.Dungeon.Room("spirits").Bounds.Center().Add(p.Vec2{X: 1.5, Y: 3})
	stepTo(w, 1+config.SpiritScreamWindup)
	if !w.incapacitated(h) {
		t.Fatal("missing fear")
	}
	action := func(cmd string) {
		t.Helper()
		if err := w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Command: cmd, Epoch: w.practice.Epoch, Sequence: h.LastActionSequence + 1}); err != nil {
			t.Fatal(err)
		}
	}
	action("cleanse")
	if w.incapacitated(h) || !w.immune(h) {
		t.Fatal("cleanse failed")
	}
	action("repeat")
	w.Step(config.FixedDelta)
	if h = w.Players[1]; len(w.Enemies) != 2 || h.RoomID != "spirits" || w.immune(h) || w.incapacitated(h) {
		t.Fatal("retry retained effects or lost spirits")
	}
}

func TestSpiritTouchAndCold(t *testing.T) {
	w, h, e := spiritArena(t, false)
	h.Position = e.Position.Add(p.Vec2{X: 1})
	e.StunCooldown = 5
	stepTo(w, 1)
	if e.State != "touch" {
		t.Fatal(e.State)
	}
	hp := h.Resources.HP
	stepTo(w, e.ImpactTick)
	if h.Resources.HP >= hp || h.conditions[p.Slow].End != w.Tick+60 {
		t.Fatal("touch", h.conditions)
	}
	var previous uint64 = 61
	for _, d := range []float32{1, 3, 6} {
		w, h, e = spiritArena(t, false)
		h.Position = e.Position.Add(p.Vec2{X: d})
		w.damageEnemy(e, 100, h.ID)
		stepTo(w, 1)
		if w.Dungeon.Room(e.RoomID).State != dungeon.RoomCleared || h.conditions.Active(p.Slow, w.Tick) {
			t.Fatal("premature cold or delayed clear")
		}
		stepTo(w, config.SpiritColdTicks+1)
		slow := h.conditions[p.Slow]
		if d == 6 {
			if slow.End != 0 {
				t.Fatal("out of range", slow)
			}
		} else if slow.Source != e.ID || slow.End-slow.Start >= previous || slow.Start == 0 {
			t.Fatal("cold did not decay", d, slow)
		}
		previous = slow.End - slow.Start
	}
}
