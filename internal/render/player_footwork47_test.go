package render

import (
	"math"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

// Drive the actual local server via input/actions; feed its snapshots into the
// normal render frame. At impact the sword must use the *new* world origin,
// face the enemy, and touch its near silhouette (not reach from the old spot).
func TestGuardianFootworkRealSnapshotBladeAtImpact(t *testing.T) {
	w := simulation.NewWorld(1)
	if err := w.AddPlayer(1, "guardian", p.Guardian); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	room := w.Dungeon.Room("warrior")
	room.Visited, room.State = true, dungeon.RoomActive
	h.Position, h.RoomID = room.Bounds.Center(), room.ID
	start := h.Position
	e := &simulation.Enemy{ID: 99, Kind: p.SkeletonWarrior, RoomID: room.ID, Position: start.Add(p.Vec2{X: 3.26}), Radius: .55, HP: 100, MaxHP: 100, State: "stunned", StateLeft: 30}
	w.Enemies[e.ID] = e
	aim := p.Vec2{X: 1}
	if err := w.ApplyInput(h.ID, p.Input{Sequence: 1, Aim: aim}); err != nil {
		t.Fatal(err)
	}
	if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	f := skillFrame{}
	for tick := 1; tick <= 10; tick++ {
		w.Step(config.FixedDelta)
		s := f.prepareSwords(w.Snapshot())
		f.snapshot = s
		if e.HP >= 100 {
			continue
		}
		if tick != 9 || len(s.Hits) == 0 || s.Hits[0].Sword == nil {
			t.Fatalf("off-clock impact %d hits %v", tick, s.Hits)
		}
		hero := s.Players[0]
		phase := 1 - hero.AttackStateLeft/hero.AttackDuration
		hand, blade, _ := swordArc(hero.SwordStep, swordTempo(phase)).voxelSwordPose(math.Pi / 2)
		if blade.X < .99 || hero.Position == start {
			t.Fatalf("incorrect blade pose at %v frame %d", hero.Position, tick)
		}
		tip := p.Vec2{X: hand.X + blade.X*1.25, Y: hand.Z + blade.Z*1.25}
		fromOld := start.Add(tip).Distance(e.Position)
		fromNow := hero.Position.Add(tip).Distance(e.Position)
		if fromNow > e.Radius+.12 || fromOld <= e.Radius+.12 {
			t.Fatalf("first contact with visible silhouette: old tip gap %.3f, new %.3f, radius %.3f", fromOld, fromNow, e.Radius)
		}
		return
	}
	t.Fatal("no authoritative impact")
}
