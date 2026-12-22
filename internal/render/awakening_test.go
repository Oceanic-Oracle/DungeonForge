package render

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestAwakeningRooms(t *testing.T) {
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	source, err := g.Layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	d, err := source.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	old, font := russian, uiFont
	defer func() { russian, uiFont = old, font }()
	uiFont.Texture.ID = 1 // Simulate a loaded font without an OpenGL context.
	for _, id := range []p.RoomID{"altar1", "altar2", "altar3"} {
		a := d.Room(id)
		for _, lang := range []string{"ru", "en", "ru"} {
			SetLanguage(lang)
			want := "Алтарь пробуждения"
			if lang == "en" {
				want = "Awakening Altar"
			}
			if a.Name != "Алтарь пробуждения" || roomName(a.Name) != want {
				t.Fatalf("%s %s: %s", id, lang, roomName(a.Name))
			}
		}
		e := d.Neighbors(id)[0]
		gate := d.Doors[e.Exit]
		outside := gate.Position.Sub(gate.Inward)
		if awakeningVisible(d, a, outside) {
			t.Fatal("unvisited", id)
		}
		a.Visited = true
		gate.Closed = true
		if awakeningVisible(d, a, outside) {
			t.Fatal("closed gate", id)
		}
		gate.Closed = false
		if !awakeningVisible(d, a, outside) || !awakeningVisible(d, a, a.Bounds.Center()) {
			t.Fatal("open passage", id)
		}
		if awakeningVisible(d, a, outside.Add(gate.Inward.Perp().Mul(6))) {
			t.Fatal("through wall", id)
		}
		a.Role = dungeon.RoleCombat
		if awakeningVisible(d, a, a.Bounds.Center()) {
			t.Fatal("wrong role", id)
		}
	}
}

type awakeningFrame struct {
	name     string
	snapshot p.Snapshot
}

func awakeningFrames(t *testing.T, g dungeon.Generation, id p.RoomID) []awakeningFrame {
	w, err := simulation.NewWorldWithLayout(15, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Mira", p.Ranger); err != nil {
		t.Fatal(err)
	}
	hero := w.Players[1]
	a := w.Dungeon.Room(id)
	e := w.Dungeon.Neighbors(id)[0]
	guard := w.Dungeon.Room(e.To)
	gate, entry := w.Dungeon.Doors[e.Entry], w.Dungeon.Doors[e.Exit]
	var frames []awakeningFrame
	shot := func(name string, pos p.Vec2) {
		hero.Position = pos
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		frames = append(frames, awakeningFrame{string(id) + "-" + name, s})
	}
	hero.Position, hero.RoomID = guard.Bounds.Center(), guard.ID
	w.Step(config.FixedDelta)
	approach := gate.Position.Add(gate.Inward.Mul(3))
	if id == "altar3" {
		shot("closed", approach)
		if !gate.Closed || guard.ID != "m09" {
			t.Fatal("expected closed m09")
		}
	}
	for i := 0; i < 400 && guard.State == dungeon.RoomActive; i++ {
		for _, enemy := range w.Enemies {
			enemy.Dead = true
		}
		w.Step(config.FixedDelta)
	}
	if gate.Closed || len(w.Snapshot().Chests) != 1 {
		t.Fatal("missing victory", id)
	}
	if id == "altar3" {
		shot("open", approach)
	}
	corridor := entry.Position.Sub(entry.Inward)
	shot("approach", corridor)
	if a.Visited {
		t.Fatal("premature reveal", id)
	}
	center := a.Bounds.Center()
	hall := center.Sub(entry.Inward.Mul(3.6))
	shot("hall", hall)
	if !a.Visited || hero.RoomID != id {
		t.Fatal("missing visit", id)
	}
	shot("center", center)
	if id == "altar3" {
		shot("exit", corridor)
		shot("return", w.Snapshot().Chests[0].Position.Add(p.Vec2{Y: 1.55}))
		if w.Snapshot().Players[0].Relics.Nearby.Kind == 0 {
			t.Fatal("lost chest")
		}
		shot("again", hall)
		shot("near", hall)
		shot("far", hall)
	}
	return frames
}

func TestAwakeningFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	src, err := g.Layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	d, err := src.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	var frames []awakeningFrame
	for _, id := range []p.RoomID{"altar3", "altar1", "altar2"} {
		frames = append(frames, awakeningFrames(t, g, id)...)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Awakening")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	r := New()
	defer r.Close()
	r.InstallMap(1, d)
	r.Run.Mode = "maze"
	r.Run.Seed = 15
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		rl.SetWindowSize(size[0], size[1])
		for range 2 {
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				if russian != (lang == "ru") {
					t.Fatal("font unavailable")
				}
				for _, frame := range frames {
					s := frame.snapshot
					r.cameraInitialized = false
					distance := r.distance
					switch frame.name {
					case "altar3-near":
						r.distance = 0
					case "altar3-far":
						r.distance = 100
					}
					r.UpdateCamera(s, 1, 1)
					r.distance = distance
					r.updateRoomLighting(s)
					r.updateGates(s.Doors, 1)
					r.Draw(s, 1, s.Players[0].Position, nil, func() {
						if dir == "" {
							return
						}
						rl.DrawRenderBatchActive()
						im := rl.LoadImageFromScreen()
						defer rl.UnloadImage(im)
						path := filepath.Join(dir, fmt.Sprintf("%s-%d-%s-%s.png", frame.name, size[0], lang, r.Mode()))
						if im.Width != int32(size[0]) || im.Height != int32(size[1]) || !rl.ExportImage(*im, path) {
							t.Error(path)
						}
					}, "")
				}
			}
			r.ToggleMode("")
		}
	}
}
