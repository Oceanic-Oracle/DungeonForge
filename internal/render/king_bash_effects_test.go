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

func TestKingBashEffects(t *testing.T) {
	start, end := uint64(90), uint64(90+config.KingBashTicks)
	e := p.EnemyState{ID: 99, Kind: p.Morgrave, Position: p.Vec2{X: 1.75, Y: 2.70}}
	c := rl.NewCamera3D(v3(4, 8, 7), v3(2, 0, 1), v3(0, 1, 0), 45, rl.CameraPerspective)
	for _, dir := range []p.Vec2{{Y: 1}, {X: 1}, {X: .28, Y: -.96}} {
		k := p.KingState{ID: e.ID, Direction: dir, Action: p.KingBash, Phase: 1, Start: start, End: end}
		s := p.Snapshot{King: &k, Tick: start + 9}
		if kingBashWake(s, e).count != 0 {
			t.Fatal("warning during slow cue")
		}
		s.Tick = end - 1
		s.FrameOffset = .010
		w := kingBashWake(s, e)
		if w.count != 9 {
			t.Fatal("no snap wake", w.count)
		}
		yaw := float32(math.Atan2(float64(dir.X), float64(dir.Y)))
		transform := modelTransform(worldPosition(e.Position, 0), v3(morgraveScale, morgraveScale, morgraveScale), yaw)
		last := w.points[w.count-1]
		if d := rl.Vector3Distance(last.at, rl.Vector3Transform(kingBashHand(s), transform)); d > .0001 {
			t.Fatal("wake detached from free glove", d)
		}
		for i, x := range w.points[:w.count] {
			if x.age < -.000001 || x.age > kingBashWakeLife+.000001 || (i > 0 && x.age >= w.points[i-1].age) {
				t.Fatal("wrong wake age", i, x.age)
			}
		}
		if kingBladeRibbon(s, e).count != 0 {
			t.Fatal("a fist attack emitted a sword ribbon")
		}
		var b kingWakeFX
		b.storage()
		b.bashStroke(w, c)
		if b.count == 0 || b.count > kingWakeVertices {
			t.Fatal("empty or excessive glove effect", b.count)
		}
		if a := testing.AllocsPerRun(30, func() { b.count = 0; b.bashStroke(kingBashWake(s, e), c) }); a != 0 {
			t.Fatal("per-frame heap work", a)
		}
		buffered := s
		buffered.Tick += 8
		buffered.FrameOffset = 0
		buffered.SwarmTick = float64(s.Tick) + float64(s.FrameOffset)*p.TickRate
		if kingBashWake(buffered, e) != w {
			t.Fatal("wake depends on packet clock")
		}
		s.Tick = end
		s.FrameOffset = 0
		before := kingBashWake(s, e)
		k.Action, k.LastAction, k.Contact, k.Start, k.End = p.Recover, p.KingBash, end, end, end+config.KingBashRecovery
		after := kingBashWake(s, e)
		for i, q := range before.points[:before.count] {
			if rl.Vector3Distance(q.at, after.points[i].at) > .0001 {
				t.Fatal("trail jumped across bash contact", dir, i)
			}
		}
		s.Tick = end + 2
		if kingBashWake(s, e).count == 0 {
			t.Fatal("missing follow-through")
		}
		s.Tick = end + 6
		if kingBashWake(s, e).count != 0 {
			t.Fatal("stale wake while sword stays on shoulder")
		}
	}
	// Burst must only appear on an authoritative bash contact, and must
	// use its original contact tick/point, not the current shoved hero.
	h := p.HitEffect{ID: 154, TargetID: 1, Boss: true, BossAction: p.KingBash, Tick: end, Position: p.Vec2{X: 2, Y: 4}, Incoming: p.Vec2{Y: 1}, Damage: config.KingBashDamage}
	s := p.Snapshot{Tick: end}
	origin := kingBashHitOrigin(h)
	if math.Abs(float64(origin.Y-1.99*morgraveScale)) > .0001 {
		t.Fatal("flash off fist height", origin)
	}
	var b kingWakeFX
	b.storage()
	b.bashContact(s, h, c)
	if b.count == 0 || b.count > 130 {
		t.Fatal("wrong flash size", b.count)
	}
	s.Tick = end + 3
	b.count = 0
	b.bashContact(s, h, c)
	if b.count == 0 {
		t.Fatal("missing tiny impact flecks")
	}
	for i := 0; i < b.count; i++ {
		pt := v3(b.xyz[3*i], b.xyz[3*i+1], b.xyz[3*i+2])
		if rl.Vector3Distance(pt, origin) > .65 || pt.Y < .5 {
			t.Fatal("oversized or grounded hit effect", pt, origin)
		}
	}
	for _, that := range []struct {
		s p.Snapshot
		h p.HitEffect
	}{{p.Snapshot{Tick: end - 1}, h}, {p.Snapshot{Tick: end + 6}, h}, {p.Snapshot{Tick: end}, p.HitEffect{Boss: true, BossAction: p.Sweep, Tick: end}}, {p.Snapshot{Tick: end}, p.HitEffect{Boss: false, BossAction: p.KingBash, Tick: end}}} {
		b.count = 0
		b.bashContact(that.s, that.h, c)
		if b.count != 0 {
			t.Fatal("unconfirmed/old/wrong attack flash")
		}
	}
}

// The ordinary stylized hit-accent pass still draws its old marks for
// other attacks, but never a floor circle for this physical bash.
func checkBashContactAccents(t *testing.T, scene *StylizedScene) {
	t.Helper()
	target := rl.LoadRenderTexture(192, 192)
	defer rl.UnloadRenderTexture(target)
	camera := rl.NewCamera3D(v3(0, 12, 3), v3(0, 0, 0), v3(0, 1, 0), 45, rl.CameraPerspective)
	snap := p.Snapshot{Tick: 120, Hits: []p.HitEffect{{Boss: true, BossAction: p.KingBash, Tick: 119, Damage: config.KingBashDamage}}}
	for _, action := range [...]p.KingAction{p.KingBash, p.Sweep} {
		snap.Hits[0].BossAction = action
		rl.BeginTextureMode(target)
		rl.ClearBackground(rl.Black)
		rl.BeginMode3D(camera)
		scene.DrawHitAccents(snap)
		rl.EndMode3D()
		rl.EndTextureMode()
		im := rl.LoadImageFromTexture(target.Texture)
		if im == nil {
			t.Fatal("accent readback failed")
		}
		count := 0
		for _, px := range rl.LoadImageColors(im) {
			if px.R != 0 || px.G != 0 || px.B != 0 {
				count++
			}
		}
		rl.UnloadImage(im)
		if action == p.KingBash && count != 0 {
			t.Fatal("bash painted a contact radius", count)
		}
		if action == p.Sweep && count == 0 {
			t.Fatal("changed another attack's established contact accent")
		}
	}
}

// Record the actual first-phase bash selected by the real encounter. Both
// render modes use the ordinary gameplay camera, not an isolated actor
// turntable. The hero's HP is replenished until a bash is selected only
// to keep unlucky long melee test tapes alive; no boss state is scripted.
func TestMorgraveBashEffectFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(1100, 680, "Morgrave • armored fist")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	w := morgraveTraining(t)
	hero := w.Players[1]
	hero.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{Y: 3})
	r := New()
	defer r.Close()
	checkBashContactAccents(t, r.stylized)
	d, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, d)
	r.Run.Mode = "training"
	r.Run.Seed = 15
	seen := map[string]bool{}
	first := uint64(0)
	var contact uint64
	for i := 0; i < 1800; i++ {
		if first == 0 {
			hero.Resources.HP = hero.Resources.MaxHP
		}
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		k := s.King
		if k == nil {
			continue
		}
		var name string
		if k.Action == p.KingBash && contact == 0 {
			if first == 0 {
				first = k.Start
			}
			age := s.Tick - k.Start
			if age == 10 {
				name = "load"
			}
			if age == config.KingBashTicks-1 {
				name = "snap"
			}
		}
		if k.Action == p.Recover && k.LastAction == p.KingBash {
			contact = k.Contact
			age := s.Tick - contact
			if age == 0 {
				name = "contact"
				confirmed := false
				for _, h := range s.Hits {
					if _, ok := kingBashHitAge(s, h); ok {
						confirmed = true
					}
				}
				if !confirmed {
					t.Fatal("expected actual close boss hit")
				}
			}
			if age == 2 {
				name = "follow"
			}
			if age == 7 {
				name = "rest"
			}
		}
		if name == "" || seen[name] {
			continue
		}
		for range 2 {
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			r.Draw(s, 1, hero.Position, nil, func() { captureMenuSize(t, fmt.Sprintf("bash-%s-%s", name, r.Mode()), 1100, 680) }, "")
			r.ToggleMode("")
		}
		seen[name] = true
		if len(seen) == 5 {
			return
		}
	}
	t.Fatal("could not capture complete bash", seen)
}
