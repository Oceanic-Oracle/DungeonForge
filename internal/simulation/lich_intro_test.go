package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestLichArrivalAuthoritative47(t *testing.T) {
	w := lichEnteringArena(t, p.Guardian, p.Ranger)
	l := w.lich
	boss := l.boss
	start, end := l.IntroStart, l.IntroEnd
	pos, hp := boss.Position, boss.HP
	if start != w.Tick || end-start != config.LichIntroTicks || l.Action != p.LichIntro || boss.State != p.Emerging || boss.targetable() {
		t.Fatal("not a stamped harmless arrival", l, boss)
	}
	room := w.Dungeon.Room(boss.RoomID)
	if room.State != dungeon.RoomActive || !room.Visited {
		t.Fatal("appearance occurred before real arena activation", room.State)
	}
	for _, d := range w.Dungeon.RoomDoors(room) {
		if !d.Blocked() {
			t.Fatal("arena open during arrival")
		}
	}
	// A hidden/materializing body is not a melee target, projectile
	// obstruction, or direct damage receiver. No first cast can be
	// started during the authoritative entrance, even if a hero attacks.
	h := w.Players[1]
	h.Position = pos.Add(p.Vec2{Y: -1.3})
	h.RoomID = room.ID
	h.Aim = p.Vec2{Y: 1}
	h.AttackAim = h.Aim
	for w.Tick < end {
		if w.lichBegin(p.LichVolley) {
			t.Fatal("attack accepted before reveal", w.Tick)
		}
		w.swing(h, 100)
		w.damageEnemy(boss, 10000, h.ID)
		if boss.HP != hp || boss.targetable() || l.Action != p.LichIntro || len(l.zones) != 0 || l.Hand != nil || l.Thread != nil || boss.Position != pos {
			t.Fatal("damage, movement or active spell during arrival", w.Tick, boss, l.Action)
		}
		for _, q := range w.Projectiles {
			if q.Hostile {
				t.Fatal("hostile projectile during arrival")
			}
		}
		s := w.Snapshot()
		if s.Lich.IntroStart != start || s.Lich.IntroEnd != end || s.Lich.Action != p.LichIntro {
			t.Fatal("stale/mismatched stamped appearance", s.Lich)
		}
		w.Step(config.FixedDelta)
	}
	if w.Tick != end || !boss.targetable() || l.Action != p.LichIdle || l.Start != end || l.End != end+config.LichRevealPause || boss.HP != hp {
		t.Fatal("didn't reveal at exact tick", w.Tick, l, boss)
	}
	w.damageEnemy(boss, 7, h.ID)
	if boss.HP >= hp {
		t.Fatal("revealed boss still cannot be hit")
	}
	if s := w.Snapshot().Lich; s.IntroStart != start || s.IntroEnd != end {
		t.Fatal("arrival metadata lost after reveal", s)
	}
}

func TestLichTrainingArrivalRepeat47(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(7, "Guard", p.Guardian); err != nil {
		t.Fatal(err)
	}
	cmd := func(name string, choice int) {
		t.Helper()
		h := w.Players[7]
		if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionTraining, Sequence: h.LastActionSequence + 1, Epoch: w.practice.Epoch, Command: name, Choice: choice}); err != nil {
			t.Fatal(name, err)
		}
	}
	cmd("lich", 3)
	w.Step(config.FixedDelta)
	l := w.lich
	if l == nil || l.Phase != 3 || l.Action != p.LichIntro || l.boss.targetable() {
		t.Fatal("preset bypassed materialization", l)
	}
	firstEnd, firstID, epoch := l.IntroEnd, l.ID, w.practice.Epoch
	kingSteps(w, 25)
	cmd("repeat", 0)
	w.Step(config.FixedDelta)
	l = w.lich
	if l == nil || l.Phase != 3 || l.Action != p.LichIntro || l.ID == 0 || w.practice.Epoch != epoch+1 || l.IntroStart != w.Tick || l.IntroEnd-l.IntroStart != config.LichIntroTicks || l.IntroEnd <= firstEnd {
		t.Fatal("repeat reused appearance clock", firstID, l)
	}
	kingSteps(w, int(l.IntroEnd-w.Tick))
	if !l.boss.targetable() || l.Phase != 3 || l.Action != p.LichCollapse {
		t.Fatal("phase-three entry spell lost after reveal", l)
	}
}
