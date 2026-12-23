package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestSwordWaveAfterMiss(t *testing.T) {
	w, h := newTestWorld(t, p.Guardian)
	giveBasic(h, "Legendary")
	h.Position = p.Vec2{}
	near := dummyTarget(w, 40, 1, 0)
	flank := dummyTarget(w, 41, 1, .8)
	axis := dummyTarget(w, 42, 6, 0)
	edge := dummyTarget(w, 43, 5, -.6)
	outside := dummyTarget(w, 44, 5, .601)
	far := dummyTarget(w, 45, 6.001, 0)
	for i, aim := range []float32{1, -1, 1, 1} {
		h.Aim = p.Vec2{X: aim}
		basicStrike(t, w, h)
		if h.BasicProgress.Legendary != []int{1, 1, 2, 0}[i] || h.swordStep != uint8(i%3+1) {
			t.Fatalf("swing %d: progress %+v step %d", i+1, h.BasicProgress, h.swordStep)
		}
		if i < 3 && (len(w.Areas) != 0 || axis.HP != 1000) {
			t.Fatal("miss or extra target advanced the wave")
		}
	}
	checkValue(t, near.HP, 1000-18-28-18-15)
	checkValue(t, flank.HP, 1000-18-28-18)
	checkValue(t, axis.HP, 985)
	checkValue(t, edge.HP, 985)
	checkValue(t, outside.HP, 1000)
	checkValue(t, far.HP, 1000)
	for range 2 {
		s := w.Snapshot()
		if len(s.Areas) != 1 || s.Areas[0].Skill != p.BasicAttack || len(s.Areas[0].Path) != 2 || s.Areas[0].Path[1] != axis.Position || s.Areas[0].Radius != .6 {
			t.Fatal(s.Areas)
		}
	}
	for range 12 {
		w.Step(config.FixedDelta)
	}
	if len(w.Areas) != 0 || axis.HP != 985 || near.HP != 921 {
		t.Fatal("wave persisted or dealt damage again")
	}
}
