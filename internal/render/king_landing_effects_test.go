package render

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestKingLandingGeometry(t *testing.T) {
	impact := p.KingImpact{Origin: p.Vec2{X: 1, Y: 1}, Direction: p.Vec2{X: .8, Y: .6}, Contact: 97}
	room := &dungeon.Room{ID: "test", Bounds: dungeon.Rect{Min: p.Vec2{X: -8, Y: -8}, Max: p.Vec2{X: 8, Y: 8}}}
	d := &dungeon.Dungeon{Rooms: []*dungeon.Room{room}}
	c := rl.NewCamera3D(v3(4, 8, 7), v3(1, 0, 1), v3(0, 1, 0), 45, rl.CameraPerspective)
	var plan landingPlan
	var stone kingFractureFX
	var dust kingWakeFX
	plan.build(d, impact)
	if plan.nFaults < 10 || plan.nPlates < 6 || plan.nChips < 10 || plan.nPuffs < 4 {
		t.Fatalf("sparse landing: %d faults, %d slabs, %d chips, %d puffs", plan.nFaults, plan.nPlates, plan.nChips, plan.nPuffs)
	}
	check := func(xyz []float32, count int, kind string) {
		t.Helper()
		g := landingGround{d, room.ID, impact.Origin}
		for i := 0; i < count; i++ {
			q := p.Vec2{X: xyz[3*i], Y: xyz[3*i+2]}
			if !g.clear(q, 0) {
				t.Fatalf("%s projection outside landing/clear ground: %v", kind, q)
			}
		}
	}
	plan.stoneMesh(&stone, 3, ModeStylized)
	plan.dustMesh(&dust, 3, c, impact.Origin)
	if stone.count == 0 || stone.count >= fractureVerts || dust.count == 0 || dust.count >= kingWakeVertices {
		t.Fatal("wrong mesh budget", stone.count, dust.count)
	}
	var height float32
	for i := 0; i < stone.count; i++ {
		height = max(height, stone.xyz[3*i+1])
	}
	if height < .45 {
		t.Fatal("landing has no lifted rubble", height)
	}
	check(stone.xyz, stone.count, "stone")
	check(dust.xyz, dust.count, "dust")
	if a := testing.AllocsPerRun(30, func() { plan.stoneMesh(&stone, 4.2, ModeVoxel); plan.dustMesh(&dust, 4.2, c, impact.Origin) }); a != 0 {
		t.Fatal("heap allocation per animation frame", a)
	}
	// Near a wall and solid furniture, no damage-colored geometry should
	// escape into an unreachable space or outlive the fixed impact event.
	room.Bounds.Max.X = 1.92
	d.Props = []dungeon.Prop{{Position: p.Vec2{X: 1.55, Y: 1.7}, Radius: .19}}
	plan.build(d, impact)
	plan.stoneMesh(&stone, 4, ModeVoxel)
	plan.dustMesh(&dust, 4, c, impact.Origin)
	if stone.count == 0 {
		t.Fatal("all rubble removed by a single blocker")
	}
	check(stone.xyz, stone.count, "clipped stone")
	check(dust.xyz, dust.count, "clipped dust")
	for _, age := range []float32{-1, config.KingLeapBurstTicks, config.KingLeapImpactTicks + 1} {
		plan.stoneMesh(&stone, age, ModeStylized)
		plan.dustMesh(&dust, age, c, impact.Origin)
		if stone.count != 0 || dust.count != 0 {
			t.Fatal("impact visible outside contact lifetime", age)
		}
	}
}

func TestKingLandingScarGeometry(t *testing.T) {
	impact := p.KingImpact{Origin: p.Vec2{X: 1, Y: 1}, Direction: p.Vec2{X: .8, Y: .6}, Contact: 97}
	room := &dungeon.Room{ID: "test", Bounds: dungeon.Rect{Min: p.Vec2{X: -8, Y: -8}, Max: p.Vec2{X: 8, Y: 8}}}
	d := &dungeon.Dungeon{Rooms: []*dungeon.Room{room}}
	camera := rl.NewCamera3D(v3(4, 8, 7), v3(1, 0, 1), v3(0, 1, 0), 45, rl.CameraPerspective)
	var plan, reconnected landingPlan
	var stone kingFractureFX
	var scar, other kingWakeFX
	plan.build(d, impact)
	reconnected.build(d, impact)
	check := func() {
		t.Helper()
		g := landingGround{d, room.ID, impact.Origin}
		for i := 0; i < scar.count; i++ {
			q := p.Vec2{X: scar.xyz[3*i], Y: scar.xyz[3*i+2]}
			if !g.clear(q, 0) || scar.xyz[3*i+1] > .32 {
				t.Fatal("scar escaped actual footprint or formed airborne rubble", q, scar.xyz[3*i+1])
			}
		}
	}
	brightest := func(b *kingWakeFX) byte {
		var a byte
		for i := 0; i < b.count; i++ {
			a = max(a, b.rgba[4*i+3])
		}
		return a
	}
	// The 20-tick burst is still gone, and the 3s physical residue is
	// independent of it. A reconnect reconstructs exactly the same scar.
	plan.stoneMesh(&stone, config.KingLeapBurstTicks, ModeStylized)
	if stone.count != 0 {
		t.Fatal("old rubble was stretched")
	}
	linger := float32(config.KingLeapImpactTicks) / 2
	plan.scarMesh(&scar, linger, ModeStylized, camera, impact.Origin)
	check()
	if scar.count == 0 || scar.count > kingWakeVertices || brightest(&scar) < 100 {
		t.Fatal("missing visible lingering mark", scar.count, brightest(&scar))
	}
	reconnected.scarMesh(&other, linger, ModeStylized, camera, impact.Origin)
	if scar.count != other.count {
		t.Fatal("reconnected scar geometry changed")
	}
	for i := 0; i < scar.count*3; i++ {
		if scar.xyz[i] != other.xyz[i] {
			t.Fatal("scar position changed after reconnect", i)
		}
	}
	for i := 0; i < scar.count*4; i++ {
		if scar.rgba[i] != other.rgba[i] {
			t.Fatal("scar color changed on reconnect", i)
		}
	}
	bright := brightest(&scar)
	plan.scarMesh(&scar, config.KingLeapImpactTicks-5, ModeStylized, camera, impact.Origin)
	if scar.count == 0 || brightest(&scar) >= bright/4 {
		t.Fatal("scar did not thaw naturally", brightest(&scar), bright)
	}
	if a := testing.AllocsPerRun(25, func() { plan.scarMesh(&scar, linger, ModeVoxel, camera, impact.Origin) }); a != 0 {
		t.Fatal("heap allocation per scar frame", a)
	}
	// During the initial burst the separate translucent layers still fit
	// the same GPU buffer; neither a later dash nor a new pose moves it.
	for age := 0; age < config.KingLeapImpactTicks; age++ {
		plan.scarMesh(&scar, float32(age), ModeVoxel, camera, impact.Origin)
		plan.appendDust(&scar, float32(age), camera, impact.Origin)
		if scar.count > kingWakeVertices {
			t.Fatal("joint scar/dust exceeds mesh budget", age, scar.count)
		}
	}
	// Keep cold geometry on the actual room floor near obstacles.
	room.Bounds.Max.X = 1.92
	d.Props = []dungeon.Prop{{Position: p.Vec2{X: 1.55, Y: 1.7}, Radius: .19}}
	plan.build(d, impact)
	plan.scarMesh(&scar, linger, ModeVoxel, camera, impact.Origin)
	if scar.count == 0 {
		t.Fatal("clipped entire mark unnecessarily")
	}
	check()
	for _, age := range []float32{-1, config.KingLeapImpactTicks, config.KingLeapImpactTicks + 1} {
		plan.scarMesh(&scar, age, ModeStylized, camera, impact.Origin)
		if scar.count != 0 {
			t.Fatal("stale/precontact scar", age)
		}
	}
}

func TestKingWakeBrakeFade(t *testing.T) {
	k := p.KingState{ID: 99, Phase: 2, Action: p.Pounce, Pass: config.KingPounceCount, RunOrigin: p.Vec2{}, RunLength: 11, Direction: p.Vec2{X: 1}}
	e := p.EnemyState{ID: 99, Kind: p.Morgrave, Position: p.Vec2{X: 8}, Velocity: p.Vec2{X: 30}}
	s := p.Snapshot{King: &k}
	c := rl.NewCamera3D(v3(4, 8, 7), v3(1, 0, 1), v3(0, 1, 0), 45, rl.CameraPerspective)
	var b kingWakeFX
	frame, ok := kingWakeFrame(s, e, nil, c)
	if !ok {
		t.Fatal("no high-speed wake")
	}
	b.animate(frame)
	var bright byte
	for i := 3; i < b.count*4; i += 4 {
		bright = max(bright, b.rgba[i])
	}
	long := frame.length
	e.Velocity.X = 8
	frame, ok = kingWakeFrame(s, e, nil, c)
	if !ok {
		t.Fatal("wake vanished too early")
	}
	b.animate(frame)
	var dim byte
	for i := 3; i < b.count*4; i += 4 {
		dim = max(dim, b.rgba[i])
	}
	if !(frame.length < long*.35 && dim < bright/2) {
		t.Fatal("not fading with speed", frame.length, long, dim, bright)
	}
	e.Velocity.X = 0
	if _, ok = kingWakeFrame(s, e, nil, c); ok {
		t.Fatal("wake extends from stopped boss")
	}
}

// Capture the real server-generated leap and landing in both renderers.
// A small sideways hero step after the target is locked keeps the impact
// and the stamping gauntlet visible instead of hiding them under the hero.
func TestMorgraveLandingFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(1100, 680, "Morgrave • landing")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	w := morgraveTraining(t)
	hero := w.Players[1]
	hero.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{Y: 3})
	r := New()
	defer r.Close()
	d, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, d)
	r.Run.Mode = "training"
	r.Run.Seed = 15
	forced, stepped := false, false
	seen := map[string]bool{}
	var impact uint64
	for i := 0; i < 1800; i++ {
		if impact == 0 {
			hero.Resources.HP = hero.Resources.MaxHP
		}
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		k := s.King
		if k == nil {
			continue
		}
		if i > 35 && !forced {
			boss := w.Enemies[k.ID]
			boss.HP = .16 * boss.MaxHP
			forced = true
		}
		var name string
		if k.Action == p.KingLeap && impact == 0 {
			age := s.Tick - k.Start
			if age == 3 && !stepped {
				hero.Position = hero.Position.Add(k.Direction.Perp().Mul(1.25))
				stepped = true
			}
			if age == 13 {
				name = "crouch"
			}
			if age == config.KingLeapWindup+config.KingLeapAir/2 {
				name = "air"
			}
		}
		if k.LeapImpact != nil {
			impact = k.LeapImpact.Contact
			switch s.Tick - impact {
			case 0:
				name = "contact"
			case 4:
				name = "peak"
			case 13:
				name = "settle"
			case config.KingLeapBurstTicks + 2:
				name = "scar-fresh"
			case config.KingLeapImpactTicks / 2:
				name = "scar-linger"
			case config.KingLeapImpactTicks - 8:
				name = "scar-fade"
			}
		}
		if impact > 0 && s.Tick >= impact+config.KingLeapImpactTicks {
			name = "clear"
		}
		if name == "" || seen[name] {
			continue
		}
		for range 2 {
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			r.Draw(s, 1, hero.Position, nil, func() { captureMenuSize(t, fmt.Sprintf("landing-%s-%s", name, r.Mode()), 1100, 680) }, "")
			r.ToggleMode("")
		}
		seen[name] = true
		if len(seen) == 9 {
			return
		}
	}
	t.Fatal("could not capture complete landing", seen)
}
