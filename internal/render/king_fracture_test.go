package render

import (
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestMorgraveFractureGeometry(t *testing.T) {
	d := &dungeon.Dungeon{Rooms: []*dungeon.Room{{ID: "test", Bounds: dungeon.Rect{Min: p.Vec2{X: -20, Y: -14}, Max: p.Vec2{X: 20, Y: 14}}}}}
	f := p.KingFracture{Direction: p.Vec2{X: 1}, Contact: 97}
	var fx kingFractureFX
	fx.plan.build(d, f)
	if fx.plan.nEdges < 25 || fx.plan.nStones < 10 || fx.plan.nChips < 6 {
		t.Fatalf("sparse: %d faults, %d slabs, %d chips", fx.plan.nEdges, fx.plan.nStones, fx.plan.nChips)
	}
	fx.animate(8, ModeStylized)
	low, high, far, height := float32(0), float32(0), float32(0), float32(0)
	for i := 0; i < fx.count; i++ {
		x, y, z := fx.xyz[i*3], fx.xyz[i*3+1], fx.xyz[i*3+2]
		height = max(height, y)
		far = max(far, x)
		low = min(low, z)
		high = max(high, z)
	}
	if low > -4.5 || high < 4.5 || far < 8.6 || height < .45 || fx.count > fractureVerts {
		t.Fatal("wrong footprint/height/budget", low, high, far, height, fx.count)
	}
	if a := testing.AllocsPerRun(24, func() { fx.animate(8.5, ModeVoxel) }); a != 0 {
		t.Fatal("per-frame heap work", a)
	}
	for _, age := range []float32{-1, config.KingFractureTicks, config.KingFractureTicks + 1} {
		fx.animate(age, ModeStylized)
		if fx.count != 0 {
			t.Fatal("visible outside contact lifetime", age)
		}
	}
	// The same old contact must not tunnel through blockers or leave the room.
	d.Rooms[0].Bounds.Max.X = 6
	d.Props = []dungeon.Prop{{Position: p.Vec2{X: 3, Y: 0}, Radius: .83}, {Position: p.Vec2{X: 3, Y: 2}, Half: p.Vec2{X: .51, Y: .45}, Yaw: .42}}
	fx.plan.build(d, f)
	fx.animate(8, ModeVoxel)
	if fx.count == 0 {
		t.Fatal("blocked only one side, expected undamaged flank")
	}
	env := fractureRoom{d, d.Rooms[0].ID, f.Origin, f.Direction}
	for i := 0; i < fx.count; i++ {
		v := p.Vec2{X: fx.xyz[i*3], Y: fx.xyz[i*3+2]}
		if !env.clear(v, 0) {
			t.Fatalf("vertex %d outside visible, walkable cone: %+v", i, v)
		}
	}
}

// Isolate the same two public world passes used in Renderer.Draw. At these
// instants there is no moving blade or fractured stone, so even one painted
// ground pixel is a regression. "pounce" also exercises the shared enemy
// switch, where another creature legitimately still gets an orange line.
func checkUnmarkedKingFloor(t *testing.T, r *Renderer, origin p.Vec2) {
	t.Helper()
	target := rl.LoadRenderTexture(192, 192)
	defer rl.UnloadRenderTexture(target)
	camera := rl.NewCamera3D(worldPosition(origin.Add(p.Vec2{Y: 3}), 14), worldPosition(origin, 0), rl.Vector3{Y: 1}, 45, rl.CameraPerspective)
	for _, action := range [...]p.KingAction{p.Approach, p.Sweep, p.KingHew, p.KingBash, p.Roar, p.HuntMark, p.Pounce, p.Recover, p.Exposed} {
		k := p.KingState{ID: 99, Action: action, Start: 60, End: 74, Direction: p.Vec2{X: 1}, Length: 5}
		s := p.Snapshot{Tick: 66, King: &k, Players: []p.PlayerState{{ID: 1, Position: origin}}, Enemies: []p.EnemyState{{ID: 99, Position: origin, Kind: p.Morgrave, State: "pounce", SwarmPoint: origin.Add(p.Vec2{X: 3})}}}
		if action == p.Sweep {
			s.Tick = k.Start
		}
		if action == p.Approach {
			k.End = k.Start + config.KingIntro
		}
		if action == p.Recover {
			k.LastAction = p.Roar
			k.Contact = k.Start
		}
		rl.BeginTextureMode(target)
		rl.ClearBackground(rl.Black)
		rl.BeginMode3D(camera)
		r.drawTelegraphs(s)
		r.drawKingEffects(s)
		rl.EndMode3D()
		rl.EndTextureMode()
		im := rl.LoadImageFromTexture(target.Texture)
		if im == nil {
			t.Fatal("floor test readback failed")
		}
		count := 0
		for _, pixel := range rl.LoadImageColors(im) {
			if pixel.R != 0 || pixel.G != 0 || pixel.B != 0 {
				count++
			}
		}
		rl.UnloadImage(im)
		if count != 0 {
			t.Errorf("%s in %s painted %d ground/warning pixels", action, r.Mode(), count)
		}
	}
}

// Real combat snapshots and normal game camera in both graphics modes. A
// fixed seed makes it easy to compare the anticipation, heaved plates and
// restored floor without leaving a standalone test preview in the build.
func TestMorgraveFractureFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(1100, 680, "Morgrave • fracture")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	w := morgraveTraining(t)
	h := w.Players[1]
	h.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{X: -8.7, Y: .8})
	r := New()
	defer r.Close()
	d, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, d)
	for range 2 {
		checkUnmarkedKingFloor(t, r, h.Position)
		r.ToggleMode("")
	}
	r.Run.Mode = "training"
	r.Run.Seed = 15
	var impact uint64
	seen := map[string]bool{}
	for n := 0; n < 800; n++ {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		k := s.King
		if k == nil {
			continue
		}
		label := ""
		if k.Action == p.KingHew && s.Tick+4 == k.End && impact == 0 {
			label = "prepare"
		}
		if k.Fracture != nil {
			impact = k.Fracture.Contact
			switch s.Tick - impact {
			case 8:
				label = "peak"
			case 29:
				label = "settle"
			}
		}
		if impact > 0 && s.Tick >= impact+config.KingFractureTicks {
			label = "clear"
		}
		if label == "" || seen[label] {
			continue
		}
		for range 2 {
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			r.Draw(s, 1, h.Position, nil, func() { captureMenuSize(t, "fracture-"+label+"-"+string(r.Mode()), 1100, 680) }, "")
			r.ToggleMode("")
		}
		seen[label] = true
		if len(seen) == 4 {
			return
		}
	}
	t.Fatal("missing impact snapshots", seen)
}
