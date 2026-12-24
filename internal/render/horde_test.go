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

func TestHordeLabel(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	s := p.Snapshot{Rooms: []p.RoomState{{ID: "horde", Visited: true, Name: "Орда", State: "active", EnemiesLeft: 7}},
		Wave: p.WaveState{RoomID: "horde", Number: 2, Total: 5, NextTick: 90}}
	for _, phase := range []p.WavePhase{p.WaveWarning, p.WaveActive, p.WavePause, p.WaveComplete} {
		s.Wave.Phase = phase
		for ru, want := range map[bool]string{true: "Орда", false: "Horde"} {
			russian = ru
			if got := visitedRoomLabel(s, "horde"); got != want {
				t.Fatal(got)
			}
		}
	}
}

func TestHordeFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(800, 540, "Horde")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	r := New()
	defer r.Close()
	r.Run.Mode, r.Run.Seed = "generated", 42
	g, err := dungeon.Generate(42)
	if err != nil {
		t.Fatal(err)
	}
	w, err := simulation.NewWorldWithLayout(42, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Ariadne", p.Guardian); err != nil {
		t.Fatal(err)
	}
	m, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, m)
	room := w.Dungeon.Room("r07")
	w.Dungeon.Room("r06").Visited = true
	center := room.Bounds.Center()
	frame := func(name string) {
		s := w.Snapshot()
		s.RunID = 1
		for range 2 {
			for _, size := range [][2]int{{800, 540}, {1280, 720}} {
				rl.SetWindowSize(size[0], size[1])
				rl.PollInputEvents()
				r.cameraInitialized = false
				r.UpdateCamera(s, 1, 1)
				for _, lang := range []string{"ru", "en"} {
					SetLanguage(lang)
					r.Draw(s, 1, center, nil, func() {
						captureMenuSize(t, fmt.Sprintf("%s-%s-%s-%d", name, r.Mode(), lang, size[0]), size[0], size[1])
					}, "")
				}
			}
			r.ToggleMode("")
		}
	}
	h := w.Players[1]
	h.Position = p.Vec2{Y: room.Bounds.Min.Y - 3.4}
	w.Step(config.FixedDelta)
	if len(w.Snapshot().Thresholds) == 0 || len(w.Enemies) != 0 {
		t.Fatal("missing approach")
	}
	frame("approach")
	h.Position = center.Add(p.Vec2{Y: 2})
	for i := 0; i < 120; i++ {
		w.Step(config.FixedDelta)
		if i == 13 {
			frame("rise")
		}
		if i > config.HordeRise+5 {
			for _, e := range w.Enemies {
				if e.ImpactTick > w.Tick && (e.Kind == p.ExplodingSkull || e.Kind == p.Ghoul || e.Kind == p.Spirit || e.Kind == p.Spearman) {
					frame("combat")
					return
				}
			}
		}
	}
	t.Fatal("missing attack")
}
