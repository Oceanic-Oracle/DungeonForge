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

func TestLichSignatureHUDWindows(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	boss := p.EnemyState{ID: 1, Kind: p.Lich, RoomID: "boss", HP: 42, MaxHP: 100}
	anchor := p.EnemyState{ID: 2, Kind: p.LichAnchor, RoomID: "boss", HP: 30, MaxHP: 62}
	for _, lang := range []bool{false, true} {
		russian = lang
		k := &p.LichState{ID: 1, Phase: 3, Action: p.LichGrasp, Hand: &p.LichHandState{Start: 100, Release: 120, Finish: 144, End: 152}}
		s := p.Snapshot{Lich: k, Tick: 119, Enemies: []p.EnemyState{boss, anchor}}
		v, ok := liveLichHUD(s)
		if !ok || !v.castDanger || v.cast != lichCastLabel(p.LichGrasp) || v.warning != "" || activeLichGrasp(s) {
			t.Fatalf("grasp windup %+v", v)
		}
		// Gap interpolation cannot turn the hand dangerous before its real release.
		s.Tick = 122
		s.SwarmTick = 119.99
		k.Action = p.LichRecover
		if activeLichGrasp(s) {
			t.Fatal("hand cue before release")
		}
		s.SwarmTick = 120
		v, ok = liveLichHUD(s)
		hand := altarText("Bone hand · Dodge sideways", "Костяная рука · Уйдите в сторону")
		if !ok || !v.castDanger || !activeLichGrasp(s) || v.cast != hand || v.warning != "" {
			t.Fatalf("launched hand %+v", v)
		}
		s.SwarmTick = 144
		k.Action = p.LichVolley
		v, ok = liveLichHUD(s)
		if !ok || !activeLichGrasp(s) || v.castDanger || v.warning != hand || v.cast != lichActiveCastLabel(k) {
			t.Fatalf("terminal hand overlap %+v", v)
		}
		s.SwarmTick = 144.01
		v, ok = liveLichHUD(s)
		if !ok || activeLichGrasp(s) || v.warning != "" {
			t.Fatalf("hand echo not harmless %+v", v)
		}
		k.Hand = nil

		k.Action = p.LichThread
		k.Thread = &p.LichThreadState{Anchor: 2, Start: 160, Active: 184, End: 254}
		s.Tick = 170
		s.SwarmTick = 0
		v, ok = liveLichHUD(s)
		if !ok || activeLichThread(s, boss) || v.castDanger || v.cast != altarText("Soul thread · Break the anchor", "Нить душ · Разбейте якорь") {
			t.Fatalf("thread anchor exists during prep %+v", v)
		}
		s.Tick = 184
		s.SwarmTick = 183.99
		if activeLichThread(s, boss) {
			t.Fatal("beam cue before activation")
		}
		s.SwarmTick = 184
		k.Action = p.LichGlide
		v, ok = liveLichHUD(s)
		thread := altarText("Soul thread · Break anchor or leave line", "Нить душ · Разбейте якорь или уйдите с линии")
		if !ok || !activeLichThread(s, boss) || !v.castDanger || v.cast != thread || v.warning != "" {
			t.Fatalf("beam during glide %+v", v)
		}
		k.Action = p.LichVolley
		v, ok = liveLichHUD(s)
		if !ok || v.castDanger || v.warning != thread || v.cast != lichActiveCastLabel(k) {
			t.Fatalf("beam overlap %+v", v)
		}

		// Combined real hazards keep a single extra line, not stacked alerts.
		k.Hand = &p.LichHandState{Start: 152, Release: 175, Finish: 199, End: 207}
		k.Zones = []p.LichZone{{Kind: p.LichReap, Start: 150, Impact: 176, End: 176 + config.LichReapWaveTicks + config.LichReapWaveFade}}
		v, ok = liveLichHUD(s)
		if !ok || !strings.Contains(v.warning, altarText("Hand: step aside", "Рука: вбок")) || !strings.Contains(v.warning, altarText("Wave: dash", "Жатва: рывок")) || !strings.Contains(v.warning, altarText("Thread: break anchor", "Нить: разбейте якорь")) || v.height() != 89 {
			t.Fatalf("overlap %+v", v)
		}
		k.Hand = nil
		k.Zones = nil

		s.SwarmTick = 253.99
		if !activeLichThread(s, boss) {
			t.Fatal("last live tether frame omitted")
		}
		s.SwarmTick = 254
		if activeLichThread(s, boss) {
			t.Fatal("expired tether shown")
		}
		s.SwarmTick = 200
		s.Enemies[1].Dead = true
		v, ok = liveLichHUD(s)
		if !ok || activeLichThread(s, boss) || v.warning != "" {
			t.Fatalf("destroyed anchor warning %+v", v)
		}
		s.Enemies[1] = anchor
		s.Enemies[1].RoomID = "elsewhere"
		if activeLichThread(s, boss) {
			t.Fatal("unrelated room anchor")
		}
		s.Enemies[1] = anchor
		s.Enemies[1].Kind = p.SkeletonWarrior
		if activeLichThread(s, boss) {
			t.Fatal("unrelated enemy anchor")
		}
		s.Enemies[1] = anchor
		s.Enemies[1].HP = 0
		if activeLichThread(s, boss) {
			t.Fatal("zero-HP anchor")
		}
		// Movement itself is not a raid hazard.
		k.Thread = nil
		k.Action = p.LichGlide
		v, ok = liveLichHUD(s)
		if !ok || v.castDanger || v.warning != "" || v.cast != lichCastLabel(p.LichGlide) {
			t.Fatalf("glide %+v", v)
		}
	}
}

// Exercise the actual training presets. Collect only spells and anchors
// emitted by simulation, then measure and photograph both locales and
// backends at the supported minimum and desktop sizes.
func TestLichSignatureUIFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Lich signature HUD")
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
	captured := map[string]bool{}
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
		// Hero stays available near the caster; ward mechanics and all
		// movement remain authoritative. No fabricated enemy or spell data.
		for i := 0; i < 3200; i++ {
			w.Step(config.FixedDelta)
			s := w.Snapshot()
			k := s.Lich
			if k == nil {
				continue
			}
			v, ok := liveLichHUD(s)
			if !ok {
				continue
			}
			name := ""
			if k.Action == p.LichGlide && !activeLichThread(s, v.boss) && v.boss.Velocity.Length() > .1 {
				name = "glide"
			}
			if k.Action == p.LichGrasp && k.Hand != nil && !activeLichGrasp(s) && s.Tick >= k.Hand.Start+(k.Hand.Release-k.Hand.Start)/2 {
				name = "grasp-preview"
			}
			if activeLichGrasp(s) && s.Tick >= k.Hand.Release+(k.Hand.Finish-k.Hand.Release)/2 {
				name = "grasp-travel"
			}
			if _, ok := liveThreadAnchor(s, v.boss); ok {
				if !activeLichThread(s, v.boss) && s.Tick >= k.Thread.Start+(k.Thread.Active-k.Thread.Start)/2 {
					name = "thread-preview"
				}
				if activeLichThread(s, v.boss) && s.Tick >= k.Thread.Active+8 {
					name = "thread-live"
				}
			}
			if name != "" && !captured[name] {
				captured[name] = true
				s.RunID = 1
				scenes = append(scenes, scene{name, s})
			}
			if len(captured) >= 5 {
				break
			}
		}
		if len(captured) >= 5 {
			break
		}
	}
	for _, name := range []string{"grasp-preview", "grasp-travel", "thread-preview", "thread-live", "glide"} {
		if !captured[name] {
			t.Fatalf("actual spell missing %s, seen %v", name, captured)
		}
	}
	t.Logf("actual server scenes: %v", captured)
	seenAnchorLabel := false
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
					combined := altarText("Wave: dash · Hand: step aside · Thread: break anchor", "Жатва: рывок · Рука: вбок · Нить: разбейте якорь")
					if textWidth(combined, 16) > safeW {
						t.Fatalf("combined genuine danger row truncated: %q", combined)
					}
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
					if sc.name == "thread-live" {
						e, ok := liveThreadAnchor(s, v.boss)
						if !ok || e.MaxHP <= 0 {
							t.Fatal("missing authoritative anchor HP")
						}
						_, visible := lichObjectBarPoint(s, e, float32(textWidth(altarText("Soul anchor", "Якорь души"), 13)), 1.65, float32(width), float32(height), r.camera)
						seenAnchorLabel = seenAnchorLabel || visible
					}
					r.Draw(s, 1, s.Players[0].Position, nil, func() {
						captureMenuSize(t, fmt.Sprintf("signature-%s-%s-%d-%s", sc.name, lang, width, r.Mode()), width, height)
					}, "")
				}
			}
			r.ToggleMode("")
		}
		r.Close()
	}
	if !seenAnchorLabel {
		t.Fatal("actual anchor was never visible in any supported viewport")
	}
}
