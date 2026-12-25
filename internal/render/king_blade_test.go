package render

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestKingBladeRibbon(t *testing.T) {
	// The effect is the Guardian's regular attack, not his longer Cleave.
	style := coldBladeRibbon()
	if style.life != .065 || style.opacity != .36 || style.inset != .44 || style.tint != rgb(0xc9eaff) {
		t.Fatal("regular Guardian ribbon style changed", style)
	}
	e := p.EnemyState{ID: 99, Kind: p.Morgrave, Position: p.Vec2{X: 1.75, Y: 2.70}}
	start := uint64(90)
	for _, action := range []p.KingAction{p.Sweep, p.KingHew} {
		for _, sign := range []int8{-1, 1} {
			for _, dir := range []p.Vec2{{Y: 1}, {X: 1}, {X: .28, Y: -.96}} {
				duration, recover := uint64(config.KingSweepTicks), uint64(config.KingRecovery)
				if action == p.KingHew {
					duration, recover = config.KingHewTicks, config.KingHewRecovery
				}
				end := start + duration
				k := p.KingState{ID: e.ID, Direction: dir, SwingSide: sign, Action: action, Start: start, End: end, Phase: 1}
				s := p.Snapshot{Tick: start, King: &k}
				if kingBladeRibbon(s, e).count != 0 {
					t.Fatal("windup creates trail")
				}
				s.Tick = end - 1
				s.FrameOffset = .010
				r := kingBladeRibbon(s, e)
				if r.count != 9 {
					t.Fatal("missing cut samples", action, sign, r.count)
				}
				// Every socket belongs to the actual blade and is no older
				// than 65ms. The latest point matches the visible sword.
				yaw := float32(math.Atan2(float64(dir.X), float64(dir.Y)))
				transform := modelTransform(worldPosition(e.Position, 0), v3(morgraveScale, morgraveScale, morgraveScale), yaw)
				for i, pt := range r.points[:r.count] {
					if pt.at > 0 || pt.at < -style.life-.000001 || (i > 0 && pt.at <= r.points[i-1].at) || math.Abs(float64(rl.Vector3Distance(pt.root, pt.tip)-(kingBlade-kingBladeRoot)*morgraveScale)) > .00001 {
						t.Fatalf("invalid blade socket %v at %d: %+v", action, i, pt)
					}
				}
				pose := kingPose(s)
				last := r.points[r.count-1]
				if rl.Vector3Distance(last.tip, rl.Vector3Transform(pose.along(kingBlade), transform)) > .0001 || rl.Vector3Distance(last.root, rl.Vector3Transform(pose.along(kingBladeRoot), transform)) > .0001 {
					t.Fatal("effect detached from visible blade", action, dir, sign)
				}
				if a := testing.AllocsPerRun(30, func() { kingBladeRibbon(s, e) }); a != 0 {
					t.Fatal("allocates blade samples per frame", a)
				}
				// The buffered interpolation clock and direct fixture must
				// reconstruct the same geometry after skips/reconnects.
				sampled := s
				sampled.Tick += 8
				sampled.FrameOffset = 0
				sampled.SwarmTick = float64(s.Tick) + float64(s.FrameOffset)*p.TickRate
				if other := kingBladeRibbon(sampled, e); other != r {
					t.Fatal("history-dependent ribbon", other, r)
				}
				s.Tick = end
				s.FrameOffset = 0
				pre := kingBladeRibbon(s, e)
				k.LastAction, k.Action = action, p.Recover
				k.Start, k.End, k.Contact = end, end+recover, end
				post := kingBladeRibbon(s, e)
				for i, x := range pre.points[:pre.count] {
					if rl.Vector3Distance(x.tip, post.points[i].tip) > .0001 {
						t.Fatal("trail jumped across contact", action, sign, i)
					}
				}
				s.Tick = end + 1
				if kingBladeRibbon(s, e).count == 0 {
					t.Fatal("no short follow-through", action)
				}
				s.Tick = end + 7
				if kingBladeRibbon(s, e).count != 0 {
					t.Fatal("stale ribbon during recovery", action)
				}
				eDead := e
				eDead.Dead = true
				s.Tick = end
				if kingBladeRibbon(s, eDead).count != 0 {
					t.Fatal("ghost ribbon after death")
				}
			}
		}
	}
}

// Capture the quick forehand, return cut and overhead hew during actual
// training arena play, through the ordinary world renderer in both modes.
func TestMorgraveBladeRibbonFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(1100, 680, "Morgrave • sword arcs")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	w := morgraveTraining(t)
	hero := w.Players[1]
	hero.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{Y: 3})
	r := New()
	defer r.Close()
	d, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, d)
	r.Run.Mode = "training"
	r.Run.Seed = 15
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		k := s.King
		if k == nil {
			continue
		}
		var name string
		if k.Action == p.Sweep && k.End-s.Tick == 1 {
			name = "forehand"
			if k.SwingSide < 0 {
				name = "backhand"
			}
		}
		if k.Action == p.KingHew && k.End-s.Tick == 1 {
			name = "overhead"
		}
		if k.Action == p.Recover && k.LastAction == p.Sweep && s.Tick-k.Contact == 2 && k.SwingSide >= 0 {
			name = "follow"
		}
		if name == "" || seen[name] {
			continue
		}
		for _, e := range s.Enemies {
			if e.ID == k.ID && kingBladeRibbon(s, e).count == 0 {
				t.Fatal("no visible cut", name)
			}
		}
		for range 2 {
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			r.Draw(s, 1, hero.Position, nil, func() { captureMenuSize(t, fmt.Sprintf("ribbon-%s-%s", name, r.Mode()), 1100, 680) }, "")
			r.ToggleMode("")
		}
		seen[name] = true
		if len(seen) == 4 {
			return
		}
	}
	t.Fatal("unfinished cut tape", seen)
}
