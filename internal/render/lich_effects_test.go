package render

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func lichFXFixture() (*dungeon.Dungeon, rl.Camera3D, p.EnemyState) {
	room := &dungeon.Room{ID: "lich", Visited: true, Bounds: dungeon.Rect{Min: p.Vec2{X: -14, Y: -14}, Max: p.Vec2{X: 14, Y: 14}}}
	d := &dungeon.Dungeon{Rooms: []*dungeon.Room{room}}
	camera := rl.NewCamera3D(v3(4, 8, 7), v3(1, 0, 1), v3(0, 1, 0), 45, rl.CameraPerspective)
	e := p.EnemyState{ID: 99, Kind: p.Lich, RoomID: "lich", Position: p.Vec2{Y: -1}, Aim: p.Vec2{Y: 1}, HP: config.LichHP, MaxHP: config.LichHP}
	return d, camera, e
}
func lichMeshCount(g lichSpellMesh) int { return g.vertices + g.mesh.count }
func lichCheckVertices(t *testing.T, b *kingWakeFX, bounds dungeon.Rect) {
	t.Helper()
	for i := 0; i < b.count; i++ {
		x, y, z := b.xyz[3*i], b.xyz[3*i+1], b.xyz[3*i+2]
		for _, v := range [...]float32{x, y, z} {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				t.Fatal("nonfinite spell vertex", i, v)
			}
		}
		if y < .015 || !bounds.Contains(p.Vec2{X: x, Y: z}) {
			t.Fatal("spell escaped actual chamber", i, x, y, z)
		}
	}
}

func TestLichZoneVFXTiming(t *testing.T) {
	d, camera, e := lichFXFixture()
	room := d.Room(e.RoomID)
	var b kingWakeFX
	for _, action := range [...]p.LichAction{p.LichCurse, p.LichTeleport, p.LichSummon, p.LichCrystals, p.LichRaise, p.LichPrisonCast, p.LichReap, p.LichCollapse} {
		z := p.LichZone{Kind: action, Position: p.Vec2{X: 12.5, Y: 11.9}, Radius: 2.3, Start: 100, Impact: 130, End: 150}
		if action == p.LichCollapse {
			z.Radius = config.LichCollapseRadius
			z.End = 0
		}
		for _, instant := range []float64{99, 100, 121.5, 130, 135, 149.5, 150, 230} {
			g := newLichSpellMesh(&b, camera, d, e.RoomID, e.Position, false)
			g.zone(z, instant)
			visible := instant >= float64(z.Start) && (z.End == 0 || instant < float64(z.End))
			n := lichMeshCount(g)
			if (visible && (z.End == 0 || instant < float64(z.End)-3) && n == 0) || (!visible && n > 0) {
				t.Fatalf("%s wrong lifecycle at %.2f: %d", action, instant, n)
			}
			if n > kingWakeVertices || n%3 != 0 {
				t.Fatal("unbounded zone geometry", action, n)
			}
			lichCheckVertices(t, &b, room.Bounds)
		}
		if a := testing.AllocsPerRun(30, func() { g := newLichSpellMesh(&b, camera, d, e.RoomID, e.Position, false); g.zone(z, 134.5) }); a != 0 {
			t.Fatal("zone frame allocates", action, a)
		}
	}
	// The dangerous fractured floor topology remains in the same actual
	// arena footprint after the Lich teleports and on reconnect.
	z := p.LichZone{Kind: p.LichCollapse, Position: p.Vec2{X: 7, Y: 7}, Radius: config.LichCollapseRadius, Start: 40, Impact: 70}
	plan, again := lichCollapseLayout(z), lichCollapseLayout(z)
	if plan != again || plan.count < 8 {
		t.Fatal("fractured floor not deterministic", plan.count, again.count)
	}
	g := newLichSpellMesh(&b, camera, d, e.RoomID, e.Position, false)
	var stone kingFractureFX
	stone.storage()
	for _, tile := range plan.tiles[:plan.count] {
		tile.write(&stone, &g, ModeStylized)
	}
	var height float32
	for i := 0; i < stone.count; i++ {
		q := p.Vec2{X: stone.xyz[3*i], Y: stone.xyz[3*i+2]}
		if q.Distance(z.Position) > z.Radius+.03 {
			t.Fatal("collapse effect spilled into safe route", q)
		}
		height = max(height, stone.xyz[3*i+1])
	}
	if stone.count == 0 || height < .14 || stone.count > fractureVerts {
		t.Fatal("no actual lifted masonry", stone.count, height)
	}
}

func TestLichCastVFXSocketsAndCancellation(t *testing.T) {
	d, camera, e := lichFXFixture()
	var b kingWakeFX
	k := p.LichState{ID: e.ID, Phase: 2, Action: p.LichDrain, Start: 100, End: 100 + config.LichDrainTicks, Origin: e.Position, Target: p.Vec2{X: 6}, Direction: p.Vec2{X: 1}, TargetID: 1}
	hero := p.PlayerState{ID: 1, Class: p.Guardian, RoomID: e.RoomID, Position: k.Target}
	s := p.Snapshot{Tick: 120, Lich: &k, Enemies: []p.EnemyState{e}, Players: []p.PlayerState{hero}}
	g := newLichSpellMesh(&b, camera, d, e.RoomID, e.Position, false)
	g.casts(s, e, lichNow(s))
	active := lichMeshCount(g)
	var far float32
	for i := 0; i < b.count; i++ {
		far = max(far, b.xyz[3*i])
	}
	if far < hero.Position.X-.25 {
		t.Fatal("soul tether did not reach actual target", far)
	}
	// Buffered pose and spell clocks use the same sub-tick time.
	sampled := s
	sampled.Tick = 140
	sampled.SwarmTick = 120
	if lichNow(sampled) != lichNow(s) {
		t.Fatal("cast clock follows arrival instead of rendered actor")
	}
	k.Action, k.LastAction, k.Contact, k.Start, k.End = p.LichRecover, p.LichDrain, 0, s.Tick, s.Tick+config.LichDrainInterruptRecover
	g = newLichSpellMesh(&b, camera, d, e.RoomID, e.Position, false)
	g.casts(s, e, lichNow(s))
	if n := lichMeshCount(g); n >= active/3 {
		t.Fatal("interrupted drain still showed its link", n, active)
	}
	for i := 0; i < b.count; i++ {
		if b.xyz[3*i] > 2.5 {
			t.Fatal("stale tether survived cancellation")
		}
	}
	// Only living, actual crystals feed an immune lich. A dead crystal
	// cannot leave an invisible tether or charge behind.
	crystal := p.EnemyState{ID: 113, Kind: p.LichCrystal, Position: p.Vec2{X: 5, Y: 1}, RoomID: e.RoomID, HP: 40, MaxHP: 40}
	s.Enemies = append(s.Enemies, crystal)
	k.Immune = true
	k.Action = p.LichIdle
	g = newLichSpellMesh(&b, camera, d, e.RoomID, e.Position, false)
	g.casts(s, e, lichNow(s))
	ward := lichMeshCount(g)
	s.Enemies[1].Dead = true
	k.Immune = false
	g = newLichSpellMesh(&b, camera, d, e.RoomID, e.Position, false)
	g.casts(s, e, lichNow(s))
	if n := lichMeshCount(g); n >= ward/3 {
		t.Fatal("dead crystal did not remove ward", n, ward)
	}
}

func TestLichBoltAndBatchBudget(t *testing.T) {
	d, camera, e := lichFXFixture()
	var b kingWakeFX
	q := p.ProjectileState{ID: 15, Kind: p.LichBolt, Position: p.Vec2{X: 2, Y: 1}, SpawnPosition: p.Vec2{X: 1, Y: 1}, Velocity: p.Vec2{X: config.LichVolleySpeed}, Height: 1.34, Radius: config.LichVolleyRadius}
	g := newLichSpellMesh(&b, camera, d, e.RoomID, e.Position, false)
	g.bolt(q, 2.1)
	if b.count == 0 || b.count > 210 {
		t.Fatal("missing/oversized projectile", b.count)
	}
	for i := 0; i < b.count; i++ {
		if b.xyz[3*i] < q.SpawnPosition.X-.16 || b.xyz[3*i] > q.Position.X+.55 || b.xyz[3*i+1] < q.Height-.46 || b.xyz[3*i+1] > q.Height+.46 {
			t.Fatal("spectral dart left its actual path or height", i)
		}
		if b.rgba[4*i+3] > 200 && b.xyz[3*i] > q.Position.X+q.Radius+.09 {
			t.Fatal("bright dart core extended beyond physical head", i)
		}
	}
	// Four live collapse zones, all three seals, all 15 third-phase fan
	// darts, a real travelling Reap, two crystals and a cast/tether.
	// Geometry remains in a bounded handful of retained-buffer draws.
	k := p.LichState{ID: e.ID, Action: p.LichDrain, Phase: 3, Start: 70, End: 130, TargetID: 1, Immune: true, Direction: p.Vec2{Y: 1}}
	for i, at := range [...]p.Vec2{{X: -7, Y: -7}, {X: 7, Y: -7}, {X: -7, Y: 7}, {X: 7, Y: 7}} {
		k.Zones = append(k.Zones, p.LichZone{Kind: p.LichCollapse, Position: at, Start: 10 + uint64(i), Impact: 40 + uint64(i), Radius: config.LichCollapseRadius})
	}
	k.Zones = append(k.Zones, p.LichZone{Kind: p.LichCurse, Position: p.Vec2{X: 2}, Start: 60, Impact: 95, End: 185, Radius: config.LichCurseRadius}, p.LichZone{Kind: p.LichReap, Position: e.Position, Radius: config.LichReapRadius, Start: 60, Impact: 90, End: 90 + config.LichReapWaveTicks + config.LichReapWaveFade})
	for _, sign := range [...]float32{-1, 1} {
		k.Zones = append(k.Zones, p.LichZone{Kind: p.LichCurse, Position: p.Vec2{X: 2, Y: sign * config.LichCurseSideOffset}, Radius: config.LichCurseSideRadius, Start: 60, Impact: 95, End: 95 + config.LichCastEcho})
	}
	s := p.Snapshot{Tick: 100, Lich: &k, Players: []p.PlayerState{{ID: 1, Class: p.Guardian, RoomID: e.RoomID, Position: p.Vec2{Y: 5}}}, Enemies: []p.EnemyState{e, {ID: 105, Kind: p.LichCrystal, RoomID: e.RoomID, Position: p.Vec2{X: -4}, HP: 40}, {ID: 106, Kind: p.LichCrystal, RoomID: e.RoomID, Position: p.Vec2{X: 4}, HP: 40}}}
	emit := func() lichSpellMesh {
		g := newLichSpellMesh(&b, camera, d, e.RoomID, e.Position, false)
		for _, z := range k.Zones {
			g.zone(z, lichNow(s))
		}
		for i := 0; i < config.LichVolleyCount*config.LichVolleyBursts(3); i++ {
			g.bolt(q, 2.1+float32(i)*.1)
		}
		g.casts(s, e, lichNow(s))
		return g
	}
	sample := emit()
	if total, draws := lichMeshCount(sample), sample.batches+1; total < 1000 || total > 13500 || draws > 7 {
		t.Fatal("spell frame not bounded", total, draws)
	}
	if n := testing.AllocsPerRun(24, func() { emit() }); n != 0 {
		t.Fatal("Lich spell rendering allocates per frame", n)
	}
}

// A curse or broken floor does damage at its exact server activation
// and each persistent period. The pulse effect must not independently
// flash at an unrelated time, and Phase I's short curse never repeats.
func TestLichPulseVFXClock46b(t *testing.T) {
	z := p.LichZone{Kind: p.LichCurse, Radius: 2.6, Start: 60, Impact: 90, End: 90 + config.LichCurseLife}
	check := func(z p.LichZone, instant float64, expected bool) {
		t.Helper()
		stage, visible := lichZoneClock(z, instant)
		age, ok := lichHazardPulseAge(z, stage)
		if !visible {
			ok = false
		}
		if ok != expected {
			t.Fatalf("%s pulse at %.2f = %v, age %.2f want %v", z.Kind, instant, ok, age, expected)
		}
	}
	// First true damage tick, the period after it, and real expiry.
	for _, tick := range []float64{90, 93.25, 120, 125, 150, 155} {
		check(z, tick, true)
	}
	for _, tick := range []float64{89.9, 100, 115, 119.9, 130, 149.9, 180} {
		check(z, tick, false)
	}
	z.End = z.Impact + config.LichCastEcho
	check(z, 90, true)
	check(z, 104, false)
	check(z, 120, false)
	z.Kind = p.LichCollapse
	z.End = 0
	check(z, 90, true)
	check(z, 119, false)
	check(z, 120, true)
	check(z, 180, true)
	z.Kind = p.LichReap
	check(z, 90, false)
}

func TestLichWardHealVFXAndNoFakeRings46b(t *testing.T) {
	d, camera, boss := lichFXFixture()
	var b kingWakeFX
	k := p.LichState{ID: boss.ID, Phase: 2, Action: p.LichIdle}
	priest := p.EnemyState{ID: 101, Kind: p.SkeletonCleric, Position: p.Vec2{X: 7}, Aim: boss.Position, RoomID: boss.RoomID, State: "heal", HealTargetID: boss.ID, PhaseTick: 100, HP: 80, MaxHP: 82}
	hero := p.PlayerState{ID: 1, Class: p.Guardian, RoomID: boss.RoomID}
	other := p.EnemyState{ID: 102, Kind: p.Morgrave, RoomID: "side"}
	s := p.Snapshot{Tick: 110, Lich: &k, Players: []p.PlayerState{hero}, Enemies: []p.EnemyState{boss, priest, other}}
	core := worldPosition(boss.Position, 1.3)
	g := newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
	g.wardClericHeals(s, boss, core, lichNow(s))
	if b.count == 0 {
		t.Fatal("missing actual ward cleric beam")
	}
	var near, far float32
	for i := 0; i < b.count; i++ {
		near = min(near, b.xyz[3*i])
		far = max(far, b.xyz[3*i])
	}
	if far < priest.Position.X-.8 || near > boss.Position.X+.8 {
		t.Fatal("healing beam does not connect actual endpoints", near, far)
	}
	for _, bad := range []p.EnemyState{{Kind: p.SkeletonCleric, State: "move", HealTargetID: boss.ID, RoomID: boss.RoomID}, {Kind: p.SkeletonCleric, State: "heal", HealTargetID: other.ID, RoomID: boss.RoomID}, {Kind: p.SkeletonCleric, State: "heal", HealTargetID: boss.ID, RoomID: boss.RoomID, Dead: true}, {Kind: p.SkeletonCleric, State: "heal", HealTargetID: boss.ID, RoomID: boss.RoomID, PhaseTick: 120}, {Kind: p.SkeletonCleric, State: "heal", HealTargetID: boss.ID, RoomID: boss.RoomID, PhaseTick: 50}} {
		s.Enemies[1] = bad
		g = newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
		g.wardClericHeals(s, boss, core, lichNow(s))
		if b.count != 0 {
			t.Fatal("fake/expired heal beam", bad)
		}
	}
	s.Enemies[1] = priest
	for _, target := range []p.EntityID{boss.ID, priest.ID, hero.ID} {
		if !lichSuppressHitRing(s, p.HitEffect{TargetID: target}) {
			t.Fatal("decorative contact ring in Lich fight", target)
		}
	}
	if lichSuppressHitRing(s, p.HitEffect{TargetID: other.ID}) {
		t.Fatal("changed other room's accents")
	}
	s.Lich = nil
	if lichSuppressHitRing(s, p.HitEffect{TargetID: boss.ID}) {
		t.Fatal("changed encounters without Lich")
	}
}

// Normal game render of real server events in both modes. Keep these
// captures separate from the broader actual encounter tape so regressions
// can run without exporting dozens of images on every build.
func TestLichVFXFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" || os.Getenv("DUNGEONFORGE_LICH_VFX") != "1" {
		t.Skip("requires GPU preview flag")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(1100, 680, "DungeonForge • Lich VFX")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	required := []map[string]bool{{"curse-cue": false, "curse-impact": false, "bolts": false, "teleport": false, "grasp-cue": false, "grasp-lunge": false}, {"ward": false, "heal": false, "drain": false, "summon": false, "raise": false, "thread-cue": false, "thread-active": false, "thread-sweep": false}, {"collapse-cue": false, "collapse-active": false, "reap": false, "reap-front": false, "reap-outer": false, "prison": false, "prison-track": false, "prison-lock": false, "grasp-lunge": false}}
	for phase := 1; phase <= 3; phase++ {
		w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
		if err != nil {
			t.Fatal(err)
		}
		w.EnableTraining("off")
		class := p.Guardian
		if phase == 2 {
			class = p.Ranger
		}
		if err = w.AddPlayer(1, "Ariadne", class); err != nil {
			t.Fatal(err)
		}
		for _, a := range []p.Action{{Kind: p.ActionTraining, Epoch: 1, Sequence: 1, Command: "immortal"}, {Kind: p.ActionTraining, Epoch: 1, Sequence: 2, Command: "lich", Choice: phase}} {
			if err = w.ApplyAction(1, a); err != nil {
				t.Fatal(err)
			}
		}
		r := New()
		d, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r.InstallMap(1, d)
		r.Run.Mode = "training"
		r.Run.Seed = 15
		r.distance = 19
		hero := w.Players[1]
		mid := w.Dungeon.Room("lich").Bounds.Center()
		var seq uint32
		seen := required[phase-1]
		remain := len(seen)
		for n := 0; n < 2400 && remain > 0; n++ {
			seq++
			previous := w.Snapshot()
			delta, aim := mid.Sub(hero.Position), mid.Sub(hero.Position).Normalize()
			move := p.Vec2{}
			if previous.Lich != nil {
				for _, e := range previous.Enemies {
					if e.ID == previous.Lich.ID && !e.Dead {
						delta = e.Position.Sub(hero.Position)
						aim = delta.Normalize()
					}
				}
			}
			if delta.Length() > 5 {
				move = delta.Normalize()
			}
			// Actual ranger arrows break the ward, then kill a servant
			// to demonstrate resurrection, just as a real party does.
			var focus *p.EnemyState
			if phase == 2 && seen["ward"] {
				for i := range previous.Enemies {
					e := &previous.Enemies[i]
					if e.Dead || e.Kind != p.LichCrystal {
						continue
					}
					if focus == nil || e.ID < focus.ID {
						focus = e
					}
				}
				if focus == nil && seen["summon"] && !seen["raise"] {
					for i := range previous.Enemies {
						e := &previous.Enemies[i]
						if e.Dead || e.Kind != p.SkeletonWarrior {
							continue
						}
						if focus == nil || e.ID < focus.ID {
							focus = e
						}
					}
				}
			}
			if focus != nil {
				delta = focus.Position.Sub(hero.Position)
				aim = delta.Normalize()
				move = p.Vec2{}
				if delta.Length() > 3.5 {
					move = aim
				}
			}
			if err = w.ApplyInput(1, p.Input{Epoch: previous.Training.Epoch, Sequence: seq, Move: move, Aim: aim}); err != nil {
				t.Fatal(err)
			}
			if focus != nil && delta.Length() <= 5 && hero.AttackCooldown <= 0 {
				_ = w.ApplyAction(1, p.Action{Kind: p.ActionAttack, Epoch: previous.Training.Epoch, Sequence: hero.LastActionSequence + 1})
			}
			w.Step(config.FixedDelta)
			s := w.Snapshot()
			s.RunID = 1
			k := s.Lich
			if k == nil {
				continue
			}
			var name string
			if h := k.Hand; h != nil && len(k.Hands) >= 2 {
				if s.Tick == h.Start+(h.Release-h.Start)*3/4 {
					name = "grasp-cue"
				}
				if s.Tick == h.Release+(h.Finish-h.Release)/2 {
					name = "grasp-lunge"
				}
			}
			if k.Action == p.LichPrisonCast && k.PrisonLock > k.Start {
				if s.Tick == k.Start+(k.PrisonLock-k.Start)/2 {
					name = "prison-track"
				}
				if s.Tick == k.PrisonLock+5 {
					name = "prison-lock"
				}
			}
			if thread := k.Thread; thread != nil {
				if s.Tick == thread.Start+(thread.Active-thread.Start)*3/4 {
					name = "thread-cue"
				}
				if s.Tick == thread.Active+6 {
					name = "thread-active"
				}
				if s.Tick == thread.Active+(thread.End-thread.Active)*2/3 {
					name = "thread-sweep"
				}
			}
			if k.Action != p.LichIdle && k.Action != p.LichRecover && k.End > s.Tick && s.Tick >= k.Start+(k.End-k.Start)*2/3 {
				switch k.Action {
				case p.LichCurse:
					name = "curse-cue"
				case p.LichTeleport:
					name = "teleport"
				case p.LichDrain:
					name = "drain"
				case p.LichSummon:
					name = "summon"
				case p.LichRaise:
					name = "raise"
				case p.LichCollapse:
					name = "collapse-cue"
				case p.LichReap:
					name = "reap"
				}
			}
			if k.Action == p.LichRecover && k.Contact != 0 && s.Tick-k.Contact == 3 && k.LastAction == p.LichCurse {
				name = "curse-impact"
			}
			for _, q := range s.Projectiles {
				if done, needed := seen["bolts"]; q.Kind == p.LichBolt && q.Position.Distance(q.SpawnPosition) > 1.1 && needed && !done {
					name = "bolts"
					break
				}
			}
			if done, needed := seen["ward"]; k.Immune && needed && !done {
				name = "ward"
			}
			for _, e := range s.Enemies {
				if done, needed := seen["heal"]; needed && !done && lichWardHeal(s, e) {
					name = "heal"
					break
				}
			}
			for _, e := range s.Enemies {
				if done, needed := seen["prison"]; e.Kind == p.LichPrison && !e.Dead && needed && !done {
					name = "prison"
					break
				}
			}
			for _, z := range k.Zones {
				if z.Kind == p.LichReap && s.Tick >= z.Impact {
					if done, needed := seen["reap-front"]; needed && !done && s.Tick == z.Impact+config.LichReapWaveTicks/2 {
						name = "reap-front"
						break
					}
					if done, needed := seen["reap-outer"]; needed && !done && s.Tick == z.Impact+config.LichReapWaveTicks-3 {
						name = "reap-outer"
						break
					}
				}
				if done, needed := seen["collapse-active"]; z.Kind == p.LichCollapse && s.Tick >= z.Impact+4 && needed && !done {
					name = "collapse-active"
					break
				}
			}
			if done, needed := seen[name]; name == "" || !needed || done {
				continue
			}
			for range 2 {
				r.cameraInitialized = false
				r.UpdateCamera(s, 1, 1)
				r.Draw(s, 1, hero.Position, nil, func() { captureMenuSize(t, fmt.Sprintf("lich-phase%d-%s-%s", phase, name, r.Mode()), 1100, 680) }, "")
				r.ToggleMode("")
			}
			if name == "grasp-lunge" {
				t.Logf("phase %d actual simultaneous hands=%d", phase, len(k.Hands))
			}
			seen[name] = true
			remain--
		}
		r.Close()
		if remain != 0 {
			t.Fatalf("phase %d incomplete VFX tape: %+v", phase, seen)
		}
	}
}

// The luminous scythe ridge follows the same fractional-time radius as the
// simulation. Neither windup nor trailing echo can imply early damage at
// the outer edge. Real props cut the rays; no stuck ring along a wall.
func TestLichReapMovingFront46c(t *testing.T) {
	d, camera, boss := lichFXFixture()
	var b kingWakeFX
	z := p.LichZone{Kind: p.LichReap, Position: p.Vec2{}, Radius: config.LichReapRadius, Start: 60, Impact: 86, End: 86 + config.LichReapWaveTicks + config.LichReapWaveFade}
	for _, age := range []float64{2.25, 8.5, 12.75, 19.5, 21.99, 22, 23.5} {
		g := newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
		g.zone(z, float64(z.Impact)+age)
		front := config.LichReapFront(age)
		if b.count == 0 || b.count > kingWakeVertices || g.batches != 0 {
			t.Fatal("invalid wave geometry", age, b.count, g.batches)
		}
		var outer, height float32
		bright := false
		for i := 0; i < b.count; i++ {
			q := p.Vec2{X: b.xyz[3*i], Y: b.xyz[3*i+2]}
			rad := q.Distance(z.Position)
			if rad > front+config.LichReapWaveHalfWidth+.16 {
				t.Fatal("wave geometry outran damage front", age, rad, front)
			}
			height = max(height, b.xyz[3*i+1])
			if b.rgba[4*i+3] > 160 {
				outer = max(outer, rad)
				if rad > front+.025 {
					t.Fatal("bright blade got ahead", age, rad, front)
				}
				bright = true
			}
		}
		if age <= 22 && (!bright || outer < front-.025 || height < 1.6) {
			t.Fatal("missing continuous visible scythe front", age, outer, front, height)
		}
	}
	// Thin wall/prop exactly clips a straight +X ray. The opposite side
	// remains live. Compare each actual mesh vertex against ray reach.
	d.Props = []dungeon.Prop{{Position: p.Vec2{X: 3.0}, Half: p.Vec2{X: .08, Y: 1.75}}}
	g := newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
	g.zone(z, float64(z.Impact)+15)
	if b.count == 0 {
		t.Fatal("prop incorrectly erased all wave sectors")
	}
	farLeft := false
	for i := 0; i < b.count; i++ {
		q := p.Vec2{X: b.xyz[3*i], Y: b.xyz[3*i+2]}
		if q.X > 3 && q.Y > -.9 && q.Y < .9 {
			t.Fatal("wave passed through blocking prop", q)
		}
		if q.X < -5.8 && b.rgba[4*i+3] > 160 {
			farLeft = true
		}
	}
	if !farLeft {
		t.Fatal("unoccluded attack front not visible")
	}
	g = newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
	g.zone(z, float64(z.End))
	if b.count != 0 {
		t.Fatal("wave lingered after expiry")
	}
	if a := testing.AllocsPerRun(30, func() {
		g := newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
		g.zone(z, float64(z.Impact)+15)
	}); a != 0 {
		t.Fatal("moving Reap allocates per frame", a)
	}
}
