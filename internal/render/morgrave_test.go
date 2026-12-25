package render

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Use ordinary training-arena entry and server ticks. The only intervention
// is crossing the HP threshold after both original phase-one blows have
// actually landed. This tape is deterministic and also runs without OpenGL.
func recordMorgrave(t *testing.T, w *simulation.World, frame func(string, p.Snapshot)) {
	t.Helper()
	h := w.Players[1]
	h.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{Y: 3})
	captured := map[string]bool{}
	for i := 0; i < 1500; i++ {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		k := s.King
		if k == nil {
			t.Fatalf("fight ended at tick %d: %v", w.Tick, captured)
		}
		age := s.Tick - k.Start
		name := ""
		switch {
		case k.Phase == 1 && k.Action == p.Approach && age == 12:
			name = "carry"
		case k.Action == p.Sweep && k.SwingSide == 1 && k.End-s.Tick == 2:
			name = "sweep"
		case k.Action == p.Sweep && k.SwingSide == -1 && k.End-s.Tick == 2:
			name = "reverse-cut"
		case k.Action == p.KingHew && k.End-s.Tick == 5:
			name = "hew"
		case k.Fracture != nil && s.Tick >= k.Fracture.Contact+7 && k.Phase == 1:
			name = "fracture"
		case k.Action == p.Roar && age == 22:
			name = "plant"
		case k.Action == p.Roar && k.End-s.Tick == 3:
			name = "cry"
		case k.LastAction == p.Roar && k.Action == p.Recover && age == 3:
			name = "stun"
		case k.Action == p.Pounce && k.Pass == 1 && age == 3:
			name = "shuttle"
		case k.Action == p.Pounce && k.Pass == 2 && age == 1:
			name = "reversal"
		case k.Action == p.Pounce && k.Pass >= 4 && k.Pass%config.KingPounceCount == 0 && age == 3:
			name = "return"
		case k.Phase == 2 && k.Action == p.Exposed && age == (k.End-k.Start)/2:
			name = "exhaustion"
		case captured["exhaustion"] && k.Phase == 2 && k.Action == p.Pounce && age == 2:
			name = "resume"
		case k.Action == p.KingLeap && age == config.KingLeapWindup/2:
			name = "leap-cue"
		case k.Action == p.KingLeap && age == config.KingLeapWindup+config.KingLeapAir/2:
			name = "leap-air"
		case k.LeapImpact != nil && s.Tick == k.LeapImpact.Contact+3:
			name = "leap-land"
		}
		if name != "" && !captured[name] {
			frame(name, s)
			captured[name] = true
		}
		if captured["sweep"] && captured["reverse-cut"] && captured["hew"] && captured["fracture"] && k.Phase == 1 && k.Action == p.Recover {
			w.Enemies[k.ID].HP = .49 * w.Enemies[k.ID].MaxHP
		}
		if len(captured) == 16 {
			return
		}
	}
	t.Fatal("incomplete encounter tape", captured)
}
func morgraveTraining(t *testing.T) *simulation.World {
	t.Helper()
	w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Ariadne", p.Guardian); err != nil {
		t.Fatal(err)
	}
	return w
}
func TestMorgravePoseTape(t *testing.T) {
	w := morgraveTraining(t)
	recordMorgrave(t, w, func(name string, s p.Snapshot) {
		t.Log(name, s.Tick, s.King.Action)
		pose := kingPose(s)
		if rl.Vector3LengthSqr(pose.axis) < .99 {
			t.Fatal("invalid pose", name)
		}
	})
}
func TestMorgraveFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Morgrave")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	w := morgraveTraining(t)
	r := New()
	defer r.Close()
	m, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, m)
	r.Run.Mode, r.Run.Seed = "training", 15
	var reel []kingShot
	recordMorgrave(t, w, func(name string, s p.Snapshot) {
		s.RunID = 1
		reel = append(reel, kingShot{s.Tick, name})
		for _, size := range [][2]int{{800, 540}, {1280, 720}} {
			rl.SetWindowSize(size[0], size[1])
			rl.PollInputEvents()
			if size[0] == 1280 {
				SetLanguage("ru")
			} else {
				SetLanguage("en")
			}
			for range 2 {
				r.cameraInitialized = false
				r.UpdateCamera(s, 1, 1)
				r.Draw(s, 1, w.Players[1].Position, nil, func() {
					captureMenuSize(t, fmt.Sprintf("king-%d-%s-%s", size[0], name, r.Mode()), size[0], size[1])
				}, "")
				r.ToggleMode("")
			}
		}
	})
	if dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); dir != "" {
		writeKingReplay(t, dir, "morgrave", reel)
	}
}

// Optional silent motion preview. Sample the live network interpolation clock
// four times per two-tick server snapshot (60 fps), rather than recording
// 15 Hz positions. Encode PNGs externally if desired.
func TestMorgraveMotionPreview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_MORGRAVE_MOTION")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL and export path")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(960, 540, "Morgrave motion")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	w := morgraveTraining(t)
	r := New()
	defer r.Close()
	m, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, m)
	r.Run.Mode, r.Run.Seed = "training", 15
	h := w.Players[1]
	h.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{Y: 3})
	if err = os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	short := os.Getenv("DUNGEONFORGE_MORGRAVE_SHORT") == "1"
	n := 0
	interp := view.NewInterpolator()
	epoch := time.Unix(100, 0)
	var finalAt, firstSwing uint64
	var firstSeries, resting bool
	var firstCutStart uint64
	seriesDone := false
	for i := 0; i < 850; i++ {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		if s.King == nil {
			t.Fatal("fight ended", w.Tick)
		}
		k := s.King
		// Record the two actual strikes and the recovery after them; only
		// force the threshold once that full phase-one sequence finishes.
		if k.Phase == 1 && k.Action == p.Sweep {
			if firstSwing == 0 {
				firstSwing, firstCutStart = s.Tick, k.Start
			}
			if k.Start != firstCutStart {
				firstSeries = true
			}
		}
		if k.Phase == 1 && firstSeries && k.Action == p.Recover && k.LastAction == p.Sweep && s.Tick >= k.End-1 && !seriesDone {
			seriesDone = true
			w.Enemies[k.ID].HP = .16 * w.Enemies[k.ID].MaxHP
		}
		// Show a real player counterattack during the window, using normal
		// movement, cooldowns and ApplyAction; never fake a landed hit.
		h.Input.Move = p.Vec2{}
		h.InputAge = 0
		if k.Phase == 2 && k.Action == p.Exposed {
			resting = true
			boss := w.Enemies[k.ID]
			gap := boss.Position.Sub(h.Position)
			if gap.Length() > 2.0 {
				h.Input.Move = gap.Normalize()
			}
			h.Input.Aim, h.Aim = gap.Normalize(), gap.Normalize()
			if h.AttackCooldown <= 0 && gap.Length() <= 2.4 && k.End-s.Tick >= 10 {
				if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Sequence: h.LastActionSequence + 1, Epoch: s.Training.Epoch}); err != nil {
					t.Fatalf("training counterattack: %v", err)
				}
			}
		}
		if resting && k.Action == p.Pounce && finalAt == 0 {
			finalAt = s.Tick
		}

		if i%2 == 0 {
			now := epoch.Add(time.Duration(float64(s.Tick) * float64(time.Second) / float64(p.TickRate)))
			interp.Add(s, now)
			// Short review: two cuts with recovery, then the dash series,
			// exhaustion, and restart. The only omitted scene is the roar.
			capture := !short || (firstSwing != 0 && k.Phase == 1) || (k.Phase == 2 && (k.Action == p.Pounce || k.Action == p.Exposed))
			for f := 0; capture && f < 4; f++ {
				sample := interp.Sample(1, now.Add(time.Duration(f)*time.Second/60))
				r.UpdateCamera(sample, 1, 1.0/60)
				r.Draw(sample, 1, h.Position, nil, func() {
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					if !rl.ExportImage(*im, fmt.Sprintf("%s/morgrave-%04d.png", dir, n)) {
						t.Fatal("export failed", n)
					}
				}, "")
				n++
			}
		}
		if finalAt != 0 && s.Tick >= finalAt+10 {
			t.Logf("%d 60fps interpolated frames", n)
			return
		}
	}
	t.Fatal("missing dash series, exhaustion or restart in tape")
}

// A concise 60fps tape of the two new 44i mechanics. Show the real braking
// leg, its recovery and the next burst's rare leap. Only the phase threshold
// is forced; no invented position, pose, velocity, contact or VFX frames.
func TestMorgraveNewSkillMotionPreview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_MORGRAVE_MOTION")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL and export path")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(960, 540, "Morgrave 44i — brake and leap")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	w := morgraveTraining(t)
	r := New()
	defer r.Close()
	m, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, m)
	r.Run.Mode, r.Run.Seed = "training", 15
	h := w.Players[1]
	h.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{Y: 3})
	if err = os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	interp := view.NewInterpolator()
	epoch := time.Unix(100, 0)
	n := 0
	var landed uint64
	began := false
	forced := false
	for i := 0; i < 1200; i++ {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		k := s.King
		if k == nil {
			t.Fatal("fight ended", w.Tick)
		}
		if i >= 45 && !forced {
			w.Enemies[k.ID].HP = .45 * w.Enemies[k.ID].MaxHP
			forced = true
		}
		// Use a normal-health phase-II example so the viewer can see all
		// of the intentionally late braking and the full rare leap cue.
		if k.Action == p.Pounce && k.Pass == 3 {
			began = true
		}
		if k.LeapImpact != nil && landed == 0 {
			landed = k.LeapImpact.Contact
		}
		if i%2 == 0 {
			now := epoch.Add(time.Duration(float64(s.Tick) * float64(time.Second) / float64(p.TickRate)))
			interp.Add(s, now)
			for f := 0; began && f < 4; f++ {
				sample := interp.Sample(1, now.Add(time.Duration(f)*time.Second/60))
				r.UpdateCamera(sample, 1, 1.0/60)
				r.Draw(sample, 1, h.Position, nil, func() {
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					if !rl.ExportImage(*im, fmt.Sprintf("%s/morgrave-%04d.png", dir, n)) {
						t.Fatal("export failed", n)
					}
				}, "")
				n++
			}
		}
		if landed != 0 && s.Tick >= landed+19 {
			t.Logf("%d 60fps frames, landed at tick %d", n, landed)
			return
		}
	}
	t.Fatal("missing brake/leap", n, landed)
}
