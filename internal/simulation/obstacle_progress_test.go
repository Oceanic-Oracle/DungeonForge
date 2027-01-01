package simulation

import (
	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
	"math"
	"testing"
)

// Reproduce real generated-map tangency from seed 423: a skull's 1.5m
// lookahead succeeds but its accelerated-from-zero .02m first step is blocked.
// Control actors are placed before stepping only; no map or prop edits.
func TestGeneratedObstacleFirstStepMakesProgress(t *testing.T) {
	g, e := d.GenerateMaze(423)
	if e != nil {
		t.Fatal(e)
	}
	w, e := NewWorldWithLayout(423, g.Layout)
	if e != nil {
		t.Fatal(e)
	}
	r := w.Dungeon.Room("m27")
	r.State = d.RoomActive
	w.Dungeon.SetRoomDoors(r, true)
	at, target := p.Vec2{X: 90.917, Y: 234.88081}, p.Vec2{X: 87.05, Y: 240.75}
	actor := &Enemy{Kind: p.ExplodingSkull, Radius: config.Monsters[p.ExplodingSkull].Radius, RoomID: r.ID, Position: at, Aim: target, State: "move"}
	if !w.Dungeon.CanOccupy(at, actor.Radius) || !w.Dungeon.CanOccupy(target, config.PlayerRadius) || w.spearRayClear(at, target) {
		t.Fatal("wrong generated tangent fixture")
	}
	w.advanceMelee(actor, target.Sub(at).Normalize(), .6, config.FixedDelta)
	if !w.Dungeon.CanOccupy(actor.Position, actor.Radius) || !r.Bounds.Contains(actor.Position) || actor.Position.Distance(at) < .01 {
		t.Fatalf("blocked or ineffective first step: %v -> %v", at, actor.Position)
	}
}

// A real normal-input stationary target in the ranked room must receive
// genuine enemy pressure, not an inaccessible/stalled opponent. Large HP
// is explicitly a diagnostic fixture to keep the target alive; no enemy
// stats, physics, cooldown, spawn or actual attack behavior are changed.
func TestGeneratedObstacleActorsReachHiddenTarget(t *testing.T) {
	g, e := d.GenerateMaze(423)
	if e != nil {
		t.Fatal(e)
	}
	w, e := NewWorldWithLayout(423, g.Layout)
	if e != nil {
		t.Fatal(e)
	}
	for i, class := range []p.ClassID{p.Guardian, p.Ranger} {
		id := p.EntityID(i + 1)
		if e = w.AddPlayer(id, fmt.Sprintf("Atlas%d", id), class); e != nil {
			t.Fatal(e)
		}
		h := w.Players[id]
		h.Resources.MaxHP = 100000
		h.Resources.HP = 100000
	}
	r := w.Dungeon.Room("m27")
	h := w.Players[1]
	h.Position, h.RoomID = p.Vec2{X: 87.05, Y: 241.95}, r.ID
	w.LockExpeditionParty()
	step := func() {
		for _, h := range w.sortedPlayers() {
			if e := w.ApplyInput(h.ID, p.Input{Sequence: h.Input.Sequence + 1, Aim: p.Vec2{X: 1}}); e != nil {
				t.Fatal(e)
			}
		}
		w.Step(config.FixedDelta)
	}
	step()
	if r.State != d.RoomActive {
		t.Fatal("ordinary fixture activation failed")
	}
	actor := w.Enemies[105]
	if actor == nil || actor.Kind != p.ExplodingSkull {
		t.Fatal("expected actual actor missing")
	}
	for i := 0; i < 450 && !actor.Dead && actor.ImpactTick == 0; i++ {
		step()
		if !actor.Dead && !w.Dungeon.CanOccupy(actor.Position, actor.Radius) {
			t.Fatal("illegal enemy position", w.Tick, actor.Position)
		}
	}
	if !actor.Dead && actor.ImpactTick == 0 {
		t.Fatalf("enemy did not reach actual attack after %d ticks at %v target=%v", w.Tick, actor.Position, w.Players[actor.TargetID].Position)
	}
	t.Logf("actual skull committed attack/death by tick %d", w.Tick)
}

// Compare to the original ranking for a varied set of obstacle approaches.
// A real nonzero step must be exactly the previous choice for common melee.
func TestObstacleFallbackPreservesExecutableMeleeSteps(t *testing.T) {
	w := &World{Dungeon: &d.Dungeon{Rooms: []*d.Room{{ID: "r", Bounds: d.Rect{Min: p.Vec2{X: -8, Y: -8}, Max: p.Vec2{X: 8, Y: 8}}}}, Props: []d.Prop{{Kind: d.Column, Position: p.Vec2{}, Radius: .72}}}}
	checked := 0
	for i := 0; i < 32; i++ {
		theta := float64(i) * math.Pi / 16
		u := p.Vec2{X: float32(math.Cos(theta)), Y: float32(math.Sin(theta))}
		for _, dist := range []float32{1.101, 1.25, 1.7, 2.4, 4} {
			for _, speed := range []float32{.6, 4.2, 6.9} {
				actor := &Enemy{Kind: p.ExplodingSkull, Radius: .38, RoomID: "r", Position: u.Mul(dist), State: "move"}
				if !w.Dungeon.CanOccupy(actor.Position, actor.Radius) {
					continue
				}
				dir := u.Mul(-1)
				choice := dir
				if w.Dungeon.Move(actor.Position, dir.Mul(1.15), actor.Radius).Sub(actor.Position).Dot(dir) < .85 {
					best := float32(-1)
					for _, a := range []float32{.55, -.55, 1, -1, 1.48, -1.48} {
						heading := combat.Rotate(dir, a)
						probe := w.Dungeon.Move(actor.Position, heading.Mul(1.5), actor.Radius).Sub(actor.Position)
						score := probe.Length() + probe.Dot(dir)*.65
						if score > best {
							best, choice = score, heading
						}
					}
				}
				expected := w.moveEnemy(actor, choice.Mul(speed).Mul(config.FixedDelta))
				if expected == actor.Position {
					continue
				}
				checked++
				w.advanceMelee(actor, dir, speed, config.FixedDelta)
				if actor.Position != expected {
					t.Fatalf("existing moving approach changed angle%d radius%.3f speed%.3f: %v != %v", i, dist, speed, actor.Position, expected)
				}
			}
		}
	}
	t.Logf("%d exact old-order nonzero movement cases preserved", checked)
	if checked < 400 {
		t.Fatal("insufficient moving cases", checked)
	}
}
