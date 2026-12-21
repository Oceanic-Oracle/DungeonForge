package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestBasicIndependentCountersAndReconnect(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	p.Position = protocol.Vec2{}
	p.Aim = protocol.Vec2{X: 1}
	dummyTarget(w, 40, 1, 0)
	basicStrike(t, w, p)
	giveBasic(p, "Rare")
	basicStrike(t, w, p)
	giveBasic(p, "Epic", "Legendary")
	basicStrike(t, w, p)
	want := protocol.BasicProgress{Rare: 2, Epic: 1, Legendary: 1}
	if p.BasicProgress != want {
		t.Fatal(p.BasicProgress)
	}
	w.RemovePlayer(p.ID)
	if err := w.AddPlayer(9, p.Name, p.Class); err != nil {
		t.Fatal(err)
	}
	if got := w.Snapshot().Players[0].BasicProgress; got != want {
		t.Fatal(got)
	}
	basicStrike(t, w, w.Players[9])
	if p.BasicProgress != (protocol.BasicProgress{Epic: 2, Legendary: 2}) {
		t.Fatal(p.BasicProgress)
	}
	_, fresh := newTestWorld(t, p.Class)
	if fresh.BasicProgress != (protocol.BasicProgress{}) || len(fresh.Upgrades) > 0 {
		t.Fatal("carry over")
	}
	p.Resources.HP = p.Resources.MaxHP - 1
	p.BasicProgress.Epic = 4
	basicStrike(t, w, p)
	checkValue(t, p.Resources.HP, p.Resources.MaxHP)
}

func TestBasicPierceAcrossTicksAndCopies(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Position = protocol.Vec2{}
	p.Aim = protocol.Vec2{X: 1}
	giveBasic(p, config.UpgradeRarities[:]...)
	a, b := dummyTarget(w, 45, 2, 0), dummyTarget(w, 43, 4, 0)
	basicStrike(t, w, p)
	for range 20 {
		w.updateProjectiles(.01)
	}
	checkValue(t, 1000-a.HP, 15*1.15)
	checkValue(t, 1000-b.HP, 15*1.15*.5)
	if len(w.Projectiles) != 0 {
		t.Fatal("arrow survived")
	}
	p.EmpoweredArrow = true
	w.summon(p, p.Aim)
	w.updateGhosts(.1)
	if len(w.Projectiles) != 2 {
		t.Fatal("ghosts did not fire")
	}
	for _, s := range w.Projectiles {
		checkValue(t, s.Damage, 7.5)
		checkValue(t, s.Velocity.Length(), 19)
		if s.Pierce || s.OwnerID == p.ID {
			t.Fatal(s)
		}
	}
	w.applySkill(p, protocol.PowerShot, p.Aim, p.Position)
	if s := w.Projectiles[w.nextID]; s.Pierce || s.Damage != 50 || !p.EmpoweredArrow || p.BasicProgress.Legendary != 1 {
		t.Fatal(s)
	}
	p.Dead = true
	basicStrike(t, w, p)
	if len(w.Projectiles) != 3 || !p.EmpoweredArrow || p.BasicProgress.Legendary != 1 {
		t.Fatal("dead release")
	}
}

func TestBasicBoltLimitsAndSources(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	p.Position = protocol.Vec2{}
	p.Aim = protocol.Vec2{X: 1}
	giveBasic(p, config.UpgradeRarities[:]...)
	a := dummyTarget(w, 40, 2, .446)
	b := dummyTarget(w, 41, 2, 4.446)
	c := dummyTarget(w, 42, 2, -3.6)
	p.Resources.Mana = p.Resources.MaxMana - 1
	p.Resources.HP = p.Resources.MaxHP - 1
	p.BasicProgress.Epic = 3
	for i, class := range []protocol.ClassID{protocol.Ranger, protocol.Guardian} {
		id := protocol.EntityID(i + 2)
		if err := w.AddPlayer(id, string(class), class); err != nil {
			t.Fatal(err)
		}
		other := w.Players[id]
		other.Resources.HP = 1
		other.Dead = i == 0
		if i == 1 {
			other.Position = protocol.Vec2{Y: 8.1}
		}
	}
	basicStrike(t, w, p)
	w.updateProjectiles(.1)
	checkValue(t, p.Resources.HP, p.Resources.MaxHP)
	checkValue(t, p.Resources.Mana, p.Resources.MaxMana)
	checkValue(t, b.HP, 992)
	checkValue(t, c.HP, 1000)
	p.Resources.Mana = 10
	hp := a.HP
	w.applySkill(p, protocol.HolyFire, p.Aim, p.Position)
	if p.holyFireUntil != w.Tick+12 {
		t.Fatal("missing Holy Fire cast")
	}
	w.updateProjectiles(.1)
	checkValue(t, hp-a.HP, 30)
	basicStrike(t, w, p)
	p.Dead = true
	w.updateProjectiles(.1)
	if p.BasicProgress.Epic != 0 || p.Resources.Mana != 10 || b.HP != 992 {
		t.Fatal("secondary effect from skill or dead owner")
	}
}

func TestBasicObstacles(t *testing.T) {
	for _, class := range []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric} {
		w, p := newTestWorld(t, class)
		giveBasic(p, config.UpgradeRarities[:]...)
		p.Position = protocol.Vec2{Y: 27.5}
		p.Aim = protocol.Vec2{Y: 1}
		near, behind := dummyTarget(w, 40, 0, 29.3), dummyTarget(w, 41, 0, 30.4)
		for range 3 {
			basicStrike(t, w, p)
			w.updateProjectiles(.2)
		}
		if near.HP == 1000 || behind.HP != 1000 {
			t.Fatal(class, near.HP, behind.HP)
		}
		// Both points lie on the floor, separated by the corner of the corridor.
		clear(w.Enemies)
		p.Position = protocol.Vec2{X: 3, Y: 5.8}
		p.Aim = protocol.Vec2{X: -1, Y: 1}.Normalize()
		target := dummyTarget(w, 42, 1.8, 7)
		if w.Dungeon.LineClear(p.Position, target.Position) {
			t.Fatal("expected wall")
		}
		before := p.BasicProgress
		basicStrike(t, w, p)
		w.updateProjectiles(.2)
		if target.HP != 1000 || (class != protocol.Ranger && p.BasicProgress != before) {
			t.Fatal("through wall", class, target.HP)
		}
	}
}
