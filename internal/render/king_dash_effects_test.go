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

func TestKingWakeGeometry(t *testing.T) {
	// Run alongside a nearby wall. The width of the soft translucent
	// filaments stays inside the actual room and the traversed centreline.
	box := dungeon.Rect{Min: p.Vec2{X: -3, Y: -3}, Max: p.Vec2{X: 12, Y: .4}}
	d := &dungeon.Dungeon{Rooms: []*dungeon.Room{{ID: "hall", Bounds: box}}}
	k := p.KingState{ID: 99, Phase: 2, Action: p.Pounce, Pass: 1, Start: 40, End: 51, RunOrigin: p.Vec2{Y: .15}, RunLength: 11, Direction: p.Vec2{X: 1}}
	e := p.EnemyState{ID: k.ID, Kind: p.Morgrave, Position: p.Vec2{X: 4.7, Y: .15}, Velocity: p.Vec2{X: 30}, RoomID: "hall"}
	s := p.Snapshot{King: &k, Tick: 45}
	c := rl.NewCamera3D(v3(4, 8, 7), v3(2, 0, 0), v3(0, 1, 0), 45, rl.CameraPerspective)
	var b kingWakeFX
	f, ok := kingWakeFrame(s, e, d, c)
	if !ok {
		t.Fatal("no moving leg")
	}
	b.animate(f)
	if f.length > 3.451 || b.count < 500 || b.count >= kingWakeVertices || b.count%3 != 0 {
		t.Fatal("unexpected wake budget or length", f.length, b.count)
	}
	transparent, bright := 0, 0
	for i := 0; i < b.count; i++ {
		q := p.Vec2{X: b.xyz[i*3], Y: b.xyz[i*3+2]}
		if !box.Contains(q) || q.X > e.Position.X+.001 || q.X < k.RunOrigin.X-.001 || b.xyz[i*3+1] < 0 {
			t.Fatalf("ahead of the dash or outside room: %v", q)
		}
		a := b.rgba[i*4+3]
		if a == 0 {
			transparent++
		}
		if a >= 100 {
			bright++
		}
	}
	if transparent == 0 || bright == 0 {
		t.Fatal("missing transparent feather/core", transparent, bright)
	}
	if a := testing.AllocsPerRun(30, func() { b.animate(f) }); a != 0 {
		t.Fatal("per-frame heap work", a)
	}
	k.Pass++
	k.RunOrigin = e.Position
	k.Direction = p.Vec2{X: -1}
	e.Velocity = p.Vec2{X: -35}
	if _, ok = kingWakeFrame(s, e, d, c); ok {
		t.Fatal("old wake crossed into reversal")
	}
	e.Position.X -= .8
	f, ok = kingWakeFrame(s, e, d, c)
	if !ok {
		t.Fatal("missing first motion after turn")
	}
	b.animate(f)
	for i := 0; i < b.count; i++ {
		if x := b.xyz[3*i]; x < e.Position.X-.001 || x > k.RunOrigin.X+.001 {
			t.Fatal("new wake extended beyond reversal", x)
		}
	}
	k.Phase = 1
	if _, ok = kingWakeFrame(s, e, d, c); ok {
		t.Fatal("phase one drew dash")
	}
	k.Phase = 2
	k.Action = p.Roar
	if _, ok = kingWakeFrame(s, e, d, c); ok {
		t.Fatal("roar drew dash")
	}
}

// Real phase-II movement and the normal gameplay camera in both modes.
// Force only the HP threshold to reach the new shuttle sooner; all dash
// directions, positions and room clipping are selected by simulation.
func TestKingWakeRoleContrast(t *testing.T) {
	k := p.KingState{ID: 99, Phase: 2, Action: p.Pounce, Pass: 1, RunOrigin: p.Vec2{}, RunLength: 11, Direction: p.Vec2{X: 1}}
	e := p.EnemyState{ID: 99, Kind: p.Morgrave, Position: p.Vec2{X: 5}, Velocity: p.Vec2{X: 30}}
	s := p.Snapshot{King: &k}
	c := rl.NewCamera3D(v3(4, 8, 7), v3(1, 0, 1), v3(0, 1, 0), 45, rl.CameraPerspective)
	f, ok := kingWakeFrame(s, e, nil, c)
	if !ok || f.harmless {
		t.Fatal("first damaging pass incorrectly marked safe")
	}
	k.Pass = config.KingPounceCount
	end, ok := kingWakeFrame(s, e, nil, c)
	if !ok || !end.harmless {
		t.Fatal("final braked return lacks harmless look")
	}
	k.Pass = config.KingPounceCount + 1
	k.LastAction = p.Exposed
	departure, ok := kingWakeFrame(s, e, nil, c)
	if !ok || !departure.harmless {
		t.Fatal("harmless breakaway lacks harmless look")
	}
	k.Pass++
	k.LastAction = p.Pounce
	next, ok := kingWakeFrame(s, e, nil, c)
	if !ok || next.harmless {
		t.Fatal("next attacking dash still marked harmless")
	}
	var b, muted kingWakeFX
	b.animate(f)
	same := f
	same.harmless = true
	muted.animate(same)
	if b.count != muted.count {
		t.Fatal("harmless wake changed geometry")
	}
	var bright, soft byte
	for i := 0; i < b.count; i++ {
		bright = max(bright, b.rgba[4*i+3])
		soft = max(soft, muted.rgba[4*i+3])
		for axis := 0; axis < 3; axis++ {
			if muted.xyz[i*3+axis] != b.xyz[i*3+axis] {
				t.Fatal("safe speed silhouette distorted", i, axis)
			}
		}
	}
	if soft == 0 || float32(soft) > float32(bright)*.58 || float32(soft) < float32(bright)*.47 {
		t.Fatal("safe wake should remain visible but muted", soft, bright)
	}
}

func TestMorgraveWakeFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(1100, 680, "Morgrave • spectral dash")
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
	forced := false
	seen := map[string]bool{}
	for i := 0; i < 600; i++ {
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
		if k.Action != p.Pounce {
			continue
		}
		var boss p.EnemyState
		for _, e := range s.Enemies {
			if e.ID == k.ID {
				boss = e
				break
			}
		}
		f, ok := kingWakeFrame(s, boss, r.dungeon, r.camera)
		if !ok || f.travel < 3 || boss.Position.Distance(hero.Position) > 7.8 {
			continue
		}
		name := "cross"
		if k.Pass%config.KingPounceCount == 0 {
			name = "return"
		} else if k.LastAction == p.Exposed {
			name = "departure"
		} else if (k.Pass <= config.KingPounceCount && k.Pass%2 == 0) || (k.Pass > config.KingPounceCount && k.Pass%2 != 0) {
			name = "flank"
		}
		if seen[name] {
			continue
		}
		for range 2 {
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			r.Draw(s, 1, hero.Position, nil, func() { captureMenuSize(t, fmt.Sprintf("wake-%s-%s", name, r.Mode()), 1100, 680) }, "")
			if r.kingWake.count == 0 {
				t.Fatal("renderer drew no wake", name, r.Mode())
			}
			r.ToggleMode("")
		}
		seen[name] = true
		if len(seen) == 4 {
			return
		}
	}
	t.Fatal("could not capture all dash roles", seen)
}
