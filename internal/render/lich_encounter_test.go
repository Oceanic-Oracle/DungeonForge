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

// Capture real server casts using the same presets, input and renderer that
// the player uses. No handcrafted cast, zone or effect snapshot.
func TestLichEncounterFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" || os.Getenv("DUNGEONFORGE_LICH_ENCOUNTER") != "1" {
		t.Skip("requires OpenGL capture flag")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(1280, 720, "DungeonForge — Lich")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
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
		for _, action := range []p.Action{
			{Kind: p.ActionTraining, Epoch: 1, Sequence: 1, Command: "immortal"},
			{Kind: p.ActionTraining, Epoch: 1, Sequence: 2, Command: "lich", Choice: phase},
		} {
			if err = w.ApplyAction(1, action); err != nil {
				t.Fatal(err)
			}
		}
		r := New()
		d, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r.InstallMap(1, d)
		r.Run.Mode, r.Run.Seed = "training", 15
		r.distance = 20
		h := w.Players[1]
		mid := w.Dungeon.Room("lich").Bounds.Center()
		var seq uint32
		captured := map[p.LichAction]bool{}
		impacts := map[p.LichAction]bool{}
		healCaptured := false
		volleyStarts := map[uint64]bool{}
		waveFrames := map[string]bool{}
		uniqueFrames := map[string]bool{}
		epoch := time.Unix(100, 0)
		interp := view.NewInterpolator()
		for n := 0; n < 2400; n++ {
			seq++
			previous := w.Snapshot()
			delta, aim := mid.Sub(h.Position), mid.Sub(h.Position).Normalize()
			move := p.Vec2{}
			if previous.Lich != nil {
				for _, e := range previous.Enemies {
					if e.ID == previous.Lich.ID && !e.Dead {
						delta = e.Position.Sub(h.Position)
						aim = delta.Normalize()
					}
				}
			}
			if delta.Length() > 5 {
				move = delta.Normalize()
			}
			// Phase II drain is intentionally blocked by living ward
			// crystals. Let the actual ward clerics begin a heal, then
			// destroy them and crystals with actual ranger arrows;
			// after that kill one servant to demonstrate the raise cast.
			var focus *p.EnemyState
			if phase == 2 && impacts[p.LichCrystals] && healCaptured {
				// Priests are the priority before the wards. Don't
				// target the Lich by mistake and skip the phase.
				for _, kind := range []p.EnemyKind{p.SkeletonCleric, p.LichCrystal} {
					for i := range previous.Enemies {
						e := &previous.Enemies[i]
						if e.Dead || e.Kind != kind {
							continue
						}
						if focus == nil || e.ID < focus.ID {
							focus = e
						}
					}
					if focus != nil {
						break
					}
				}
				if focus == nil && impacts[p.LichSummon] && !captured[p.LichRaise] {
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
				delta = focus.Position.Sub(h.Position)
				aim = delta.Normalize()
				move = p.Vec2{}
				if delta.Length() > 3.5 {
					move = aim
				}
			}
			if err = w.ApplyInput(1, p.Input{Epoch: previous.Training.Epoch, Sequence: seq, Move: move, Aim: aim}); err != nil {
				t.Fatal(err)
			}
			if focus != nil && delta.Length() <= 5 && h.AttackCooldown <= 0 {
				// Rejected while feared/stunned, as with real input.
				_ = w.ApplyAction(1, p.Action{Kind: p.ActionAttack, Epoch: previous.Training.Epoch, Sequence: h.LastActionSequence + 1})
			}
			w.Step(config.FixedDelta)
			s := w.Snapshot()
			s.RunID = 1
			l := s.Lich
			if l == nil {
				continue
			}
			if l.Phase != phase {
				t.Fatalf("preset %d unexpectedly advanced to %d", phase, l.Phase)
			}
			now := epoch.Add(time.Duration(float64(s.Tick) * float64(time.Second) / float64(p.TickRate)))
			interp.Add(s, now)
			name := ""
			if l.Action != p.LichIdle && l.Action != p.LichRecover && l.End > s.Tick && l.End-l.Start > 2 && s.Tick >= l.Start+(l.End-l.Start)*2/3 && !captured[l.Action] {
				captured[l.Action] = true
				name = string(l.Action) + "-cast"
			}
			if l.Action == p.LichRecover && l.LastAction != p.LichIdle && l.Contact > 0 && s.Tick >= l.Contact+3 && !impacts[l.LastAction] {
				impacts[l.LastAction] = true
				name = string(l.LastAction) + "-impact"
			}
			if phase == 2 && !healCaptured {
				for _, e := range s.Enemies {
					if !e.Dead && e.Kind == p.SkeletonCleric && e.State == "heal" && e.HealTargetID == l.ID {
						healCaptured = true
						if name == "" {
							name = "ward-cleric-heal"
						}
						break
					}
				}
			}
			if l.Action == p.LichVolley && s.Tick >= l.Start+(l.End-l.Start)*2/3 && !volleyStarts[l.Start] && len(volleyStarts) < config.LichVolleyBursts(phase) {
				volleyStarts[l.Start] = true
				if name == "" {
					name = fmt.Sprintf("volley-%d-cast", len(volleyStarts))
				}
			}
			if phase == 3 {
				for _, z := range l.Zones {
					if z.Kind != p.LichReap || s.Tick < z.Impact {
						continue
					}
					age := s.Tick - z.Impact
					for _, moment := range []struct {
						name string
						tick uint64
					}{{"reap-moving-mid", config.LichReapWaveTicks / 2}, {"reap-moving-outer", config.LichReapWaveTicks - 3}} {
						if age >= moment.tick && age < config.LichReapWaveTicks && !waveFrames[moment.name] && name == "" {
							waveFrames[moment.name] = true
							name = moment.name
						}
					}
				}
			}
			if name == "" && l.Hand != nil {
				h := l.Hand
				if s.Tick >= h.Release+(h.Finish-h.Release)/2 && s.Tick <= h.Finish && !uniqueFrames["hand-travel"] {
					uniqueFrames["hand-travel"] = true
					name = "hand-travel"
				}
			}
			if name == "" && l.Thread != nil && l.Thread.Anchor != 0 && s.Tick >= l.Thread.Active+6 && s.Tick < l.Thread.End && !uniqueFrames["thread-active"] {
				uniqueFrames["thread-active"] = true
				name = "thread-active"
			}
			if name == "" && l.Action == p.LichGlide && s.Tick >= l.Start+(l.End-l.Start)/2 && !uniqueFrames["glide-moving"] {
				for _, e := range s.Enemies {
					if e.ID == l.ID && e.Velocity.Length() > 0.1 {
						uniqueFrames["glide-moving"] = true
						name = "glide-moving"
						break
					}
				}
			}
			if name == "" {
				continue
			}
			sample := interp.Sample(1, now.Add(time.Second/30))
			r.cameraInitialized = false
			r.UpdateCamera(sample, 1, 1)
			r.Draw(sample, 1, h.Position, nil, func() { captureMenuSize(t, fmt.Sprintf("phase%d-%s-3d", phase, name), 1280, 720) }, "")
		}
		t.Logf("phase %d: server casts=%v impacts=%v ward heal=%v volleys=%d moving wave=%v new abilities=%v", phase, captured, impacts, healCaptured, len(volleyStarts), waveFrames, uniqueFrames)
		if phase == 1 && (!uniqueFrames["hand-travel"] || !uniqueFrames["glide-moving"]) {
			t.Error("missing real hand or glide")
		}
		if phase == 2 && !uniqueFrames["thread-active"] {
			t.Error("missing real activated thread")
		}
		if phase == 3 && (!waveFrames["reap-moving-mid"] || !waveFrames["reap-moving-outer"]) {
			t.Error("missing live travelling reap wave frames")
		}
		if len(volleyStarts) < config.LichVolleyBursts(phase) {
			t.Error("missing volley cast frames")
		}
		if phase == 2 && !healCaptured {
			t.Error("missing actual ward cleric heal")
		}
		for _, required := range [][]p.LichAction{{p.LichVolley, p.LichCurse, p.LichTeleport}, {p.LichCrystals, p.LichSummon, p.LichDrain, p.LichRaise}, {p.LichCollapse, p.LichReap, p.LichPrisonCast}}[phase-1] {
			if !captured[required] {
				t.Errorf("phase %d missing %s", phase, required)
			}
		}
		r.Close()
	}
}
