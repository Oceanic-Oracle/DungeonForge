package simulation

import (
	c "dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

type practiceTest struct {
	*World
	t *testing.T
}

func newPracticeTest(t *testing.T, class p.ClassID) practiceTest {
	w := layoutWorld(t, p.TrainingSeed, d.TrainingLayout(p.TrainingSeed))
	w.EnableTraining("")
	if err := w.AddPlayer(1, "Hero", class); err != nil {
		t.Fatal(err)
	}
	return practiceTest{w, t}
}
func (w practiceTest) send(a p.Action, valid bool) {
	w.t.Helper()
	if a.Kind == "" {
		a.Kind = p.ActionTraining
	}
	if a.Sequence == 0 {
		a.Sequence = w.Players[1].LastActionSequence + 1
	}
	if a.Epoch == 0 {
		a.Epoch = w.practice.Epoch
	}
	if err := w.ApplyAction(1, a); (err == nil) != valid {
		w.t.Fatal(a, err)
	}
}
func (w practiceTest) enter(id p.RoomID) *Player {
	h := w.Players[1]
	h.Position = w.Dungeon.Room(id).Bounds.Center()
	w.Step(c.FixedDelta)
	return h
}
func manual(id p.PassiveID, n int) p.Action {
	return p.Action{Command: "passive", Passive: p.Passive{ID: id, Level: n}}
}

func TestTrainingPassiveCommands(t *testing.T) {
	w := newPracticeTest(t, p.Guardian)
	for class, ids := range c.Passives {
		w.send(p.Action{Command: "class", Class: class}, true)
		h := w.Players[1]
		if h.awakening.Current.ID != "" {
			t.Fatal("class reset")
		}
		resources := h.Resources
		for _, id := range ids {
			for _, level := range []int{3, 1, 2} {
				h.passive = passiveCombat{hits: 2, until: 20}
				a := manual(id, level)
				w.send(a, true)
				if s := w.Snapshot().Players[0]; s.Awakening == nil || s.Awakening.Current != a.Passive || s.Resources != resources || h.passive != (passiveCombat{}) {
					t.Fatal(a)
				}
			}
		}
		w.send(p.Action{Command: "restore"}, true)
		if h.awakening.Current.Level != 2 {
			t.Fatal("restore")
		}
		w.send(p.Action{Command: "unpassive"}, true)
		if w.Snapshot().Players[0].Awakening != nil {
			t.Fatal("remove")
		}
		w.send(manual(ids[0], 1), true)
	}
	w.send(p.Action{Command: "class", Class: p.Guardian}, true)
	h := w.Players[1]
	a := manual(c.Counter, 2)
	w.send(a, true)
	for _, bad := range []p.Action{manual(c.Roll, 1), manual(c.Counter, 0), manual(c.Counter, 4), manual("", 1), {Command: "unpassive", Passive: a.Passive}, {Command: "unpassive", Epoch: 1}, {Command: "unpassive", Sequence: h.LastActionSequence}} {
		w.send(bad, false)
	}
	h.Offer.Token = 1
	w.send(manual(c.Rush, 1), false)
	h.Offer.Token = 0
	h.Dead = true
	w.send(manual(c.Rush, 1), false)
	h.Dead = false
	if h.awakening.Current != a.Passive {
		t.Fatal("partial mutation")
	}
	w.send(p.Action{Command: "reset"}, true)
	if w.Players[1].awakening.Current.ID != "" {
		t.Fatal("reset")
	}
	g, err := d.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	maze := layoutWorld(t, 15, g.Layout)
	if err = maze.AddPlayer(1, "Hero", p.Guardian); err != nil {
		t.Fatal(err)
	}
	a.Kind = p.ActionTraining
	a.Sequence = 1
	if maze.ApplyAction(1, a) == nil {
		t.Fatal("maze")
	}
}

func TestTrainingAltarWalk(t *testing.T) {
	w := newPracticeTest(t, p.Ranger)
	var stale p.Action
	for turn, level := range []int{1, 2, 3, 3, 3} {
		h := w.Players[1]
		if turn == 4 {
			w.send(manual(c.Roll, 2), true)
		}
		walk := func(id p.RoomID) { mazeCross(t, w.World, h, w.Dungeon.Room(id)) }
		walk("spring1")
		walk("spring2")
		checkpoint := w.Checkpoint
		h.Resources.HP = 10
		walk("altar")
		if w.Checkpoint != checkpoint || h.Resources.HP != 10 {
			t.Fatal("altar side effect")
		}
		w.send(manual(c.Roll, 1), false)
		a := *w.awakeningFor(h)
		walk("spring2")
		walk("altar")
		if *w.awakeningFor(h) != a {
			t.Fatal("reroll")
		}
		if turn > 0 {
			stale.Epoch = w.practice.Epoch
			w.send(stale, false)
		}
		seen := map[p.PassiveID]bool{}
		for i, v := range a.Options {
			want := level
			if (level == 2 || level == 3 && turn != 3) && i > 0 {
				want--
			}
			if seen[v.ID] || v.Level != want || (v.ID == a.Current.ID) != (turn != 0 && turn != 3 && i == 0) {
				t.Fatal(turn, a)
			}
			seen[v.ID] = true
		}
		choice := a.Offer
		choice.ID = a.Options[0].ID
		stale = p.Action{Kind: p.ActionAwaken, Awakening: choice}
		w.send(stale, true)
		w.send(stale, false)
		walk("spring2")
		walk("altar")
		if w.awakeningFor(h).Offer.Room != "" || h.awakening.Used != ([3]p.RoomID{}) {
			t.Fatal("duplicate")
		}
		w.send(p.Action{Command: "center"}, true)
		if w.Players[1].awakening.Current != a.Options[0] {
			t.Fatal("center")
		}
	}
}

func TestTrainingPassiveCombat(t *testing.T) {
	for _, room := range []p.RoomID{"warrior", "king"} {
		w := newPracticeTest(t, p.Guardian)
		a := manual(c.Counter, 2)
		w.send(a, true)
		h := w.enter(room)
		w.send(manual(c.Rush, 1), false)
		if !w.inCombat() {
			t.Fatal(room)
		}
		for _, e := range w.Enemies {
			w.enemyHit(e.ID, h, 5)
			checkValue(t, w.swingBonus(h, 1), .4)
			w.enemyHit(e.ID, h, 5)
			break
		}
		w.send(p.Action{Command: "repeat"}, true)
		h = w.Players[1]
		if h.passive != (passiveCombat{}) || h.awakening.Current != a.Passive {
			t.Fatal("retry")
		}
		w.Step(c.FixedDelta)
		w.damagePlayer(h, 9999)
		w.Step(c.FixedDelta)
		if !h.Dead {
			t.Fatal("death")
		}
		w.send(p.Action{Command: "center"}, true)
		if h = w.Players[1]; h.Dead || h.awakening.Current != a.Passive || h.passive != (passiveCombat{}) {
			t.Fatal("return")
		}
	}
}

func TestTrainingPassiveYard(t *testing.T) {
	w := newPracticeTest(t, p.Ranger)
	for _, id := range []p.PassiveID{"", c.FarAim, c.Rhythm} {
		if id != "" {
			w.send(manual(id, 3), true)
		}
		h := w.enter("yard")
		h.Aim = p.Vec2{X: -1}
		h.Resources.Mana = 0
		for _, e := range w.Enemies {
			if e.Position.X >= 0 {
				continue
			}
			shoot := func() { w.releaseShot(h, 20); w.updateProjectiles(.5) }
			shoot()
			damage := float32(20)
			if id == c.FarAim {
				damage = 24
			}
			checkValue(t, e.MaxHP-e.HP, damage)
			if id == c.Rhythm {
				shoot()
				checkValue(t, h.Resources.Mana, 0)
				shoot()
				checkValue(t, h.Resources.Mana, 8)
				shoot()
			}
		}
		for k := range w.practice.allies {
			if w.Players[k].awakening.Current.ID != "" {
				t.Fatal("copied passive")
			}
		}
		w.enter("hub")
		if h.passive != (passiveCombat{}) || w.combatClears != 0 || w.inCombat() || len(w.chests) != 0 {
			t.Fatal("yard cleanup")
		}
	}
	w.send(p.Action{Command: "class", Class: p.Cleric}, true)
	w.send(p.Action{Command: "bind", Slot: p.SlotQ, Upgrade: p.Upgrade{Ability: p.Heal}}, true)
	w.send(manual(c.Blessing, 2), true)
	h := w.enter("yard")
	if err := w.useAbility(h, p.SlotQ); err != nil {
		t.Fatal(err)
	}
	if h.passive.until <= w.Time {
		t.Fatal("no blessing")
	}
	w.enter("hub")
	if h.passive.until != 0 {
		t.Fatal("buff leaked")
	}
}
