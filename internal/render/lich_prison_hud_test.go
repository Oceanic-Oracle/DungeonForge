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

func rootBadge(h p.PlayerState, s p.Snapshot) (conditionBadge, bool) {
	for _, b := range badges(h, frameTime(s), s) {
		if b.kind == p.Root {
			return b, true
		}
	}
	return conditionBadge{}, false
}
func TestLichPrisonBadgeUsesOnlyActualLiveSource(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	hero := p.PlayerState{RoomID: "boss", ID: 1, RootedUntil: float32(190) / p.TickRate, Conditions: &p.Conditions{}}
	hero.Conditions[p.Root] = p.ConditionTimer{Source: 10, Start: 100, End: 190}
	live := p.EnemyState{ID: 10, Kind: p.LichPrison, RoomID: "boss", HP: 28, MaxHP: 28}
	for _, lang := range []bool{false, true} {
		russian = lang
		s := p.Snapshot{Tick: 120, Enemies: []p.EnemyState{live}}
		b, ok := rootBadge(hero, s)
		want := hero.RootedUntil - frameTime(s)
		if !ok || !b.cage || b.title != altarText("Bone prison", "Костяная тюрьма") || !strings.Contains(b.hint, altarText("Break the clasp", "Разбейте замок")) || math.Abs(float64(b.left-want)) > 1e-6 {
			t.Fatalf("wrong actual cage root %+v", b)
		}
		for _, invalid := range []p.EnemyState{
			{ID: 10, Kind: p.SkeletonArcher, RoomID: "boss", HP: 40},
			{ID: 10, Kind: p.LichPrison, RoomID: "other", HP: 28},
			{ID: 11, Kind: p.LichPrison, RoomID: "boss", HP: 28},
			{ID: 10, Kind: p.LichPrison, RoomID: "boss", Dead: true},
		} {
			s.Enemies = []p.EnemyState{invalid}
			b, ok = rootBadge(hero, s)
			if !ok || b.cage || b.name != altarText("Root", "Сеть") || math.Abs(float64(b.left-want)) > 1e-6 {
				t.Fatalf("ordinary root misclassified %+v", invalid)
			}
		}
		s.Enemies = []p.EnemyState{live}
		s.Tick = 190
		if _, ok = rootBadge(hero, s); ok {
			t.Fatal("cage badge active after exact expiry")
		}
	}
}
func TestLichSeriesAndPrisonLockHUD(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	for _, lang := range []bool{false, true} {
		russian = lang
		first := p.LichHandState{Start: 50, Release: 60, Finish: 76, End: 84}
		second := p.LichHandState{Start: 64, Release: 78, Finish: 94, End: 102}
		k := &p.LichState{ID: 9, Phase: 3, Action: p.LichGrasp, Hand: &first, Hands: []p.LichHandState{first, second}}
		s := p.Snapshot{Lich: k, Tick: 70, Enemies: []p.EnemyState{{Kind: p.Lich, ID: 9, RoomID: "boss", HP: 500, MaxHP: 1400}}}
		if !activeLichGrasp(s) {
			t.Fatal("first hand missed")
		}
		v, _ := liveLichHUD(s)
		if !v.castDanger || v.cast != altarText("Bone hands · Dodge sideways", "Костяные руки · Уходите в сторону") {
			t.Fatal(v.cast)
		}
		s.SwarmTick = 77
		if activeLichGrasp(s) {
			t.Fatal("gap between actual releases is not live")
		}
		v, _ = liveLichHUD(s)
		if v.cast != lichActiveCastLabel(k) || v.warning != "" {
			t.Fatal(v)
		}
		s.SwarmTick = 78
		if !activeLichGrasp(s) {
			t.Fatal("second hand missed")
		}
		s.SwarmTick = 94
		if !activeLichGrasp(s) {
			t.Fatal("terminal contact omitted")
		}
		s.SwarmTick = 94.01
		k.Action = p.LichRecover
		v, _ = liveLichHUD(s)
		if activeLichGrasp(s) || v.castDanger || v.warning != "" || v.cast != "" {
			t.Fatal("harmless fade warning", v)
		}
		// Hands array is authoritative over any older first-hand mirror.
		k.Hand = &p.LichHandState{Start: 50, Release: 60, Finish: 102, End: 110}
		if activeLichGrasp(s) {
			t.Fatal("legacy mirror revived expired attack")
		}
		k.Hand = nil
		k.Hands = nil
		k.Action = p.LichPrisonCast
		k.PrisonLock = 120
		s.Tick = 122
		s.SwarmTick = 119.99
		v, _ = liveLichHUD(s)
		if v.castDanger || v.cast != altarText("Bone prison · Tracks the target", "Костяная тюрьма · Следит за целью") {
			t.Fatal("before lock", v)
		}
		s.SwarmTick = 120
		v, _ = liveLichHUD(s)
		if !v.castDanger || v.cast != altarText("Bone prison · Dodge clear", "Костяная тюрьма · Уклонитесь") {
			t.Fatal("after lock", v)
		}
	}
}

// Actual final-phase training sequence exposes multiple hands, moving target
// preview, committed cage lock, captured hero and released/broken clasp.
// The badge is drawn from the actual Root source, never a fake condition.
func TestLichPrisonContextUIFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Lich cage and hands training")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer CloseUI()
	defer SetLanguage("en")
	w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Echo", p.Guardian); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	for _, a := range []p.Action{{Kind: p.ActionTraining, Sequence: 1, Epoch: 1, Command: "immortal"}, {Kind: p.ActionTraining, Sequence: 2, Epoch: 1, Command: "lich", Choice: 3}} {
		if err = w.ApplyAction(1, a); err != nil {
			t.Fatal(err)
		}
	}
	pub, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	type scene struct {
		name string
		s    p.Snapshot
	}
	var scenes []scene
	saved := map[string]bool{}
	save := func(name string, s p.Snapshot) {
		if saved[name] {
			return
		}
		saved[name] = true
		s.RunID = 1
		scenes = append(scenes, scene{name, s})
	}
	var cageCaught bool
	for i := 0; i < 3200; i++ {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		k := s.Lich
		if k == nil {
			continue
		}
		if len(k.Hands) > 1 && activeLichGrasp(s) {
			save("hands-series", s)
		}
		if k.Action == p.LichPrisonCast && k.PrisonLock > 0 {
			if s.Tick+1 < k.PrisonLock {
				save("prison-track", s)
			}
			if s.Tick >= k.PrisonLock && s.Tick < k.End {
				save("prison-lock", s)
			}
		}
		hero := s.Players[0]
		if lichPrisonRoot(s, hero) {
			b, ok := rootBadge(hero, s)
			if !ok || !b.cage {
				t.Fatal("real cage shown as net")
			}
			save("prison-caught", s)
			cageCaught = true
			var clasp *p.EnemyState
			for i, e := range s.Enemies {
				if e.Kind == p.LichPrison && e.ID == hero.Conditions[p.Root].Source && !e.Dead {
					clasp = &s.Enemies[i]
					break
				}
			}
			if clasp != nil {
				if err = w.ApplyInput(h.ID, p.Input{Epoch: s.Training.Epoch, Sequence: uint32(i + 1), Aim: clasp.Position.Sub(h.Position).Normalize()}); err != nil {
					t.Fatal(err)
				}
				// Face the real clasp before using a normal attack; don't
				// alter its health or the authoritative root duration.
				if i%2 == 0 {
					_ = w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Epoch: s.Training.Epoch, Sequence: h.LastActionSequence + 1})
				}
			}
		} else if cageCaught {
			if _, ok := rootBadge(hero, s); !ok {
				save("prison-free", s)
			}
		}
		if len(saved) >= 5 {
			break
		}
	}
	for _, name := range []string{"hands-series", "prison-track", "prison-lock", "prison-caught", "prison-free"} {
		if !saved[name] {
			t.Fatalf("missing actual %s: %v", name, saved)
		}
	}
	t.Logf("actual prison/hand scenes %v", saved)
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
				for _, sc := range scenes {
					s := sc.s
					v, ok := liveLichHUD(s)
					if !ok {
						t.Fatal("missing Lich HUD")
					}
					for _, label := range []string{v.cast, v.warning, v.priority} {
						if textWidth(label, 16) > min(int32(480), int32(width)-344)-10 {
							t.Fatalf("%dx%d %s truncated %q", width, height, lang, label)
						}
					}
					r.cameraInitialized = false
					r.UpdateCamera(s, 1, 1)
					r.Draw(s, 1, s.Players[0].Position, nil, func() {
						if sc.name == "prison-caught" {
							b, ok := rootBadge(s.Players[0], s)
							if !ok || !b.cage {
								t.Fatal("cage badge lost")
							}
							if textWidth(b.name, 14) > 74 || textWidth(b.title, 17) > 245 {
								t.Fatal("cage badge clipped")
							}
							drawConditionHint(b, int32(badgeRect(len(badges(s.Players[0], frameTime(s), s))-1).Y))
						}
						captureMenuSize(t, fmt.Sprintf("prison-%s-%s-%d-%s", sc.name, lang, width, r.Mode()), width, height)
					}, "")
				}
			}
			r.ToggleMode("")
		}
		r.Close()
	}
}
