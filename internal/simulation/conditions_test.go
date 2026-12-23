package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestConditionPriorityAndChain(t *testing.T) {
	for _, order := range [][]p.Condition{{p.Fear, p.Stun}, {p.Stun, p.Fear}} {
		w, h := newTestWorld(t, p.Guardian)
		w.Step(config.FixedDelta)
		for _, k := range order {
			w.applyCondition(h, k, 9, 30)
			w.applyCondition(h, k, 4, 30)
		}
		w.applyCondition(h, p.Slow, 7, 60)
		w.applyCondition(h, p.Slow, 8, 15)
		w.applyCondition(h, p.Infection, 2, 200)
		old := w.Snapshot().Players[0].Conditions
		if old[p.Stun] != (p.ConditionTimer{Start: 1, End: 31, Source: 4}) || old[p.Fear].End != 0 || old[p.Slow].End != 61 {
			t.Fatal(order, old)
		}
		for w.Tick < 151 {
			w.Step(config.FixedDelta)
			if w.Tick < 151 && (w.applyCondition(h, p.Fear, 1, 100) || w.applyCondition(h, p.Stun, 3, 200)) {
				t.Fatal("chained", w.Tick)
			}
			if w.Tick >= 31 && w.Tick < 151 && h.conditions[p.ControlImmunity].End != 151 {
				t.Fatal("immunity", w.Tick, h.conditions)
			}
			if w.applyCondition(h, p.Infection, 5, 500) {
				t.Fatal("refreshed infection")
			}
		}
		if h.conditions[p.Infection].End != 201 || old[p.Stun].End != 31 || !w.applyCondition(h, p.Fear, 3, 2) {
			t.Fatal("expiration", h.conditions, old)
		}
		for w.Tick < 201 {
			w.Step(config.FixedDelta)
		}
		if h.conditions[p.Infection].End != 0 || h.conditions[p.ControlImmunity].End != 273 {
			t.Fatal(h.conditions)
		}
	}
}

func TestFearServerInputAndEscape(t *testing.T) {
	w, h := newTestWorld(t, p.Guardian)
	h.Skills[p.SlotQ] = p.Aegis
	h.Position = p.Vec2{}
	w.Enemies[8] = &Enemy{ID: 8, Position: p.Vec2{X: -2}}
	w.Enemies[9] = &Enemy{ID: 9, Position: p.Vec2{X: 2}}
	w.Enemies[10] = &Enemy{ID: 10, Position: p.Vec2{Y: .1}, Dead: true}
	if err := w.attack(h); err != nil {
		t.Fatal(err)
	}
	w.applyCondition(h, p.Fear, 8, 60)
	h.AttackCooldown = 0
	if h.AttackPending || h.swordStep != 0 {
		t.Fatal("pending attack survived")
	}
	res := h.Resources
	for i, kind := range []p.ActionKind{p.ActionAbility, p.ActionAttack, p.ActionDash} {
		if w.ApplyAction(h.ID, p.Action{Kind: kind, Slot: p.SlotQ, Sequence: uint32(i + 1)}) == nil {
			t.Fatal(kind)
		}
	}
	if h.Resources != res || h.AttackPending || h.DashCooldown != 0 || len(h.Cooldowns) != 0 {
		t.Fatal("blocked command had side effects")
	}
	if err := w.ApplyInput(h.ID, p.Input{Sequence: 1, Move: p.Vec2{X: 1}, Aim: p.Vec2{X: 1}}); err != nil {
		t.Fatal(err)
	}
	w.updatePlayers(config.FixedDelta)
	if h.Input.Move != (p.Vec2{}) || h.Position.Distance(w.Enemies[8].Position) <= 2 || h.Position.Distance(w.Enemies[9].Position) <= 2 {
		t.Fatal("between threats", h.Position)
	}
	delete(w.Enemies, 9)
	// Isolate the room perimeter from the decorative sarcophagi.
	w.Dungeon.Props = nil
	room := w.Dungeon.Room(h.RoomID)
	for _, start := range []p.Vec2{{X: room.Bounds.Max.X - config.PlayerRadius - .01}, {Y: room.Bounds.Max.Y - .01}} {
		h.Position = start
		w.Enemies[8].Position = start.Mul(.5)
		for i := 0; i < 30; i++ {
			w.updatePlayers(config.FixedDelta)
			if h.RoomID != room.ID || !w.Dungeon.CanOccupy(h.Position, config.PlayerRadius) {
				t.Fatal("escaped", start, h.Position)
			}
		}
		if start.Distance(h.Position) < 1 {
			t.Fatal("stuck at wall or door", start, h.Position)
		}
	}
	corner := room.Bounds.Min.Add(p.Vec2{X: config.PlayerRadius + .001, Y: config.PlayerRadius + .001})
	h.Position = corner
	w.Enemies[8].Position = corner.Add(p.Vec2{X: 1, Y: 1})
	w.updatePlayers(config.FixedDelta)
	if h.Position != corner {
		t.Fatal("moved toward threat in a corner", h.Position)
	}
	w.cleanse(h)
	if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Sequence: 4}); err != nil {
		t.Fatal(err)
	}
}

func TestConditionsCleanseAndAvatar(t *testing.T) {
	w, h := newTestWorld(t, p.Guardian)
	if err := w.AddPlayer(2, "Ally", p.Cleric); err != nil {
		t.Fatal(err)
	}
	ally := w.Players[2]
	for _, k := range []p.Condition{p.Root, p.Slow, p.Fear, p.Weakness, p.Silence, p.Infection} {
		w.applyCondition(h, k, 9, 300)
	}
	w.applySkill(ally, p.Wave, p.Vec2{}, ally.Position)
	if h.conditions != (p.Conditions{p.Infection: {End: 300, Source: 9}, p.ControlImmunity: {End: 120, Source: 9}}) || h.RootedUntil+h.SlowUntil != 0 {
		t.Fatal(h.conditions)
	}
	if w.applyCondition(h, p.Stun, 4, 10) || !w.applyCondition(h, p.Weakness, 4, 10) {
		t.Fatal("immunity scope")
	}
	w.applySkill(h, p.Avatar, p.Vec2{}, h.Position)
	if h.conditions[p.Weakness].End != 0 || h.conditions[p.Infection].End != 300 {
		t.Fatal(h.conditions)
	}
	w, h = newTestWorld(t, p.Guardian)
	w.applySkill(h, p.Avatar, p.Vec2{}, h.Position)
	for k := p.Condition(0); k < p.ControlImmunity; k++ {
		if w.applyCondition(h, k, 5, 90) {
			t.Fatal("avatar", k)
		}
	}
}

func TestSilenceAndWeakness(t *testing.T) {
	w, h := newTestWorld(t, p.Guardian)
	h.Skills[p.SlotQ] = p.Aegis
	w.applyCondition(h, p.Silence, 2, 60)
	w.applyCondition(h, p.Weakness, 3, 2)
	res := h.Resources
	if w.ApplyAction(h.ID, p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, Sequence: 1}) == nil || res != h.Resources || len(h.Cooldowns) > 0 {
		t.Fatal("silenced cast")
	}
	for i, kind := range []p.ActionKind{p.ActionDash, p.ActionAttack} {
		if err := w.ApplyAction(h.ID, p.Action{Kind: kind, Sequence: uint32(i + 2)}); err != nil {
			t.Fatal(err)
		}
	}
	e := &Enemy{HP: 100}
	w.damageEnemy(e, 20, h.ID)
	if e.HP != 85 {
		t.Fatal(e.HP)
	}
	w.Step(config.FixedDelta)
	w.Step(config.FixedDelta)
	w.damageEnemy(e, 20, h.ID)
	if e.HP != 65 {
		t.Fatal(e.HP)
	}
}

func TestConditionDeathRevivalAndReconnect(t *testing.T) {
	w, h := newTestWorld(t, p.Guardian)
	if err := w.AddPlayer(2, "Ally", p.Cleric); err != nil {
		t.Fatal(err)
	}
	w.applyCondition(h, p.Infection, 8, 300)
	w.applyCondition(h, p.Fear, 9, 5)
	w.RemovePlayer(h.ID)
	for i := 0; i < 15; i++ {
		w.Step(config.FixedDelta)
	}
	if err := w.AddPlayer(3, h.Name, h.Class); err != nil {
		t.Fatal(err)
	}
	h = w.Players[3]
	if h.conditions[p.Infection].End != 300 || h.conditions[p.ControlImmunity].End != 125 {
		t.Fatal(h.conditions)
	}
	w.damagePlayer(h, 1000)
	if !h.Dead || h.conditionSnapshot() != nil || w.applyCondition(h, p.Infection, 4, 100) {
		t.Fatal("death", h.conditions)
	}
	w.discoverFountain(w.Dungeon.Room("fountain"))
	if h.Dead || w.immune(h) || !w.applyCondition(h, p.Stun, 1, 30) {
		t.Fatal("revival")
	}
	next, fresh := newTestWorld(t, p.Guardian)
	if next.Tick != 0 || fresh.conditionSnapshot() != nil {
		t.Fatal("new run")
	}
}

func TestTrainingConditionPauseAndReset(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Hero", p.Guardian); err != nil {
		t.Fatal(err)
	}
	act := func(id p.EntityID, seq uint32, cmd string) {
		t.Helper()
		if err := w.ApplyAction(id, p.Action{Kind: p.ActionTraining, Sequence: seq, Command: cmd, Epoch: 1}); err != nil {
			t.Fatal(err)
		}
	}
	act(1, 1, "conditions")
	before := w.Players[1].conditions
	w.RemovePlayer(1)
	for i := 0; i < 100; i++ {
		w.Step(config.FixedDelta)
	}
	if err = w.AddPlayer(2, "Hero", p.Guardian); err != nil {
		t.Fatal(err)
	}
	if w.Tick != 0 || before != w.Players[2].conditions || before[p.Infection].End != 1350 || before[p.Fear].End != 60 {
		t.Fatal("paused", w.Tick, before)
	}
	act(2, 1, "cleanse")
	act(2, 2, "stun")
	if w.Players[2].conditions[p.Stun].End != 0 || w.Players[2].conditions[p.Infection].End != 1350 {
		t.Fatal("cleanse")
	}
	act(2, 3, "center")
	if w.practice.Epoch != 2 || w.Players[2].conditionSnapshot() != nil {
		t.Fatal("reset")
	}
}
