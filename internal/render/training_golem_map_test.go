package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"runtime"
	"testing"
)

func TestGolemTrainingLegend50E(t *testing.T) {
	if len(trainingRooms) != 29 || trainingRooms[28] != "bone_golem" {
		t.Fatal("renumbered legend")
	}
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 540, "V20 range")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	r := New()
	defer r.Close()
	r.Run.Mode = "training"
	w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Test", p.Guardian); err != nil {
		t.Fatal(err)
	}
	m, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, m)
	h := w.Players[1]
	h.Position = w.Dungeon.Room("bone_golem").Bounds.Center().Add(p.Vec2{Y: 3})
	w.Step(config.FixedDelta)
	s := w.Snapshot()
	s.RunID = 1
	for mode := range 2 {
		for _, size := range [][2]int{{800, 540}, {1280, 720}} {
			resizeCaptureWindow(t, size[0], size[1])
			r.UpdateCamera(s, 1, 1)
			hh := int32(size[1])
			count := int32(len(trainingRooms))
			step := (hh - 66) / count
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				minimum := int32(20)
				for i, id := range trainingRooms {
					room := r.dungeon.Room(id)
					if room == nil {
						t.Fatal("unlisted room", id)
					}
					label := fmt.Sprintf("%2d   %s", i+1, roomName(room.Name))
					font := trainingLegendFont(label, hh, count)
					minimum = min(minimum, font)
					top := 34 + int32(i)*(hh-66)/count
					if textWidth(label, font) > 246 || font > step-2 || font < 12 || top+font > hh-20 {
						t.Fatalf("legend overflow at %d %s %s font %d (%d x %d)", size[0], lang, label, font, textWidth(label, font), top+font)
					}
				}
				t.Logf("%s %s %dx%d: all %d rows fit; minimum font %d", r.Mode(), lang, size[0], size[1], count, minimum)
				r.Draw(s, 1, h.Position, nil, func() {
					r.trainingMap(s.Players[0])
					captureMenuSize(t, fmt.Sprintf("map50E-%s-%s-%d", r.Mode(), lang, size[0]), size[0], size[1])
				}, "")
			}
		}
		if mode == 0 {
			r.ToggleMode("")
		}
	}
}
