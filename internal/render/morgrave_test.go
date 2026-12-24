package render

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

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
	r := New()
	defer r.Close()
	w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Ariadne", p.Guardian); err != nil {
		t.Fatal(err)
	}
	m, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, m)
	r.Run.Mode, r.Run.Seed = "training", 15
	h := w.Players[1]
	if dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); dir != "" {
		// Record a second, side-on approach in a fresh arena. The only camera
		// input is the player's position, exactly as in the live fight.
		side, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
		if err != nil {
			t.Fatal(err)
		}
		side.EnableTraining("off")
		if err = side.AddPlayer(1, h.Name, h.Class); err != nil {
			t.Fatal(err)
		}
		side.Players[1].Position = side.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{X: 4, Y: -1})
		SetLanguage("ru")
		var reel []kingShot
		for i := 0; i < 103; i++ {
			side.Step(config.FixedDelta)
			s := side.Snapshot()
			s.RunID = 1
			if i == 46 && s.King.Action != p.Sweep {
				t.Fatal("missing sweep")
			}
			if i < 44 && i%2 != 0 {
				continue
			}
			r.UpdateCamera(s, 1, config.FixedDelta)
			name := fmt.Sprintf("swing-%03d", s.Tick)
			reel = append(reel, kingShot{s.Tick, name})
			for range 2 {
				r.Draw(s, 1, side.Players[1].Position, nil, func() {
					captureMenuSize(t, "king-1280-"+name+"-"+string(r.Mode()), 1280, 720)
				}, "")
				r.ToggleMode("")
			}
		}
		writeKingReplay(t, dir, "swing", reel)
	}
	h.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{Y: 3})
	captured := map[string]bool{}
	frame := func(name string, s p.Snapshot) {
		if captured[name] {
			return
		}
		captured[name] = true
		s.RunID = 1
		for range 2 {
			for _, size := range [][2]int{{800, 540}, {1280, 720}} {
				rl.SetWindowSize(size[0], size[1])
				rl.PollInputEvents()
				r.cameraInitialized = false
				r.UpdateCamera(s, 1, 1)
				for _, lang := range []string{"ru", "en"} {
					SetLanguage(lang)
					r.Draw(s, 1, h.Position, nil, func() {
						captureMenuSize(t, fmt.Sprintf("%s-%s-%s-%d", name, r.Mode(), lang, size[0]), size[0], size[1])
					}, "")
				}
			}
			r.ToggleMode("")
		}
	}
	for i := 0; i < 650; i++ {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		k := s.King
		if k == nil {
			t.Fatal("fight ended", w.Tick, captured)
		}
		age := s.Tick - k.Start
		h.Input.Move = p.Vec2{}
		if k.Action == p.Recover && (k.LastAction == p.Shockwave || k.LastAction == p.Sweep && age < 18) {
			h.Input.Move = p.Vec2{X: 1}
			h.InputAge = 0
		}
		if captured["chain"] && (k.Action == p.Sweep || k.Action == p.Recover && k.LastAction == p.Sweep) {
			h.Input.Move = p.Vec2{X: -1}
			h.InputAge = 0
		}
		switch {
		case i == 20:
			frame("silhouette", s)
		case k.Action == p.Sweep && k.End-s.Tick == 6:
			frame("sweep", s)
		case k.LastAction == p.Sweep && age == 2:
			frame("cut", s)
		case k.Action == p.Shockwave && k.End-s.Tick == 8:
			frame("rifts", s)
		case k.Wave != nil && k.Wave.Distance >= 2:
			frame("front", s)
		case k.Action == p.Roar && k.End-s.Tick == 16:
			frame("roar", s)
		case k.Action == p.Roar && k.End-s.Tick == 3:
			frame("plant", s)
		case k.LastAction == p.Roar && age == 3:
			frame("stun", s)
		case k.Action == p.Brace && k.End-s.Tick == 6:
			frame("brace", s)
		case k.Action == p.Shoulder && age == 1:
			frame("rush", s)
		case k.Action == p.Hook && k.End-s.Tick == 3:
			frame("chain", s)
		case k.Action == p.Pull && age == 1:
			frame("pull", s)
		}
		if len(captured) == 12 {
			return
		}
	}
	t.Fatal(captured)
}
