package render

import (
	"testing"

	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
)

func TestPoseLifetimeUsesAcceptedSnapshotPair(t *testing.T) {
	// Entities 1, 2, 3 stay on the roster: offscreen player, dead enemy and ghost.
	// 4 departs; 5 reappears within the supported interpolation window.
	active := &StylizedScene{actorPoses: map[p.EntityID]*actorPose{}}
	parked := &StylizedScene{actorPoses: map[p.EntityID]*actorPose{}}
	g := &PrimitiveGeometry{walks: map[p.EntityID]*groundWalk{}}
	r := &Renderer{runID: 1, interpolation: view.NewInterpolator(), stylized: active, parked3D: parked, geometry: g}
	poses := map[p.EntityID]*actorPose{}
	walks := map[p.EntityID]*groundWalk{}
	for _, id := range []p.EntityID{1, 2, 3, 4, 5} {
		poses[id] = &actorPose{clip: "untouched"}
		walks[id] = &groundWalk{ready: true}
		active.actorPoses[id] = poses[id]
		parked.actorPoses[id] = poses[id]
		g.walks[id] = walks[id]
	}
	scene := func(tick uint64, extra ...p.EntityID) p.Snapshot {
		s := p.Snapshot{RunID: 1, Tick: tick, Players: []p.PlayerState{{ID: 1, Position: p.Vec2{X: 999}}}, Ghosts: []p.PlayerState{{ID: 3}}, Enemies: []p.EnemyState{{ID: 2, Dead: true}}}
		for _, id := range extra {
			s.Enemies = append(s.Enemies, p.EnemyState{ID: id})
		}
		return s
	}
	assert := func(id p.EntityID, remains bool) {
		t.Helper()
		if remains {
			if active.actorPoses[id] != poses[id] || parked.actorPoses[id] != poses[id] || g.walks[id] != walks[id] {
				t.Fatalf("changed live pose/walk %d", id)
			}
		} else if active.actorPoses[id] != nil || parked.actorPoses[id] != nil || g.walks[id] != nil {
			t.Fatalf("retained ended entity %d", id)
		}
	}
	r.AddSnapshot(scene(10, 4, 5))
	r.AddSnapshot(scene(12))
	assert(4, true)
	assert(5, true)
	// Out-of-order/duplicate/foreign-run samples must not age interpolation.
	foreign := scene(100)
	foreign.RunID = 2
	r.AddSnapshot(foreign)
	r.AddSnapshot(scene(12))
	r.AddSnapshot(scene(8))
	assert(4, true)
	// An old corpse first materialized by the interpolator after it left the
	// latest world must also be retired on the next accepted update.
	delete(active.actorPoses, 4)
	active.actorPoses[4] = &actorPose{clip: "late corpse"}
	r.AddSnapshot(scene(14, 5))
	assert(4, false)
	for _, id := range []p.EntityID{1, 2, 3, 5} {
		assert(id, true)
	}
	// An ID reused after a real retirement cannot inherit the old gait/rig.
	r.AddSnapshot(scene(16, 4, 5))
	assert(4, false)
	r.AddSnapshot(scene(18, 5))
	r.AddSnapshot(scene(20, 5))
	assert(4, false)
	// Changing category or array order is not a departure.
	z := scene(22)
	z.Enemies = []p.EnemyState{{ID: 5}, {ID: 2, Dead: true}, {ID: 3}}
	z.Ghosts = nil
	r.AddSnapshot(z)
	z.Tick = 24
	r.AddSnapshot(z)
	for _, id := range []p.EntityID{1, 2, 3, 5} {
		assert(id, true)
	}
}

func TestPoseLifetimeSteadyAndChurnAllocations(t *testing.T) {
	r := &Renderer{}
	a := p.Snapshot{Players: []p.PlayerState{{ID: 1}}, Enemies: make([]p.EnemyState, 32)}
	for i := range a.Enemies {
		a.Enemies[i].ID = p.EntityID(i + 2)
	}
	b := a
	b.Enemies = append([]p.EnemyState(nil), a.Enemies...)
	b.Enemies[3].ID = 99
	r.advancePoseLifetime(&a, &b)
	r.advancePoseLifetime(&b, &a)
	if n := testing.AllocsPerRun(200, func() { r.advancePoseLifetime(&a, &a); r.advancePoseLifetime(&a, &b); r.advancePoseLifetime(&b, &a) }); n != 0 {
		t.Fatalf("steady/churn allocated %v", n)
	}
}

func TestPoseLifetimeKeepsConsumedCorpseForDevourInterpolation(t *testing.T) {
	s := &StylizedScene{actorPoses: map[p.EntityID]*actorPose{91: {clip: "death_a"}}}
	r := &Renderer{runID: 1, stylized: s, interpolation: view.NewInterpolator()}
	g := p.EnemyState{ID: 17, Kind: p.Ghoul, State: "devour", HealTargetID: 91}
	body := p.EnemyState{ID: 91, Kind: p.SkeletonWarrior, Dead: true}
	r.AddSnapshot(p.Snapshot{RunID: 1, Tick: 100, Enemies: []p.EnemyState{g, body}})
	r.AddSnapshot(p.Snapshot{RunID: 1, Tick: 102, Enemies: []p.EnemyState{g}})
	found := false
	for _, e := range r.Current(1).Enemies {
		if e.ID == 91 && e.Dead {
			found = true
		}
	}
	if !found || s.actorPoses[91] == nil {
		t.Fatal("lost the interpolated meal or its established pose")
	}
	g.State = "move"
	g.HealTargetID = 0
	r.AddSnapshot(p.Snapshot{RunID: 1, Tick: 104, Enemies: []p.EnemyState{g}})
	if s.actorPoses[91] != nil {
		t.Fatal("retained corpse after both interpolation endpoints released it")
	}
}

func TestPoseLifetimeResetsAtTrainingEpoch(t *testing.T) {
	sk := &StylizedScene{actorPoses: map[p.EntityID]*actorPose{91: {clip: "old training epoch"}}}
	r := &Renderer{runID: 1, parked3D: sk, interpolation: view.NewInterpolator()}
	s := p.Snapshot{RunID: 1, Tick: 10, Enemies: []p.EnemyState{{ID: 91}}}
	s.Training.Epoch = 2
	r.AddSnapshot(s)
	s.Tick, s.Enemies = 12, nil
	r.AddSnapshot(s)
	if len(r.departedPoses) != 1 || sk.actorPoses[91] == nil {
		t.Fatal("missing grace entry before reset")
	}
	s.Tick, s.Training.Epoch = 1, 3
	s.Enemies = []p.EnemyState{{ID: 91}}
	r.AddSnapshot(s)
	if len(r.departedPoses) != 0 || sk.actorPoses[91] != nil || r.Latest().Training.Epoch != 3 {
		t.Fatal("training epoch reused retired state from the old timeline")
	}
}
