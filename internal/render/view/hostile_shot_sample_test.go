package view

import (
	"reflect"
	"testing"
	"time"

	"dungeonforge/internal/ai"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

// A controlled arena is set up once. The normal authoritative World.Step
// then generates arrows, sickle casts and contact/consumption packets; the
// renderer never mutates its snapshots. This is not a human balance test.
func TestActualHostilePacketTiming49B(t *testing.T) {
	w := simulation.NewWorld(42)
	if err := w.AddPlayer(1, "Guard", p.Guardian); err != nil {
		t.Fatal(err)
	}
	r := w.Dungeon.Room("warrior")
	r.State, r.Visited = dungeon.RoomActive, true
	center := r.Bounds.Center()
	h := w.Players[1]
	h.Position, h.RoomID = center, r.ID
	h.Offer = p.Offer{}
	h.InvulnerableUntil = 100
	w.Dungeon.Props = []dungeon.Prop{{Kind: dungeon.Column, Position: center.Add(p.Vec2{X: -2.0}), Radius: .75}}
	w.Dungeon.SetRoomDoors(r, true)
	makeEnemy := func(id p.EntityID, kind p.EnemyKind, offset p.Vec2) *simulation.Enemy {
		def := config.Monsters[kind]
		e := &simulation.Enemy{ID: id, Kind: kind, RoomID: r.ID, Position: center.Add(offset), Aim: h.Position, HP: def.MaxHP, MaxHP: def.MaxHP, Damage: def.Damage, Radius: def.Radius, Threat: map[p.EntityID]float32{}, RootUntil: 100}
		w.Enemies[id] = e
		return e
	}
	caster := makeEnemy(80, p.Necromancer, p.Vec2{X: 4.5})
	caster.HealCooldown = 8
	archer := makeEnemy(81, p.SkeletonArcher, p.Vec2{Y: -5})
	archer.Brain = ai.NewArcherBrain(42)
	seen := map[p.EntityID]uint64{}
	counts := map[p.ProjectileKind]int{}
	removed := map[p.EntityID]bool{}
	previous := w.Snapshot()
	var returningBefore p.Snapshot
	var passedReturn bool
	for step := 0; step < 160; step++ {
		w.Step(config.FixedDelta)
		next := w.Snapshot()
		for _, q := range next.Projectiles {
			if removed[q.ID] {
				t.Fatal("removed ID resurrected")
			}
			if q.Kind != p.Arrow && q.Kind != p.SoulSickle {
				continue
			}
			if !q.Hostile {
				continue
			}
			first, has := seen[q.ID]
			if !has {
				seen[q.ID] = next.Tick
				counts[q.Kind]++
				born, straight, known := newHostileBirth(q, next)
				if !known || !straight || born != float64(next.Tick) {
					t.Fatalf("actual %s at tick %d: birth %g known=%t straight=%t life=%f position=%+v", q.Kind, next.Tick, born, known, straight, q.Life, q.Position)
				}
				// Full interpolator at the packet seam: no new shot before
				// release; one original ID at release, repeating the sample
				// (and repeated packet) cannot duplicate it.
				i := NewInterpolator()
				clock := time.Unix(1, 0)
				i.Add(previous, clock)
				i.Add(next, clock.Add(time.Second))
				at := func(delta time.Duration, want int) {
					out := i.Sample(1, clock.Add(time.Second).Add(delta))
					n := 0
					for _, x := range out.Projectiles {
						if x.ID == q.ID {
							n++
						}
					}
					if n != want {
						t.Fatalf("sample %s tick=%g count=%d want %d", q.Kind, out.SwarmTick, n, want)
					}
				}
				at(0, 0)
				at(i.interval, 1)
				i.Add(next, clock.Add(2*time.Second))
				at(i.interval, 1)
			} else if q.Kind == p.SoulSickle && !passedReturn && q.Velocity.Dot(q.Position.Sub(q.SpawnPosition)) < -.01 {
				// A missed packet on the return cannot create a fictitious
				// straight inbound segment from the launch point.
				if first >= next.Tick {
					t.Fatal("not a real return")
				}
				born, straight, known := newHostileBirth(q, next)
				if born != float64(first) || straight || !known {
					t.Fatalf("real return: born=%g straight=%t known=%t", born, straight, known)
				}
				q2, visible, handled := sampleNewThreat(q, next, float64(next.Tick)-.5)
				if !visible || !handled || q2 != q {
					t.Fatal("missed return packet invented a different blade", q2)
				}
				returningBefore = next
				passedReturn = true
			}
		}
		// Verify actual removal packets (not a synthetic timeout).
		for _, q := range previous.Projectiles {
			if _, ok := seen[q.ID]; !ok {
				continue
			}
			live := false
			for _, x := range next.Projectiles {
				live = live || x.ID == q.ID
			}
			if !live {
				removed[q.ID] = true
				for _, x := range interpolateProjectilesAt(previous.Projectiles, next.Projectiles, .5, nil, nil, &next, float64(next.Tick)-.5) {
					if x.ID == q.ID {
						t.Fatal("wake survived actual collision/removal", q.ID)
					}
				}
			}
		}
		previous = next
	}
	if counts[p.Arrow] == 0 || counts[p.SoulSickle] == 0 || !passedReturn || len(removed) == 0 {
		t.Fatalf("fixture lacked real events: %v return=%t", counts, passedReturn)
	}
	last := previous
	last.Projectiles = nil
	if got := interpolateProjectilesAt(returningBefore.Projectiles, last.Projectiles, .2, nil, nil, &last, float64(last.Tick-1)); len(got) != 0 {
		t.Fatal("retained a removed projectile")
	}
	// Reset/join with a new run does not bridge an old flight into the new run.
	i := NewInterpolator()
	i.Add(returningBefore, time.Unix(10, 0))
	last.RunID++
	i.Add(last, time.Unix(11, 0))
	if len(i.Sample(1, time.Unix(11, 0)).Projectiles) != 0 {
		t.Fatal("old run projectile resurrected")
	}
	t.Logf("real World.Step births: %v; return and %d actual removal packets", counts, len(removed))
}

func TestCorpseBlastInterpolationKeepsOnlyConfirmedBody49B(t *testing.T) {
	caster := p.EnemyState{ID: 1, Kind: p.Necromancer, State: p.CorpseBlast, PhaseTick: 11, ImpactTick: 39, HealTargetID: 2, SwarmPoint: p.Vec2{X: 3}}
	bone := p.EnemyState{ID: 2, Kind: p.SkeletonWarrior, Dead: true, Position: caster.SwarmPoint}
	old := []p.EnemyState{caster, bone}
	end := caster
	end.State, end.PhaseTick, end.ImpactTick, end.HealTargetID = p.CorpseBlast+"_end", 39, 0, 0
	current := []p.EnemyState{end}
	before := interpolateEnemies(old, current, .25, 38, 40)
	at := interpolateEnemies(old, current, .5, 38, 40)
	if len(before) != 2 || before[0].HealTargetID != 2 || before[1] != bone || len(at) != 1 || at[0].State != end.State {
		t.Fatalf("corpse seam: before=%+v at=%+v", before, at)
	}
	if !reflect.DeepEqual(old, []p.EnemyState{caster, bone}) || current[0] != end {
		t.Fatal("packet mutated")
	}
	end.State, end.PhaseTick = "stunned", 39
	if after := interpolateEnemies(old, []p.EnemyState{end}, .25, 38, 40); len(after) != 1 {
		t.Fatal("invented a body on unrelated loss")
	}
}

func TestMissedArrowPacketUsesActualFireTick49B(t *testing.T) {
	origin := p.Vec2{X: 3}
	q := p.ProjectileState{ID: 1, OwnerID: 5, Kind: p.Arrow, Hostile: true, SpawnPosition: origin, Position: p.Vec2{X: 5}, Velocity: p.Vec2{X: config.ArcherArrowSpeed}, Life: 3 - 4.0/p.TickRate}
	s := p.Snapshot{Tick: 120, Projectiles: []p.ProjectileState{q}, Enemies: []p.EnemyState{{ID: 5, Kind: p.SkeletonArcher}}}
	for _, tc := range []struct {
		tick    float64
		visible bool
		x       float32
	}{{116.5, false, 0}, {117, true, 3.5}, {118, true, 4}, {120, true, 5}} {
		out := interpolateProjectilesAt(nil, s.Projectiles, .5, nil, nil, &s, tc.tick)
		if (len(out) > 0) != tc.visible || tc.visible && out[0].Position.X != tc.x {
			t.Fatalf("tick %g: %+v", tc.tick, out)
		}
	}
}

func TestActualCorpseBlastPacketSeam49B(t *testing.T) {
	w := simulation.NewWorld(42)
	if err := w.AddPlayer(1, "Guard", p.Guardian); err != nil {
		t.Fatal(err)
	}
	r := w.Dungeon.Room("warrior")
	r.State, r.Visited = dungeon.RoomActive, true
	center := r.Bounds.Center()
	w.Dungeon.Props = nil
	h := w.Players[1]
	h.Position, h.RoomID, h.Offer = center, r.ID, p.Offer{}
	h.InvulnerableUntil = 100
	w.Dungeon.SetRoomDoors(r, true)
	def := config.Monsters[p.Necromancer]
	c := &simulation.Enemy{ID: 80, Kind: p.Necromancer, RoomID: r.ID, Position: center.Add(p.Vec2{X: 5}), HP: def.MaxHP, MaxHP: def.MaxHP, Damage: def.Damage, Radius: def.Radius, RootUntil: 100, Threat: map[p.EntityID]float32{}}
	body := &simulation.Enemy{ID: 81, Kind: p.SkeletonWarrior, RoomID: r.ID, Position: center.Add(p.Vec2{X: 1}), Dead: true, MaxHP: 80}
	w.Enemies[c.ID], w.Enemies[body.ID] = c, body
	prev := w.Snapshot()
	find := func(s p.Snapshot, id p.EntityID) *p.EnemyState {
		for j := range s.Enemies {
			if s.Enemies[j].ID == id {
				return &s.Enemies[j]
			}
		}
		return nil
	}
	for range 80 {
		w.Step(config.FixedDelta)
		next := w.Snapshot()
		cast := find(next, c.ID)
		if cast != nil && cast.State == p.CorpseBlast+"_end" {
			prior := find(prev, c.ID)
			if prior == nil || prior.State != p.CorpseBlast || prior.HealTargetID != body.ID || find(next, body.ID) != nil {
				t.Fatal("missing actual corpse consumption", prior, cast)
			}
			i := NewInterpolator()
			clock := time.Unix(1, 0)
			i.Add(prev, clock)
			i.Add(next, clock.Add(time.Second))
			pre := i.Sample(1, clock.Add(time.Second))
			hit := i.Sample(1, clock.Add(time.Second+i.interval))
			if find(pre, body.ID) == nil || find(pre, c.ID).HealTargetID != body.ID || find(hit, body.ID) != nil {
				t.Fatal("rendered body before/at actual consumption")
			}
			t.Logf("actual corpse target=%d cast=%d consumed=%d", body.ID, prior.PhaseTick, cast.PhaseTick)
			return
		}
		prev = next
	}
	t.Fatal("actual engine did not finish blast")
}
