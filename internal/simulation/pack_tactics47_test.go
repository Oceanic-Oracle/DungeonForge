package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Matched opening exchange in the same standard hall as the original probe.
// After fixture setup both runs use only real movement input and server ticks:
// no invented velocities, teleports, extra resources, damage or invulnerability.
func TestPack47OrbitVersusReadingCommittedLane(t *testing.T) {
	for _, kind := range []p.EnemyKind{p.SkeletonWarrior, p.Spearman} {
		t.Run(string(kind), func(t *testing.T) {
			run := func(readCue bool) (damage float32, cue, contact int) {
				w := NewWorld(42)
				if err := w.AddPlayer(1, "Orbit", p.Ranger); err != nil {
					t.Fatal(err)
				}
				h := w.Players[1]
				r := w.Dungeon.Room("hall")
				o := r.Bounds.Center()
				r.Visited, w.Dungeon.Props = true, nil
				r.Spawns = []dungeon.Spawn{{Kind: kind, Position: o.Add(p.Vec2{X: -1, Y: 1})}}
				h.Position, h.RoomID = o.Add(p.Vec2{Y: -5.5}), r.ID
				w.startRoom(r)
				var e *Enemy
				for _, en := range w.Enemies {
					if !en.Dead && en.RoomID == r.ID && en.Kind == kind {
						e = en
						break
					}
				}
				if e == nil {
					t.Fatal("missing actor")
				}
				hp := h.Resources.HP
				for tick := 1; tick <= 210; tick++ {
					if cue == 0 && (e.State == "lunge" || e.State == "spear_lunge" || e.State == "thrust") {
						cue = tick
					}
					offset := h.Position.Sub(o)
					side := float32(1)
					if readCue && cue != 0 && tick-cue >= 5 {
						side = -1
					}
					move := offset.Normalize().Perp().Mul(side).Add(offset.Normalize().Mul((5.5 - offset.Length()) * .75)).Normalize()
					if err := w.ApplyInput(h.ID, p.Input{Sequence: uint32(tick), Move: move, Aim: e.Position.Sub(h.Position).Normalize()}); err != nil {
						t.Fatal(err)
					}
					w.Step(config.FixedDelta)
					if contact == 0 && h.Resources.HP < hp {
						contact = tick
					}
					if cue != 0 && tick-cue >= 27 {
						break
					}
				}
				return hp - h.Resources.HP, cue, contact
			}
			fixed, cue, contact := run(false)
			reactive, otherCue, _ := run(true)
			t.Logf("first committed exchange: orbit %.0f HP, reversed after 5 ticks %.0f HP, cue %d contact %d", fixed, reactive, cue, contact)
			if cue == 0 || cue != otherCue || contact-cue < 7 || fixed <= 0 || reactive != 0 {
				t.Fatal("the locked lane must threaten an orbit without guaranteeing a hit")
			}
		})
	}
}

func TestPack47MixedTargetReservation(t *testing.T) {
	w, h, spear, second := spearArena(t)
	second.Dead = true
	center := w.Dungeon.Room(spear.RoomID).Bounds.Center()
	h.RoomID, h.Position = spear.RoomID, center
	spear.Position = center.Add(p.Vec2{Y: 3.85})
	w.updateSpear(spear, h, config.FixedDelta)
	if spear.State != "spear_lunge" {
		t.Fatal(spear.State)
	}
	sword := pursuitEnemy(w, h, 206, p.SkeletonWarrior, center.Add(p.Vec2{X: 2}))
	sword.RoomID = spear.RoomID
	w.updateWarrior(sword, h, config.FixedDelta)
	if sword.AttackPending || !w.meleeLaneBusy(sword, h) {
		t.Fatal("strong mixed-pack windups overlapped")
	}
	if err := w.AddPlayer(2, "Flank", p.Cleric); err != nil {
		t.Fatal(err)
	}
	other := w.Players[2]
	other.RoomID = h.RoomID
	other.Position = center.Add(p.Vec2{X: .05})
	sword.AttackCooldown, sword.LungeReadyAt = 0, 0
	sword.TargetID = other.ID
	w.updateWarrior(sword, other, config.FixedDelta)
	if sword.State != "lunge" {
		t.Fatal("independent target blocked", sword.State)
	}
}

func TestPack47GhoulPicksIsolatedHeroButRespectsTaunt(t *testing.T) {
	w, h := newTestWorld(t, p.Ranger)
	if err := w.AddPlayer(2, "Guard", p.Guardian); err != nil {
		t.Fatal(err)
	}
	if err := w.AddPlayer(3, "Life", p.Cleric); err != nil {
		t.Fatal(err)
	}
	r := w.Dungeon.Room("hall")
	c := r.Bounds.Center()
	w.Dungeon.Props = nil
	for _, hero := range w.Players {
		hero.RoomID = r.ID
	}
	h.Position, w.Players[2].Position, w.Players[3].Position = c.Add(p.Vec2{X: -3.7}), c.Add(p.Vec2{X: -3.8, Y: .7}), c.Add(p.Vec2{X: 4})
	e := pursuitEnemy(w, h, 81, p.Ghoul, c)
	if got := w.selectTarget(e); got != w.Players[3] {
		t.Fatalf("isolated enemy not preferred: %v", got.ID)
	}
	e.Taunter, e.TauntUntil = 2, w.Time+1
	if got := w.selectTarget(e); got != w.Players[2] {
		t.Fatalf("isolation beat taunt: %v", got.ID)
	}
}

func TestPack47WarriorDriveCannotCrossThinPropAndPlantsAfterMiss(t *testing.T) {
	w, h := newTestWorld(t, p.Ranger)
	room := w.Dungeon.Room("hall")
	o := room.Bounds.Center()
	w.Dungeon.Props = nil
	h.Position, h.RoomID = o.Add(p.Vec2{Y: 3.3}), room.ID
	e := pursuitEnemy(w, h, 47, p.SkeletonWarrior, o)
	h.Velocity = p.Vec2{X: config.PlayerSpeed}
	w.updateWarrior(e, h, config.FixedDelta)
	if e.State != "lunge" {
		t.Fatal("did not commit to lateral runner")
	}
	locked := e.StrikeDirection
	// A shutter can close after aim is locked. The body must not slide
	// around it, and the blow must not cross its thin blade.
	w.Dungeon.Props = []dungeon.Prop{{Position: o.Add(locked.Mul(.95)), Half: p.Vec2{X: 2.1, Y: .015}}}
	h.Position = o.Add(locked.Mul(2))
	hp := h.Resources.HP
	hitTick := 0
	var settled p.Vec2
	for tick := 1; tick <= 42; tick++ {
		w.Tick++
		w.Time = float32(w.Tick) / p.TickRate
		w.updateWarrior(e, h, config.FixedDelta)
		if hitTick == 0 && e.AttackHitDone {
			hitTick = tick
			settled = e.Position
		}
		if hitTick != 0 && tick-hitTick <= 20 && e.Position.Distance(settled) > .001 {
			t.Fatalf("no opening at tick %d", tick)
		}
		if tick <= 30 && absSpear(e.Position.Sub(o).Dot(locked.Perp())) > .002 {
			t.Fatal("bent a committed line")
		}
	}
	if hitTick != 18 || h.Resources.HP != hp || settled.Distance(o) > .65 {
		t.Fatalf("unsafe contact: hit=%d hp=%.1f advance=%.2f", hitTick, h.Resources.HP, settled.Distance(o))
	}
}

func TestRangedEnemiesRoundColumn(t *testing.T) {
	for _, kind := range []p.EnemyKind{p.SkeletonArcher, p.SkeletonCleric} {
		w := newDraft47(t, 15, 1)
		h := w.Players[1]
		acceptDraft47(t, w, h, 1)
		var column dungeon.Prop
		for _, prop := range w.Dungeon.Props {
			if prop.Kind == dungeon.Column {
				column = prop
				break
			}
		}
		if column.Kind != dungeon.Column {
			t.Fatal("missing cover")
		}
		id := w.Dungeon.FindRoom(column.Position)
		center := w.Dungeon.Room(id).Bounds.Center()
		dir := center.Sub(column.Position).Normalize()
		h.RoomID, h.Position = id, column.Position.Add(dir.Mul(5))
		e := pursuitEnemy(w, h, 16, kind, column.Position.Sub(dir.Mul(2)))
		e.RoomID = id
		if w.Dungeon.LineClear(e.Position, h.Position) {
			t.Fatal("no initial cover")
		}
		for i := 0; i < 4*p.TickRate && !w.Dungeon.LineClear(e.Position, h.Position); i++ {
			if kind == p.SkeletonArcher {
				w.updateArcher(e, h, config.FixedDelta)
			} else {
				w.updateCleric(e, h, config.FixedDelta)
			}
			w.Tick++
			w.Time += config.FixedDelta
			if !w.Dungeon.CanOccupy(e.Position, e.Radius) || len(w.Projectiles) != 0 {
				t.Fatal("shot or moved through column", kind)
			}
		}
		if !w.Dungeon.LineClear(e.Position, h.Position) {
			t.Fatal("stuck behind column", kind, e.Position)
		}
	}
}

func TestPack47HoldForPendingFearOrGhoulBite(t *testing.T) {
	w, h := newTestWorld(t, p.Ranger)
	room := w.Dungeon.Room("hall")
	o := room.Bounds.Center()
	h.RoomID, h.Position = room.ID, o
	w.Tick = 100
	warrior := pursuitEnemy(w, h, 10, p.SkeletonWarrior, o.Add(p.Vec2{X: 1.55}))
	// Both sides can reach the same hero, even when the windups start
	// more than eight metres apart in a wide room.
	reserved := pursuitEnemy(w, h, 11, p.Spirit, o.Add(p.Vec2{X: -6.6}))
	for _, snapshot := range []struct {
		kind  p.EnemyKind
		state string
	}{{p.Spirit, "scream"}, {p.Ghoul, "bite_ready"}, {p.Ghoul, "leap"}} {
		reserved.Kind, reserved.State, reserved.TargetID, reserved.ImpactTick = snapshot.kind, snapshot.state, h.ID, w.Tick+9
		if !w.meleeLaneBusy(warrior, h) {
			t.Fatal("did not respect ongoing cue", snapshot)
		}
		reserved.ImpactTick = w.Tick
		if w.meleeLaneBusy(warrior, h) {
			t.Fatal("stale cue blocked follow-up", snapshot)
		}
		reserved.TargetID, reserved.ImpactTick = h.ID+1, w.Tick+9
		if w.meleeLaneBusy(warrior, h) {
			t.Fatal("reserved wrong hero", snapshot)
		}
	}
}
