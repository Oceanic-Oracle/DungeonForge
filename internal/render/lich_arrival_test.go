package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	"os"
	"runtime"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestLichArrivalFogClockAndVisibility47(t *testing.T) {
	d, err := dungeon.TrainingLayout(15).NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	room := d.Room("lich")
	room.Visited = false
	s := p.Snapshot{Tick: 120, Rooms: []p.RoomState{{ID: room.ID, State: dungeon.RoomIdle, Boss: p.Lich}}}
	if _, ok := lichArrivalRoom(d, s); ok {
		t.Fatal("undiscovered arena leaked purple fog")
	}
	room.Visited, s.Rooms[0].Visited = true, true
	intro, ok := lichArrivalRoom(d, s)
	if !ok || intro.phase != 0 {
		t.Fatal("discovered pending arena has no quiet fog", intro)
	}
	origin := room.Bounds.Center()
	k := p.LichState{ID: 5, Phase: 1, Action: p.LichIntro, Start: 120, End: 120 + config.LichIntroTicks, IntroStart: 120, IntroEnd: 120 + config.LichIntroTicks, Origin: origin, Direction: p.Vec2{Y: 1}}
	e := p.EnemyState{ID: 5, Kind: p.Lich, RoomID: room.ID, State: p.Emerging, Position: origin, Aim: origin.Add(p.Vec2{Y: 1})}
	s.Lich = &k
	s.Enemies = []p.EnemyState{e}
	s.Rooms[0].State = dungeon.RoomActive
	var avg [3]float32
	for j, u := range []float32{0, .47, .60} {
		for i := 0; i < 36; i++ {
			m := arrivalCurrent(room.Bounds, origin, 6, 6, i, 15, 4, u, .5)
			xz := p.Vec2{X: m.center.X, Y: m.center.Z}
			avg[j] += xz.Distance(origin)
			if !room.Bounds.Contains(xz) || m.opacity <= 0 || m.width <= 0 {
				t.Fatal("mist left room or lost shape", u, i, m)
			}
			if again := arrivalCurrent(room.Bounds, origin, 6, 6, i, 15, 4, u, .5); again != m {
				t.Fatal("fog is not deterministic", u, i)
			}
		}
	}
	if avg[1] >= avg[0]*.85 || avg[2] >= avg[0]*.24 {
		t.Fatal("room haze did not actually converge", avg)
	}
	if arrivalSphereOpacity(.63) < .99 || arrivalSphereOpacity(.74) < .99 || arrivalSphereRadius(.63) < 1.25 || arrivalSphereOpacity(.81) != 0 {
		t.Fatal("sphere not held clearly before burst or residue afterwards")
	}
	for i := 0; i < 32; i++ {
		earlier := arrivalBurstCurrent(origin, i, 15, 4, .18, .9)
		later := arrivalBurstCurrent(origin, i, 15, 4.2, .62, .9)
		distance := func(m arrivalSmoke) float32 { return p.Vec2{X: m.center.X, Y: m.center.Z}.Distance(origin) }
		if distance(later) <= distance(earlier)+1.4 {
			t.Fatal("burst streamer did not scatter outward", i, earlier, later)
		}
	}
	// Body is fully hidden throughout gathering/hold and appears only
	// when the same normalized clock reaches the harmless visual burst.
	for _, u := range []float32{.1, .4, .56, .63, .74, lichArrivalBurst - .001} {
		s.SwarmTick = float64(k.IntroStart) + float64(u)*config.LichIntroTicks
		if lichArrivalOpacity(s) != 0 {
			t.Fatal("early ghost body", u)
		}
	}
	s.SwarmTick = float64(k.IntroStart) + float64(lichArrivalBurst+.03)*config.LichIntroTicks
	if lichArrivalOpacity(s) < .99 {
		t.Fatal("burst did not immediately reveal Lich")
	}
	reveal := lichBaseGesture(s)
	s.SwarmTick = float64(k.IntroStart) + .855*config.LichIntroTicks
	peak := lichBaseGesture(s)
	if peak.hover < reveal.hover+.3 || peak.free.X-peak.staff.X < 1.8 {
		t.Fatal("Lich should rise and open both arms after becoming visible")
	}
	for _, fps := range []float64{30, 60, 120, 144} {
		var prevAlpha float32
		for tick := float64(k.IntroStart); tick <= float64(k.IntroEnd); tick += p.TickRate / fps {
			s.SwarmTick = tick
			a := lichArrivalOpacity(s)
			pose := buildLichPose(e, s)
			if (tick < float64(k.IntroStart)+float64(lichArrivalBurst)*config.LichIntroTicks && a > 0) || a < prevAlpha {
				t.Fatal("materialization faded backwards", fps, tick, a, prevAlpha)
			}
			s.SwarmTick = tick + .001
			b := lichArrivalOpacity(s)
			next := buildLichPose(e, s)
			if abs32(a-b) > .001 || rl.Vector3Distance(pose.wrist[0], next.wrist[0]) > .003 || rl.Vector3Distance(pose.wrist[1], next.wrist[1]) > .003 {
				t.Fatal("intro stepped at sub-frame", fps, tick, a, b)
			}
			prevAlpha = a
		}
	}
	s.SwarmTick = float64(k.IntroEnd)
	endPose := buildLichPose(e, s)
	if lichArrivalOpacity(s) != 1 {
		t.Fatal("boss not fully opaque at reveal")
	}
	if _, ok := lichArrivalRoom(d, s); ok {
		t.Fatal("stale arrival haze after real reveal")
	}
	k.Action, k.Start, k.End = p.LichIdle, k.IntroEnd, k.IntroEnd+config.LichRevealPause
	e.State = ""
	rest := buildLichPose(e, s)
	if rl.Vector3Distance(endPose.wrist[0], rest.wrist[0]) > .0001 || rl.Vector3Distance(endPose.wrist[1], rest.wrist[1]) > .0001 || endPose.root != rest.root {
		t.Fatal("intro materialized into a different held stance")
	}
	cam := rl.Camera3D{Position: v3(origin.X+5, 16, origin.Y+13), Target: worldPosition(origin, 0), Up: v3(0, 1, 0), Fovy: 43}
	for _, u := range []float32{0, .34, .5, .66, .75, .77, .855, .87, 1} {
		frame := arrivalRoom{room: room, origin: origin, phase: u}
		now := float64(k.IntroStart) + float64(u)*config.LichIntroTicks
		g := newLichSpellMesh(&kingWakeFX{}, cam, d, room.ID, origin, false)
		g.arrivalSparks(frame, float32(now/p.TickRate))
		g.flush()
		if g.batches > 3 || (u == 1) != (g.vertices == 0) {
			t.Fatal("unexpected spark lifetime or batch count", u, g.vertices, g.batches)
		}
		g = newLichSpellMesh(&kingWakeFX{}, cam, d, room.ID, origin, false)
		seconds := float32(now / p.TickRate)
		g.arrivalSpirits(frame, seconds)
		g.arrivalFragments(frame, seconds)
		g.arrivalSoulPillars(frame, seconds)
		g.flush()
		if g.batches > 6 || (u == 0 || u == 1 || u == .75) && g.vertices != 0 {
			t.Fatal("unexpected apparition lifetime or batch count", u, g.vertices, g.batches)
		}
		if (u == .34 || u == .855) && g.vertices < 1000 {
			t.Fatal("missing spirits or soul pillars", u, g.vertices)
		}
		// A driver without the arrival shader still needs the full mesh.
		g = newLichSpellMesh(&kingWakeFX{}, cam, d, room.ID, origin, false)
		g.arrivalMist(frame, now)
		g.flush()
		if u < 1 && (g.vertices < 1000 || g.batches > 16) {
			t.Fatal("mist should be room-filling and bounded", u, g.vertices, g.batches)
		}
		if u == 1 && g.vertices != 0 {
			t.Fatal("leftover geometry after intro", g.vertices)
		}
	}
}

// Real training entrance, ordinary server steps and player motion, real
// renderer. Neither the boss nor the fog uses handcrafted appearance
// snapshots. Capture from the standard gameplay camera in both modes.
func TestLichArrivalActualFrames47(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" || os.Getenv("DUNGEONFORGE_LICH_ARRIVAL") != "1" {
		t.Skip("requires GPU preview flag")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	const width, height = 1280, 720
	rl.InitWindow(width, height, "DungeonForge / materializing Lich")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Ariadne", p.Guardian); err != nil {
		t.Fatal(err)
	}
	if err = w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Epoch: 1, Sequence: 1, Command: "lich", Choice: 1}); err != nil {
		t.Fatal(err)
	}
	w.Step(config.FixedDelta)
	s := w.Snapshot()
	if s.Lich == nil || s.Lich.Action != p.LichIntro {
		t.Fatal("training entrance skipped appearance", s.Lich)
	}
	start := s.Lich.IntroStart
	r := New()
	defer r.Close()
	if r.lichArrival.shader.ID == 0 {
		t.Fatal("lich arrival shader failed to compile")
	}
	d, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, d)
	r.Run.Mode = "training"
	r.Run.Seed = 15
	var seq uint32
	for _, offset := range []uint64{0, 14, 38, 53, 64, 70, 72, 74, 78, 82, 88, 96} {
		for w.Tick < start+offset {
			hero := w.Players[1]
			old := w.Snapshot()
			delta := old.Lich.Origin.Sub(hero.Position)
			move := p.Vec2{}
			if delta.Length() > 5 {
				move = delta.Normalize()
			}
			seq++
			if err := w.ApplyInput(1, p.Input{Epoch: old.Training.Epoch, Sequence: seq, Move: move, Aim: delta.Normalize()}); err != nil {
				t.Fatal(err)
			}
			w.Step(config.FixedDelta)
		}
		s = w.Snapshot()
		s.RunID = 1
		s.SwarmTick = float64(s.Tick)
		if offset < config.LichIntroTicks && s.Lich.Action != p.LichIntro {
			t.Fatal("real cast started before reveal", offset, s.Lich)
		}
		for range 2 {
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			r.Draw(s, 1, w.Players[1].Position, nil, func() { captureMenuSize(t, fmt.Sprintf("lich-arrival-%03d-%s", offset, r.Mode()), width, height) }, "")
			r.ToggleMode("")
		}
	}
}
