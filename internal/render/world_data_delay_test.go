package render

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestWorldDataDelayActualAcceptedRunAndModalGates(t *testing.T) {
	saved := motion
	motion = uiMotion{}
	defer func() { motion = saved }()
	oldLang := russian
	defer func() { russian = oldLang }()
	now := time.Now()
	received := now.Add(-1500 * time.Millisecond)
	h := p.PlayerState{ID: 1, Class: p.Ranger}
	s := p.Snapshot{RunID: 7, Tick: 100, Players: []p.PlayerState{h}}
	r := Renderer{runID: 7, Run: p.Welcome{Mode: "maze", Seed: 15}, interpolation: view.NewInterpolator()}
	r.interpolation.Add(s, received)
	for _, ru := range []bool{false, true} {
		russian = ru
		if label := r.worldDataDelayLabel(s, h, received.Add(999*time.Millisecond)); label != "" {
			t.Fatal("warning before threshold", label)
		}
		want := altarText("No world updates · 1.5 s", "Нет обновлений мира · 1.5 с")
		if label := r.worldDataDelayLabel(s, h, now); label != want {
			t.Fatal(label, want)
		}
	}
	// The installed Renderer accepts only its run. A foreign packet with a
	// high tick must not rebase the local interpolation receipt timestamp.
	foreign := s
	foreign.RunID++
	foreign.Tick += 100
	r.AddSnapshot(foreign)
	r.AddSnapshot(s)
	older := s
	older.Tick--
	r.AddSnapshot(older)
	if age, _ := r.interpolation.SnapshotAge(now); age != 1500*time.Millisecond {
		t.Fatal("foreign/duplicate/stale reset age", age)
	}
	assertHidden := func(s p.Snapshot, local p.PlayerState) {
		t.Helper()
		if label := r.worldDataDelayLabel(s, local, now); label != "" {
			t.Fatal("warning over non-gameplay", label)
		}
	}
	n := s
	n.Training.Epoch = 1
	assertHidden(n, h)
	n = s
	n.WaitingHost = 1
	assertHidden(n, h)
	n = s
	n.Defeat = true
	assertHidden(n, h)
	n = s
	n.Victory = true
	assertHidden(n, h)
	n = s
	n.WaitingForReward = true
	assertHidden(n, h)
	dead := h
	dead.Dead = true
	assertHidden(s, dead)
	assertHidden(s, p.PlayerState{})
	r.chart.open = true
	assertHidden(s, h)
	r.chart.open = false
	r.HideInteraction = true
	assertHidden(s, h)
	r.HideInteraction = false
	r.HideRunDialogs = true
	assertHidden(s, h)
	r.HideRunDialogs = false
	r.dealVisible = true
	assertHidden(s, h)
	r.dealVisible = false
	r.Run.Mode = "training"
	assertHidden(s, h)
	r.Run.Mode = "maze"
	motion.unfocused = true
	assertHidden(s, h)
	motion.unfocused = false
	// The very next valid state removes the warning, no cooldown/hysteresis.
	s.Tick++
	r.AddSnapshot(s)
	if label := r.worldDataDelayLabel(s, h, time.Now()); label != "" {
		t.Fatal("fresh tick kept warning", label)
	}
	r.interpolation = view.NewInterpolator()
	now = time.Now()
	assertHidden(s, h)
}

func TestWorldDataDelayHUDFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w, err := simulation.NewWorldWithLayout(g.Seed, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Near", p.Ranger); err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(2, "Ally", p.Guardian); err != nil {
		t.Fatal(err)
	}
	d, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	s := w.Snapshot()
	s.RunID = 1
	s.WaitingForReward = false
	for i := range s.Players {
		s.Players[i].Offer = p.Offer{}
	}
	defer SetLanguage("ru")
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			rl.SetConfigFlags(rl.FlagWindowHidden)
			bindTestWindow(rl.InitWindow, size[0], size[1])
			defer rl.CloseWindow()
			defer LoadUIFont()()
			defer CloseUI()
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				r := Renderer{dungeon: d, runID: s.RunID, Run: p.Welcome{Mode: "maze", Seed: 15}, interpolation: view.NewInterpolator()}
				frame := func(stage string) {
					rl.BeginDrawing()
					rl.ClearBackground(rgb(0x171f30))
					r.drawHUD(s, 1, nil, "")
					captureMenuSize(t, fmt.Sprintf("atlas-world-age-%s-%s-%d", stage, lang, size[0]), size[0], size[1])
					rl.EndDrawing()
				}
				r.interpolation.Add(s, time.Now().Add(-1500*time.Millisecond))
				frame("stale")
				n := s
				n.Tick++
				r.AddSnapshot(n)
				frame("fresh")
			}
		})
	}
}
