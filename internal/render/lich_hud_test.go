package render

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestLichWardPriorityUsesLivingServerObjects(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	alive := func(id p.EntityID, kind p.EnemyKind) p.EnemyState {
		return p.EnemyState{ID: id, Kind: kind, HP: 25, MaxHP: 25, RoomID: "boss"}
	}
	k := p.LichState{ID: 1, Phase: 2, Action: p.LichVolley, Immune: true, Summons: []p.EntityID{4, 5, 7, 8}}
	s := p.Snapshot{Lich: &k, Enemies: []p.EnemyState{alive(1, p.Lich), alive(2, p.LichCrystal), alive(3, p.LichCrystal), alive(4, p.SkeletonCleric), alive(5, p.SkeletonCleric), alive(6, p.SkeletonCleric), alive(7, p.SkeletonWarrior), alive(8, p.SkeletonCleric)}}
	s.Enemies[3].State, s.Enemies[3].HealTargetID = "heal", 1
	s.Enemies[7].RoomID = "elsewhere" // stale room's different cleric
	check := func(c, ward, healing int, phrase string) {
		t.Helper()
		v, ok := liveLichHUD(s)
		if !ok || v.clerics != c || len(v.crystals) != ward || v.healing != healing || !strings.Contains(v.priority, phrase) {
			t.Fatalf("HUD %+v, want %d/%d/%d/%q", v, c, ward, healing, phrase)
		}
		if v.cast != lichActiveCastLabel(&k) {
			t.Fatalf("cast masked: %q", v.cast)
		}
	}
	russian = false
	check(2, 2, 1, "Clerics first (2)")
	russian = true
	check(2, 2, 1, "Сначала клирики (2)")
	s.Enemies[3].Dead = true
	s.Enemies[1].HP = 0
	check(1, 1, 0, "Сначала клирики (1)")
	s.Enemies[4].HP = 0
	check(0, 1, 0, "Разбейте кристаллы (1)")
	s.Enemies[2].Dead = true
	k.Immune = false
	check(0, 0, 0, "")
	if v, _ := liveLichHUD(s); v.priority != "" {
		t.Fatal("stale priority")
	}
	s.Enemies[3].Dead = false
	k.Phase = 3
	check(0, 0, 0, "")
	s.Enemies[0].Dead = true
	if _, ok := liveLichHUD(s); ok {
		t.Fatal("dead boss HUD")
	}
}

func TestLichWardMarkerClipsAndPoints(t *testing.T) {
	for _, size := range [][2]float32{{800, 540}, {1280, 720}} {
		w, h := size[0], size[1]
		for _, pos := range []rl.Vector2{{X: -400, Y: 0}, {X: w / 2, Y: -12}, {X: w + 900, Y: 50}, {X: w / 2, Y: h + 300}, {X: w + 100, Y: h + 100}} {
			a, ok := clippedWardMark(pos, false, w, h, nil)
			if !ok || a.at.X < 25.99 || a.at.X > w-25.99 || a.at.Y < 166.99 || a.at.Y > h-135.99 {
				t.Fatal(size, pos, a, ok)
			}
			if rl.Vector2DotProduct(a.direction, rl.Vector2Normalize(rl.Vector2Subtract(pos, a.at))) < .999 {
				t.Fatal("direction", a, pos)
			}
			b, ok := clippedWardMark(pos, false, w, h, []lichWardMark{a})
			if !ok || rl.Vector2Distance(a.at, b.at) < 30 || b.at.X < 25.99 || b.at.X > w-25.99 || b.at.Y < 166.99 || b.at.Y > h-135.99 {
				t.Fatal("second target overlap", size, pos, a, b, ok)
			}
		}
		if _, ok := clippedWardMark(rl.Vector2{X: w / 2, Y: h / 2}, false, w, h, nil); ok {
			t.Fatal("unnecessary on-screen marker")
		}
		if _, ok := clippedWardMark(rl.Vector2{X: float32(math.NaN()), Y: 0}, false, w, h, nil); ok {
			t.Fatal("invalid projection")
		}
		a, ok := clippedWardMark(rl.Vector2{X: w + 50, Y: h / 2}, true, w, h, nil)
		if !ok || a.direction.X >= 0 {
			t.Fatal("behind-camera projection was not corrected", a, ok)
		}
	}
}

func TestLichObjectBarInsidePlayableViewport(t *testing.T) {
	s := p.Snapshot{Lich: &p.LichState{ID: 1, Phase: 2, Immune: true, Action: p.LichCurse}, Enemies: []p.EnemyState{{ID: 1, Kind: p.Lich, HP: 42, MaxHP: 100, RoomID: "boss"}}}
	for _, size := range [][2]float32{{800, 540}, {1280, 720}} {
		w, h := size[0], size[1]
		for _, pos := range []rl.Vector2{{X: -20, Y: h / 2}, {X: w / 2, Y: 6}, {X: w - 20, Y: h / 2}, {X: w / 2, Y: h - 5}, {X: 165, Y: 80}, {X: w - 100, Y: 73}, {X: w / 2, Y: h - 40}} {
			if visibleLichObjectBar(s, pos, 100, w, h) {
				t.Fatalf("truncated object label %v at %v", pos, size)
			}
		}
		if !visibleLichObjectBar(s, rl.Vector2{X: w / 2, Y: h / 2}, 100, w, h) {
			t.Fatal("central visible label hidden", size)
		}
	}
}

// Actual server phase-II ward after impact, photographed at the minimum and
// desktop window in both languages and backends. Also verify the edge
// objective points correspond to the real, visited crystal positions.
func TestLichWardUIFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Lich ward training")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer CloseUI()
	defer SetLanguage("en")
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		width, height := size[0], size[1]
		rl.SetWindowSize(width, height)
		rl.PollInputEvents()
		w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
		if err != nil {
			t.Fatal(err)
		}
		w.EnableTraining("off")
		if err = w.AddPlayer(1, "Echo", p.Guardian); err != nil {
			t.Fatal(err)
		}
		for _, a := range []p.Action{{Kind: p.ActionTraining, Sequence: 1, Epoch: 1, Command: "immortal"}, {Kind: p.ActionTraining, Sequence: 2, Epoch: 1, Command: "lich", Choice: 2}} {
			if err = w.ApplyAction(1, a); err != nil {
				t.Fatal(err)
			}
		}
		var s p.Snapshot
		for i := 0; i < 150; i++ {
			w.Step(config.FixedDelta)
			s = w.Snapshot()
			if v, ok := liveLichHUD(s); ok && v.clerics == 2 && len(v.crystals) == 2 && v.cast != "" && v.healing > 0 {
				break
			}
		}
		v, ok := liveLichHUD(s)
		if !ok || !s.Lich.Immune || len(v.crystals) != 2 || v.clerics != 2 || v.healing == 0 {
			t.Fatalf("actual ward + active clerics absent: %+v %+v", s.Lich, v)
		}
		s.RunID = 1
		pub, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r := New()
		r.InstallMap(1, pub)
		r.Run.Mode = "training"
		for range 2 {
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				r.cameraInitialized = false
				r.UpdateCamera(s, 1, 1)
				safeW := min(int32(480), int32(width)-344) - 10
				v, ok = liveLichHUD(s)
				if !ok {
					t.Fatal("lost ward")
				}
				if textWidth(v.priority, 16) > safeW {
					t.Fatalf("truncated priority at %dx%d in %s: %q", width, height, lang, v.priority)
				}
				if lichHintY(s, 64) <= 9+v.height() {
					t.Fatal("map hint overlays panel")
				}
				// Real viewport projection. Default training position and camera
				// remain unchanged in the game and in this test.
				marks := lichWardMarks(s, s.Players[0], r.camera, float32(width), float32(height))
				t.Logf("%dx%d %s %s: %d offscreen crystals", width, height, r.Mode(), lang, len(marks))
				r.Draw(s, 1, s.Players[0].Position, nil, func() { captureMenuSize(t, fmt.Sprintf("ward-%s-%d-%s", lang, width, r.Mode()), width, height) }, "")
				// Hidden room, other room, ended fight: forbid leaking markers.
				fog := s
				fog.Rooms = append([]p.RoomState(nil), s.Rooms...)
				for i := range fog.Rooms {
					fog.Rooms[i].Visited = false
				}
				away := s.Players[0]
				away.RoomID = "hub"
				if len(lichWardMarks(fog, s.Players[0], r.camera, float32(width), float32(height))) != 0 || len(lichWardMarks(s, away, r.camera, float32(width), float32(height))) != 0 {
					t.Fatal("concealed marker")
				}
				cleared := s
				cleared.Enemies = append([]p.EnemyState(nil), s.Enemies...)
				for i := range cleared.Enemies {
					if cleared.Enemies[i].Kind == p.LichCrystal {
						cleared.Enemies[i].Dead = true
					}
				}
				if len(lichWardMarks(cleared, s.Players[0], r.camera, float32(width), float32(height))) != 0 {
					t.Fatal("dead crystal marker")
				}
				if width == 800 && r.Mode() == ModeStylized && lang == "ru" {
					// Tightest legal camera zoom. Check a true projection where
					// the widened ward spawn positions lie outside the window.
					before := r.distance
					r.distance = 11
					r.cameraInitialized = false
					r.UpdateCamera(s, 1, 1)
					if n := len(lichWardMarks(s, s.Players[0], r.camera, float32(width), float32(height))); n == 0 {
						t.Fatal("no marker for real far ward at close zoom")
					}
					r.Draw(s, 1, s.Players[0].Position, nil, func() { captureMenuSize(t, "ward-close-ru-800-3d", width, height) }, "")
					r.distance = before
				}
			}
			r.ToggleMode("")
		}
		r.Close()
	}
}
