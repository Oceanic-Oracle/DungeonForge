package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
	"testing"
)

func gargRoom(t *testing.T, party int) (*World, *d.Room, *Enemy) {
	t.Helper()
	w, err := NewWorldWithLayout(15, d.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	// Deliberately use the real layout with ordinary combat lifecycle, including
	// rewardCombat and real player disconnects, rather than a debug enemy spawn.
	r := w.Dungeon.Room("gargoyle")
	for i := 1; i <= party; i++ {
		if err = w.AddPlayer(p.EntityID(i), fmt.Sprint("Marble", i), []p.ClassID{p.Ranger, p.Cleric, p.Guardian}[i-1]); err != nil {
			t.Fatal(err)
		}
		w.Players[p.EntityID(i)].Position = r.Bounds.Center()
	}
	w.Step(config.FixedDelta)
	if len(w.Enemies) != 1 || r.State != d.RoomActive {
		t.Fatal("room activation", r.State, len(w.Enemies))
	}
	for _, e := range w.Enemies {
		return w, r, e
	}
	panic("unreachable")
}
func TestGargoyleDisguiseSameTickTrioAndReconnect(t *testing.T) {
	for party := 1; party <= 3; party++ {
		t.Run(fmt.Sprint(party), func(t *testing.T) {
			w, room, e := gargRoom(t, party)
			if !e.gargoyleSleeping || e.State != p.GargoyleStone {
				t.Fatal(e.State)
			}
			for _, r := range w.Snapshot().Rooms {
				if r.ID == room.ID && r.EnemiesLeft != 0 {
					t.Fatal("revealed in counter")
				}
			}
			// Real arrow crosses the live collision shape on the same Step as proximity;
			// no replace/spawn, damage remains exactly one normal hit, grace once.
			for _, h := range w.Players {
				h.Position = e.Position.Add(p.Vec2{Y: 2.15})
			}
			w.spawnProjectile(p.Arrow, 1, false, e.Position.Add(p.Vec2{Y: 1}), p.Vec2{Y: -1}, 30, 10, .06, 2)
			w.Step(config.FixedDelta)
			if e.State != p.GargoyleWake || e.gargoyleSleeping || e.HP != e.MaxHP-10 || e.ImpactTick != w.Tick+config.GargoyleWakeTicks+config.GargoyleFirstHitTicks {
				t.Fatal(e.State, e.HP, e.ImpactTick, w.Tick)
			}
			ready := e.ImpactTick
			w.RemovePlayer(1)
			if err := w.AddPlayer(901, "Marble1", p.Ranger); err != nil {
				t.Fatal(err)
			}
			if len(w.Enemies) != 1 || w.Enemies[e.ID] != e || ready != e.ImpactTick || e.HP != 78 || w.Players[901].RoomID != room.ID {
				t.Fatal("reconnect replaced waking statue")
			}
			for _, h := range w.Players {
				h.Position = e.Position.Add(p.Vec2{Y: 1.75})
			}
			for w.Tick <= ready {
				w.Step(config.FixedDelta)
				for _, h := range w.Players {
					if h.Resources.HP != h.Resources.MaxHP {
						t.Fatal("damage during opening", w.Tick)
					}
				}
			}
			w.damageEnemy(e, 1000, 901)
			w.Step(config.FixedDelta)
			if room.State != d.RoomCleared || w.totals.Rooms != 1 {
				t.Fatal(room.State, w.totals.Rooms)
			}
			before := len(w.chests)
			for range 90 {
				w.Step(config.FixedDelta)
			}
			if w.totals.Rooms != 1 || len(w.chests) != before {
				t.Fatal("duplicate completion/reward")
			}
			t.Logf("party %d, e=%d, first hit 10, %d ticks before movement; room cleared once", party, e.ID, ready-2)
		})
	}
}
func TestGargoyleInertEffigyAndFinalSleeper(t *testing.T) {
	w, r, e := gargRoom(t, 1)
	var prop d.Prop
	for _, s := range w.Dungeon.Props {
		if s.Kind == d.GargoyleEffigy {
			prop = s
			break
		}
	}
	if prop.Kind != d.GargoyleEffigy || w.Dungeon.CanOccupy(prop.Position, .3) {
		t.Fatal("missing statuary")
	}
	w.spawnProjectile(p.Arrow, 1, false, prop.Position.Add(p.Vec2{Y: 1.5}), p.Vec2{Y: -1}, 30, 18, .05, 2)
	for range 4 {
		w.Step(config.FixedDelta)
	}
	if len(w.Projectiles) != 0 || !e.gargoyleSleeping || e.HP != e.MaxHP || len(w.Enemies) != 1 || w.totals.Rooms != 0 {
		t.Fatal("shot treated architecture as monster")
	}
	// Leave an awake opponent in the chamber: no timeout until it actually dies.
	other := w.spawnEnemy(r, d.Spawn{Kind: p.SkeletonWarrior, Position: r.Bounds.Center().Add(p.Vec2{Y: -3})})
	other.RootUntil = w.Time + 20
	for range config.GargoyleLastWait + 15 {
		w.Step(config.FixedDelta)
	}
	if !e.gargoyleSleeping {
		t.Fatal("revealed before room became otherwise clear")
	}
	w.damageEnemy(other, 999, 1)
	w.Step(config.FixedDelta)
	since := w.Tick
	for range config.GargoyleLastWait - 1 {
		w.Step(config.FixedDelta)
	}
	if !e.gargoyleSleeping {
		t.Fatal("timeout too soon")
	}
	w.Step(config.FixedDelta)
	if e.State != p.GargoyleWake || e.PhaseTick != since+config.GargoyleLastWait || e.ImpactTick-e.PhaseTick != config.GargoyleWakeTicks {
		t.Fatal("final sleeper never came alive", e.State)
	}
	w.damageEnemy(e, 999, 1)
	w.Step(config.FixedDelta)
	if r.State != d.RoomCleared || w.totals.Rooms != 1 {
		t.Fatal(r.State, w.totals)
	}
}
func TestGargoyleLockedWingAndLeap(t *testing.T) {
	w, r, e := gargRoom(t, 1)
	h := w.Players[1]
	h.Position = e.Position.Add(p.Vec2{Y: 2})
	for w.Tick < 160 && e.State != p.GargoyleWing {
		w.Step(config.FixedDelta)
	}
	if e.State != p.GargoyleWing || e.ImpactTick-e.PhaseTick != config.GargoyleWingTicks {
		t.Fatal("no wing cue", e.State)
	}
	// Walk round a fixed swing after the tell; the commitment must not rotate.
	life := h.Resources.HP
	h.Position = e.Position.Add(p.Vec2{Y: -1.6})
	due := e.ImpactTick
	for w.Tick <= due {
		w.Step(config.FixedDelta)
	}
	if h.Resources.HP != life {
		t.Fatal("wing hit behind")
	}
	h.Position = r.Bounds.Center().Add(p.Vec2{X: 1, Y: 1})
	for w.Tick < 340 && e.State != p.GargoyleLeap {
		// At launch range while the internal cooldown is closed, kite laterally.
		h.Position = e.Position.Add(p.Vec2{X: -3.6, Y: 2.9})
		w.Step(config.FixedDelta)
	}
	if e.State != p.GargoyleLeap || e.ImpactTick-e.PhaseTick != config.GargoyleLeapTicks {
		t.Fatal("no leap", w.Tick, e.State)
	}
	landing := e.SwarmPoint
	due = e.ImpactTick
	h.Position = landing.Add(p.Vec2{X: 2.2})
	for w.Tick < due {
		w.Step(config.FixedDelta)
		if !w.Dungeon.CanOccupy(e.Position, e.Radius) {
			t.Fatal("jump through masonry")
		}
	}
	if e.State != p.GargoyleLand || e.Position.Distance(landing) > .03 || h.Resources.HP != life {
		t.Fatal("landing tracked runner", e.Position, landing, h.Resources.HP)
	}
	for range config.GargoyleLandTicks + 1 {
		w.Step(config.FixedDelta)
	}
	e.Position = r.Bounds.Center()
	h.Position = e.Position.Add(p.Vec2{Y: 1.5})
	e.AttackCooldown = 0
	for range 65 {
		w.Step(config.FixedDelta)
	}
	if h.Resources.HP >= life {
		t.Fatal("standing in wing took no damage")
	}
	t.Logf("hit and counterplay; wave + leap %d/%d-tick windups, miss outside %.2fm", config.GargoyleWingTicks, config.GargoyleLeapTicks, float32(config.GargoyleImpactRadius))
}
func TestGargoylePlacementNearDoorPortalAndDiagonalMasonry(t *testing.T) {
	w, r, _ := gargRoom(t, 1)
	door := w.Dungeon.RoomDoors(r)[0]
	r.Portal = 1
	portal := w.Dungeon.PortalPosition(r)
	center := r.Bounds.Center()
	for j := -3; j <= 3; j++ {
		w.Dungeon.Props = append(w.Dungeon.Props, d.Prop{Kind: d.Column, Position: center.Add(p.Vec2{X: float32(j) * .9, Y: float32(j) * .9}), Radius: .39})
	}
	for _, base := range []p.Vec2{door.Position, portal, center, center.Add(p.Vec2{X: 1, Y: 1})} {
		if w.gargoyleSite(r, base, .62) {
			t.Fatal("unsafe original seat accepted", base)
		}
		e := w.spawnEnemy(r, d.Spawn{Kind: p.Gargoyle, Position: base})
		if e.Position == base || !w.gargoyleSite(r, e.Position, e.Radius) {
			t.Fatal("failed to find side niche", base, e.Position)
		}
	}
}

// An observant unupgraded Guardian can make the first strike too: the blade
// reaches beyond the proximity radius even after its normal assisted footwork.
func TestGargoyleOrdinaryGuardianCanStrikeFirst(t *testing.T) {
	w, err := NewWorldWithLayout(15, d.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Stonecut", p.Guardian); err != nil {
		t.Fatal(err)
	}
	r := w.Dungeon.Room("gargoyle")
	home := r.Spawns[0].Position
	h := w.Players[1]
	h.Position = home.Add(p.Vec2{Y: 2.86})
	w.Step(config.FixedDelta)
	var e *Enemy
	for _, it := range w.Enemies {
		e = it
	}
	if e == nil || !e.gargoyleSleeping {
		t.Fatal("too close before attack")
	}
	if err = w.ApplyInput(1, p.Input{Sequence: 1, Aim: p.Vec2{Y: -1}}); err != nil {
		t.Fatal(err)
	}
	if err = w.ApplyAction(1, p.Action{Kind: p.ActionAttack, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30 && e.gargoyleSleeping; i++ {
		w.Step(config.FixedDelta)
	}
	if e.gargoyleSleeping || e.HP == e.MaxHP || e.ImpactTick-e.PhaseTick != config.GargoyleWakeTicks+config.GargoyleFirstHitTicks || h.Position.Distance(e.Position) <= config.GargoyleWakeRadius {
		t.Fatal(e.State, e.HP, e.ImpactTick, e.PhaseTick, h.Position.Distance(home))
	}
	t.Logf("first ordinary sword hit %.1f at %.3fm (wake %.2fm), grace %.2fs", e.MaxHP-e.HP, h.Position.Distance(e.Position), float32(config.GargoyleWakeRadius), float32(e.ImpactTick-e.PhaseTick)/p.TickRate)
}

func TestGargoyleRejectsGeneratedNarrowAndDiagonalPassages(t *testing.T) {
	var flat, diagonal, checked int
	for _, seed := range []int64{1, 6, 15, 42, 872589530} {
		gen, err := d.GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		w, err := NewWorldWithLayout(seed, gen.Layout)
		if err != nil {
			t.Fatal(err)
		}
		for _, link := range w.Dungeon.Transitions {
			hall := w.Dungeon.Corridors[link.Corridor]
			mid := hall.Center()
			narrow := min(hall.Max.X-hall.Min.X, hall.Max.Y-hall.Min.Y) <= 6
			if !narrow {
				continue
			}
			for _, id := range []p.RoomID{link.From, link.To} {
				room := w.Dungeon.Room(id)
				if room == nil || room.Role != d.RoleCombat || room.Bounds.Contains(mid) {
					continue
				}
				e := w.spawnEnemy(room, d.Spawn{Kind: p.Gargoyle, Position: mid})
				if e.Position == mid || !w.gargoyleSite(room, e.Position, e.Radius) || w.Dungeon.FindRoom(e.Position) != id {
					t.Fatal(seed, id, hall, mid, e.Position)
				}
				delete(w.Enemies, e.ID)
				checked++
				if hall.ShiftX != 0 || hall.ShiftY != 0 {
					diagonal++
				} else {
					flat++
				}
			}
		}
	}
	if diagonal == 0 || flat == 0 {
		t.Fatal("empty class", diagonal, flat)
	}
	t.Logf("real campaign passage fixtures only: %d / %d straight / diagonal unsafe requested spawns rejected, %d reachable room placements; old generation unmodified", flat, diagonal, checked)
}
