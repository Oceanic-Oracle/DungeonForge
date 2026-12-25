package render

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestSpearHUDLabelsCommittedWindow(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	for _, lang := range []bool{false, true} {
		russian = lang
		defaultName := altarText("Spearman", "Копейщик")
		for _, state := range []string{"spear_lunge", "thrust", "sweep", "brace"} {
			wind, n := config.SpearTiming(state)
			e := p.EnemyState{ID: 1, Kind: p.Spearman, State: state, HP: 40, PhaseTick: 100}
			if got := spearHUDLabel(e, 99.99); got != defaultName {
				t.Fatalf("early %s: %q", state, got)
			}
			if a, b := spearHUDLabel(e, 100), spearHUDLabel(e, 100+float64(wind+n)-.01); a == defaultName || b != a {
				t.Fatalf("missing actual %s: %q %q", state, a, b)
			}
			if got := spearHUDLabel(e, 100+float64(wind+n)); got != defaultName {
				t.Fatalf("stale %s: %s", state, got)
			}
			for _, newState := range []string{"recover", "stunned", "move"} {
				e.State = newState
				if got := spearHUDLabel(e, 102); got != defaultName {
					t.Fatal("canceled spear warning", newState, got)
				}
			}
		}
	}
}

// User-facing training controls, actual self-stun badge and recovery,
// authored spear action, and ordinary Shout on two real enemies.
// No hand-crafted damage, animation event or status snapshots.
func TestSpearShoutTrainingUIFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Spearmen and War shout training")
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
		h := w.Players[1]
		pub, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		if pub.Room("spears") == nil || !slices.Contains(trainingRooms[:], p.RoomID("spears")) {
			t.Fatal("missing accessible training room")
		}
		hub := w.Snapshot()
		x, y := int32(width/2-368), int32(height/2-246)
		click := func(page int, px, py int32) p.Action {
			t.Helper()
			ui := Menu{TrainingOpen: true, trainingPage: page}
			ui.Settings.ReducedMotion = true
			ui.BeginUIFrame(time.Unix(1, 0), true)
			var a p.Action
			n := 0
			rl.BeginDrawing()
			// Raylib 5.5 rcore AutomationEventType: up=5, down=6, position=7.
			rl.PlayAutomationEvent(rl.AutomationEvent{Type: 7, Params: [4]int32{px, py}})
			rl.PlayAutomationEvent(rl.AutomationEvent{Type: 6})
			ui.TrainingPanel(hub, hub.Players[0], func(cmd p.Action) { n++; a = cmd })
			rl.PlayAutomationEvent(rl.AutomationEvent{Type: 5})
			rl.EndDrawing()
			if n != 1 {
				t.Fatalf("training page %d clicked %d actions at %v", page, n, size)
			}
			return a
		}
		var bind, self p.Action
		for _, lang := range []string{"ru", "en"} {
			SetLanguage(lang)
			if (lang == "ru") != russian {
				t.Fatal("locale unavailable")
			}
			idx := slices.Index(config.UpgradeableSkills[p.Guardian], p.Shout)
			if idx < 0 {
				t.Fatal("missing War shout")
			}
			bind = click(1, x+211+23, y+173+int32(idx+2)*42+17)
			if bind.Kind != p.ActionTraining || bind.Command != "bind" || bind.Upgrade.Ability != p.Shout || bind.Slot != p.SlotQ {
				t.Fatalf("wrong skill button %+v", bind)
			}
			self = click(0, x+194+159+76, y+7+16)
			if self.Kind != p.ActionTraining || self.Command != "stun" {
				t.Fatalf("wrong stun button %+v", self)
			}
			a := config.SkillStats(p.Shout, config.Classes[p.Guardian].Abilities[p.Shout], nil)
			if Text(a.Name) != altarText("War shout", "Боевой клич") || skillEffect(p.Shout, a) == "" || a.Stun != 1.5 || a.Radius != 5 || a.Duration != 4 {
				t.Fatal("Shout name/mechanics changed")
			}
		}
		apply := func(a p.Action) {
			t.Helper()
			a.Sequence = h.LastActionSequence + 1
			a.Epoch = w.Snapshot().Training.Epoch
			if err := w.ApplyAction(h.ID, a); err != nil {
				t.Fatal(err)
			}
		}
		apply(bind)
		apply(p.Action{Kind: p.ActionTraining, Command: "immortal"})
		type scene struct {
			name string
			s    p.Snapshot
		}
		var scenes []scene
		seen := map[string]bool{}
		save := func(name string, s p.Snapshot) {
			if seen[name] {
				return
			}
			seen[name] = true
			s.RunID = 1
			scenes = append(scenes, scene{name, s})
		}
		save("hub", w.Snapshot())
		apply(self)
		for range 5 {
			w.Step(config.FixedDelta)
		}
		s := w.Snapshot()
		stun := s.Players[0].Conditions
		if !stun.Active(p.Stun, s.Tick) || (*stun)[p.Stun].End-(*stun)[p.Stun].Start != 23 || !slices.ContainsFunc(badges(s.Players[0], frameTime(s)), func(b conditionBadge) bool { return b.kind == p.Stun && b.left > 0 }) {
			t.Fatal("actual self stun missing")
		}
		if hotbarItems(s.Players[0], frameTime(s))[2].blocked != altarText("Stunned", "Оглушение") {
			t.Fatal("self-stun not blocking bound Shout")
		}
		save("self-stun", s)
		end := (*stun)[p.Stun].End
		for w.Tick < end {
			w.Step(config.FixedDelta)
		}
		s = w.Snapshot()
		if s.Players[0].Conditions.Active(p.Stun, s.Tick) || slices.ContainsFunc(badges(s.Players[0], frameTime(s)), func(b conditionBadge) bool { return b.kind == p.Stun }) || s.Players[0].StunnedUntil != 0 {
			t.Fatal("stale self-stun badge/deadline")
		}
		save("self-clear", s)
		room := w.Dungeon.Room("spears")
		h.Position = room.Bounds.Center().Add(p.Vec2{Y: 4})
		w.Step(config.FixedDelta)
		if len(w.Snapshot().Enemies) != 2 {
			t.Fatal("training spearmen missing")
		}
		var cast uint64
		var firstAttack uint64
		for i := 0; i < 270; i++ {
			before := w.Snapshot()
			target := room.Bounds.Center()
			nearest := float32(1e9)
			for _, e := range before.Enemies {
				if e.Kind != p.Spearman || e.Dead {
					continue
				}
				d := e.Position.Distance(h.Position)
				if d < nearest {
					nearest, target = d, e.Position
				}
				wind, n := config.SpearTiming(e.State)
				age := float64(before.Tick) - float64(e.PhaseTick)
				if n > 0 && age >= 0 && age < float64(wind+n) && cast == 0 {
					if firstAttack == 0 {
						firstAttack = before.Tick
					}
					if age >= float64(wind)/2 && age < float64(wind) {
						if spearHUDLabel(e, swarmTime(before)) == altarText("Spearman", "Копейщик") {
							t.Fatal("actual spear windup unlabeled")
						}
						save("spear-ready", before)
					}
					if age >= float64(wind) {
						save("spear-strike", before)
					}
				}
			}
			gap := target.Sub(h.Position)
			move := p.Vec2{}
			if nearest > 3.1 {
				move = gap.Normalize()
			} else if cast == 0 && i > 35 {
				move = gap.Normalize().Perp().Mul(.45)
			}
			if err = w.ApplyInput(h.ID, p.Input{Epoch: before.Training.Epoch, Sequence: uint32(i + 1), Move: move, Aim: gap.Normalize()}); err != nil {
				t.Fatal(err)
			}
			if cast == 0 && firstAttack > 0 && before.Tick >= firstAttack+40 && nearest <= 4.9 {
				apply(p.Action{Kind: p.ActionAbility, Slot: p.SlotQ})
				cast = w.Tick
				after := w.Snapshot()
				if !slices.ContainsFunc(after.Enemies, func(e p.EnemyState) bool { return e.Kind == p.Spearman && !e.Dead && e.State == "stunned" }) {
					t.Fatal("actual Shout hit no target")
				}
				save("stomp-start", after)
			}
			w.Step(config.FixedDelta)
			s = w.Snapshot()
			if cast > 0 {
				age := s.Tick - cast
				stunned := slices.ContainsFunc(s.Enemies, func(e p.EnemyState) bool { return e.Kind == p.Spearman && !e.Dead && e.State == "stunned" })
				shown := slices.ContainsFunc(s.Enemies, func(e p.EnemyState) bool { return e.Kind == p.Spearman && enemyStunVisible(s, e) })
				if shown != stunned {
					t.Fatal("new stun effect disagrees with actual state", age, shown, stunned)
				}
				if age >= 6 && age <= 10 {
					if !stunned {
						t.Fatal("stun expired too soon")
					}
					if !slices.ContainsFunc(s.Areas, func(a p.Area) bool { return a.Skill == p.Shout && a.Owner == h.ID && a.CastTick == cast }) {
						t.Fatal("shout FX did not use stamped server cast")
					}
					save("stomp-ripple", s)
				}
				if age >= 24 && stunned {
					save("stun-target", s)
				}
				if age >= 44 && !stunned {
					save("target-clear", s)
					break
				}
			}
		}
		for _, name := range []string{"hub", "self-stun", "self-clear", "spear-ready", "spear-strike", "stomp-start", "stomp-ripple", "stun-target", "target-clear"} {
			if !seen[name] {
				t.Fatalf("actual training scene missing %s, seen %v", name, seen)
			}
		}
		t.Logf("%dx%d actual spear/shout/stun tick %d scenes %v", width, height, cast, seen)
		r := New()
		r.InstallMap(1, pub)
		r.Run.Mode = "training"
		for range 2 {
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				for _, sc := range scenes {
					s := sc.s
					r.cameraInitialized = false
					r.UpdateCamera(s, 1, 1)
					if sc.name == "hub" {
						for _, page := range []int{0, 1} {
							ui := Menu{TrainingOpen: true, trainingPage: page}
							r.Draw(s, 1, s.Players[0].Position, nil, func() {
								ui.TrainingPanel(s, s.Players[0], func(p.Action) { t.Fatal("unexpected action") })
								captureMenuSize(t, fmt.Sprintf("stomp-menu-%d-%s-%d-%s", page, lang, width, r.Mode()), width, height)
							}, "")
						}
						continue
					}
					r.Draw(s, 1, s.Players[0].Position, nil, func() {
						captureMenuSize(t, fmt.Sprintf("stomp-%s-%s-%d-%s", sc.name, lang, width, r.Mode()), width, height)
					}, "")
				}
			}
			r.ToggleMode("")
		}
		r.Close()
	}
}
