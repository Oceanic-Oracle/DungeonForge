package render

import (
	"fmt"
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

// Numbering relocked fans from a local clock is wrong after packet loss.
// The HUD distinguishes phases without inventing a current cast ordinal.
// Reap's actual damaging travel window, not its visual-only fade, controls
// the escape hint; it can remain active independently of boss recovery.
func TestLichPressureHUDUsesActualWaveWindow(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	impact := uint64(126)
	k := &p.LichState{ID: 1, Phase: 3, Action: p.LichReap, Start: 100, End: impact, Zones: []p.LichZone{{Kind: p.LichReap, Start: 100, Impact: impact, End: impact + config.LichReapWaveTicks + config.LichReapWaveFade}}}
	s := p.Snapshot{Lich: k, Tick: 110, Enemies: []p.EnemyState{{ID: 1, Kind: p.Lich, RoomID: "boss", HP: 42, MaxHP: 100}}}
	for _, lang := range []bool{false, true} {
		russian = lang
		k.Action = p.LichReap
		s.Tick = 110
		s.SwarmTick = 0
		v, ok := liveLichHUD(s)
		if !ok || !v.castDanger || v.cast != lichCastLabel(p.LichReap) || v.warning != "" || activeReapWave(s) {
			t.Fatalf("windup: %+v", v)
		}
		// New packet has the release, but buffered visual clock hasn't.
		k.Action = p.LichRecover
		s.Tick = impact + 3
		s.SwarmTick = float64(impact) - .1
		if activeReapWave(s) {
			t.Fatal("wave announced before launch")
		}
		s.SwarmTick = float64(impact)
		v, ok = liveLichHUD(s)
		cue := altarText("Harvest wave · Dash through", "Волна жатвы · Рывок сквозь неё")
		if !ok || !activeReapWave(s) || !v.castDanger || v.cast != cue || v.warning != "" {
			t.Fatalf("wave during recovery: %+v", v)
		}
		k.Action = p.LichVolley
		s.SwarmTick = float64(impact+config.LichReapWaveTicks) - .01
		v, ok = liveLichHUD(s)
		if !ok || v.castDanger || v.cast != lichActiveCastLabel(k) || v.warning != cue || v.height() != 89 {
			t.Fatalf("wave overlapping another cast: %+v", v)
		}
		// Exact end tick can still contain the terminal-radius hit.
		s.SwarmTick = float64(impact + config.LichReapWaveTicks)
		if !activeReapWave(s) {
			t.Fatal("terminal-radius hit omitted from warning")
		}
		// Fade is still visible but no longer dangerous.
		s.SwarmTick = float64(impact+config.LichReapWaveTicks) + .01
		v, ok = liveLichHUD(s)
		if !ok || activeReapWave(s) || v.warning != "" || v.castDanger || v.height() != 69 {
			t.Fatalf("stale HUD in harmless tail: %+v", v)
		}
		for phase := 1; phase <= 3; phase++ {
			k.Phase = phase
			v, ok = liveLichHUD(s)
			if !ok || strings.ContainsAny(v.cast, "123/") {
				t.Fatalf("invented fan counter: %+v", v)
			}
			if phase == 1 && v.cast != lichCastLabel(p.LichVolley) || phase > 1 && v.cast == lichCastLabel(p.LichVolley) {
				t.Fatalf("phase %d volley cue: %q", phase, v.cast)
			}
		}
		k.Phase = 3
	}
	s.Enemies[0].Dead = true
	s.SwarmTick = float64(impact)
	if _, ok := liveLichHUD(s); ok {
		t.Fatal("dead boss warning")
	}
}

// Real phase presets, not hand-built action data. Capture the different fan
// windups and the advancing wave on both graphics backends and locales,
// at the same default camera and the two supported desktop window sizes.
func TestLichPressureUIFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Lich pressure UI")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer CloseUI()
	defer SetLanguage("en")
	type scene struct {
		name string
		s    p.Snapshot
	}
	var scenes []scene
	var pub *dungeon.Dungeon
	for phase := 1; phase <= 3; phase++ {
		w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
		if err != nil {
			t.Fatal(err)
		}
		w.EnableTraining("off")
		if err = w.AddPlayer(1, "Echo", p.Guardian); err != nil {
			t.Fatal(err)
		}
		for _, a := range []p.Action{{Kind: p.ActionTraining, Sequence: 1, Epoch: 1, Command: "immortal"}, {Kind: p.ActionTraining, Sequence: 2, Epoch: 1, Command: "lich", Choice: phase}} {
			if err = w.ApplyAction(1, a); err != nil {
				t.Fatal(err)
			}
		}
		pub, err = w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		captured := map[string]bool{}
		for i := 0; i < 1800; i++ {
			w.Step(config.FixedDelta)
			s := w.Snapshot()
			if s.Lich == nil {
				continue
			}
			k := s.Lich
			if k.Phase != phase {
				t.Fatalf("phase %d changed %+v", phase, k)
			}
			name := ""
			if k.Action == p.LichVolley && s.Tick >= k.Start+(k.End-k.Start)/2 {
				name = fmt.Sprintf("volley-%d", phase)
			}
			if phase == 3 {
				if k.Action == p.LichReap && s.Tick >= k.Start+(k.End-k.Start)/2 {
					name = "reap-windup"
				}
				if activeReapWave(s) {
					if k.Action == p.LichRecover {
						for _, z := range k.Zones {
							if z.Kind == p.LichReap && s.Tick >= z.Impact+config.LichReapWaveTicks/2 && s.Tick <= z.Impact+config.LichReapWaveTicks {
								name = "reap-travel"
							}
						}
					} else if k.Action != p.LichReap {
						name = "reap-overlap"
					}
				}
			}
			if name != "" && !captured[name] {
				captured[name] = true
				s.RunID = 1
				scenes = append(scenes, scene{name, s})
			}
			if phase != 3 && captured[fmt.Sprintf("volley-%d", phase)] {
				break
			}
			if phase == 3 && captured["volley-3"] && captured["reap-windup"] && captured["reap-travel"] && captured["reap-overlap"] {
				break
			}
		}
		if !captured[fmt.Sprintf("volley-%d", phase)] || phase == 3 && (!captured["reap-windup"] || !captured["reap-travel"]) {
			t.Fatalf("phase %d missing real cast snapshots: %v", phase, captured)
		}
		t.Logf("phase %d: %v", phase, captured)
	}
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		width, height := size[0], size[1]
		rl.SetWindowSize(width, height)
		rl.PollInputEvents()
		r := New()
		r.InstallMap(1, pub)
		r.Run.Mode = "training"
		for range 2 {
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				if (lang == "ru") != russian {
					t.Fatal("locale unavailable")
				}
				for _, sc := range scenes {
					s := sc.s
					v, ok := liveLichHUD(s)
					if !ok {
						t.Fatal("actual cast missing HUD", sc.name)
					}
					safeW := min(int32(480), int32(width)-344) - 10
					for _, label := range []string{v.cast, v.warning, v.priority} {
						if textWidth(label, 16) > safeW {
							t.Fatalf("%dx%d %s %s truncated %q", width, height, lang, sc.name, label)
						}
					}
					if lichHintY(s, 64) <= 9+v.height() {
						t.Fatal("map shortcut overlaps cast HUD")
					}
					r.cameraInitialized = false
					r.UpdateCamera(s, 1, 1)
					r.Draw(s, 1, s.Players[0].Position, nil, func() {
						captureMenuSize(t, fmt.Sprintf("pressure-%s-%s-%d-%s", sc.name, lang, width, r.Mode()), width, height)
					}, "")
				}
			}
			r.ToggleMode("")
		}
		r.Close()
	}
}
