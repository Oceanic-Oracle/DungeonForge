package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
	"os"
	"runtime"
	"testing"
)

func TestGolemKnuckleTracks50E(t *testing.T) {
	for _, state := range []string{config.GolemSweep, config.GolemSlam} {
		duration := uint64(config.GolemSweepTicks)
		if state == config.GolemSlam {
			duration = config.GolemSlamTicks
		}
		e := p.EnemyState{ID: 5, Kind: p.BoneGolem, State: state, PhaseTick: 30, ImpactTick: 30 + duration}
		for _, hz := range []int{30, 60, 144} {
			for i := 0; i <= hz*int(duration)/p.TickRate; i++ {
				age := float64(i*p.TickRate) / float64(hz)
				pose := golemPose(e, 30+age, .21, 0)
				for _, limb := range append(pose.arms[:], pose.legs[:]...) {
					if math.IsNaN(float64(limb.end.X + limb.bend.Y + limb.base.Z)) {
						t.Fatal("invalid pose", state, i)
					}
				}
				if state == config.GolemSweep && age >= float64(duration)-config.GolemSweepContactTicks {
					q := config.GolemFist(float32((age - float64(duration) + config.GolemSweepContactTicks) / config.GolemSweepContactTicks))
					h := pose.arms[1].end
					if (p.Vec2{X: h.X, Y: h.Z}).Distance(q) > .024 {
						t.Fatalf("sweep disconnect age %.2f got %.3f,%.3f want %v", age, h.X, h.Z, q)
					}
				}
			}
		}
		a := golemPose(e, float64(e.ImpactTick), 0, 0)
		e.State += "_end"
		e.PhaseTick, e.ImpactTick = e.ImpactTick, 0
		b := golemPose(e, float64(e.PhaseTick), 0, 0)
		if a != b {
			t.Fatal("contact/recovery discontinuity", state)
		}
		if state == config.GolemSlam {
			for i, k := range []float32{-1, 1} {
				h := a.arms[i].end
				q := config.GolemSlamFist(k)
				if (p.Vec2{X: h.X, Y: h.Z}).Distance(q) > .024 || h.Y > .26 {
					t.Fatal("slam at ground", i, h, q)
				}
			}
		}
	}
}
func TestGolemFrames50E(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const width, height = 816, 544
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(width, height, "Ossuary")
	defer rl.CloseWindow()
	r := New()
	defer r.Close()
	r.Run.Mode = "training"
	w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("")
	if err = w.AddPlayer(1, "Ariadne", p.Guardian); err != nil {
		t.Fatal(err)
	}
	m, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, m)
	room := w.Dungeon.Room("bone_golem")
	c := room.Bounds.Center()
	h := w.Players[1]
	h.Position = c.Add(p.Vec2{X: 1, Y: 1.75})
	var live []p.Snapshot
	for i := range 310 {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		if len(s.Enemies) != 1 {
			t.Fatal("missing actor")
		}
		e := s.Enemies[0]
		if i == 0 || e.State == config.GolemSweep && e.ImpactTick == s.Tick+4 || e.State == config.GolemSlam && e.ImpactTick == s.Tick+7 || e.State == config.GolemSlam+"_end" && e.PhaseTick == s.Tick {
			live = append(live, s)
		}
		if len(live) > 3 && e.State == config.GolemSlam+"_end" {
			break
		}
	}
	if len(live) < 4 {
		t.Fatalf("need both attacks, captured %d", len(live))
	}
	// Sample the *actual* armour loss from an ordinary Guardian. Only move,
	// aim and basic attack after the fixed initial positions (no damage hook).
	duel, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	duel.EnableTraining("off")
	if err = duel.AddPlayer(1, "Ariadne", p.Guardian); err != nil {
		t.Fatal(err)
	}
	fighter := duel.Players[1]
	fighter.Position = c.Add(p.Vec2{X: -1.3, Y: 4})
	gameShots := map[string]p.Snapshot{}
	var prev p.Snapshot
	var bits uint8
	for i := 1; i < 840; i++ {
		duel.Step(config.FixedDelta)
		ss := duel.Snapshot()
		ss.RunID = 1
		var foe p.EnemyState
		nearest := float32(1e6)
		for _, opp := range ss.Enemies {
			if opp.Kind == p.BoneGolem && opp.GolemBreaks != bits {
				bits = opp.GolemBreaks
				gameShots[fmt.Sprintf("hp%02d-before", bits)] = prev
				gameShots[fmt.Sprintf("hp%02d-after", bits)] = ss
			}
			if opp.Kind == p.BoneGolem && (ss.Tick == opp.GolemMantleTick+5 && opp.GolemBreaks == 1 || ss.Tick == opp.GolemBreastTick+5 && opp.GolemBreaks == 3) {
				gameShots[fmt.Sprintf("hp%02d-chips", opp.GolemBreaks)] = ss
			}
			if opp.Dead || opp.State == p.Emerging {
				continue
			}
			d := fighter.Position.Distance(opp.Position)
			if d < nearest || d == nearest && opp.ID < foe.ID {
				foe, nearest = opp, d
			}
		}
		prev = ss
		if len(gameShots) == 6 {
			break
		}
		if foe.ID == 0 {
			continue
		}
		aim := foe.Position.Sub(fighter.Position).Normalize()
		move := aim.Perp().Mul(.73)
		if nearest > 2.42 {
			move = aim
		} else if nearest < 1.6 {
			move = aim.Mul(-.48).Add(aim.Perp().Mul(.72))
		}
		epoch := ss.Training.Epoch
		err = duel.ApplyInput(1, p.Input{Epoch: epoch, Sequence: uint32(i), Move: move, Aim: aim})
		if err != nil {
			t.Fatal(err)
		}
		if fighter.AttackCooldown <= 0 && nearest < 3.12 {
			_ = duel.ApplyAction(1, p.Action{Kind: p.ActionAttack, Epoch: epoch, Sequence: fighter.LastActionSequence + 1, AimPoint: foe.Position, HasAim: true})
		}
	}
	if len(gameShots) != 6 {
		t.Fatalf("missing actual armour pair: %d", len(gameShots))
	}
	defer LoadUIFont()()

	for mode := range 2 {
		r.UpdateCamera(live[0], 1, 1)
		var previous []color.RGBA
		capture := func(name string, s p.Snapshot, close bool) {
			e := s.Enemies[0]
			if close {
				r.cameraTarget = worldPosition(e.Position, 0)
				r.camera.Target = worldPosition(e.Position, 1.42)
				r.camera.Position = rl.Vector3Add(r.camera.Target, v3(2.4, 1.25, 4.9))
				r.camera.Fovy = 42
				if e.State == config.GolemSlam+"_end" {
					r.camera.Position = rl.Vector3Add(r.camera.Target, v3(4.9, 1.10, -1.62))
				}
			} else {
				r.UpdateCamera(s, 1, 1)
			}
			r.updateRoomLighting(s)
			if a := r.stylized; a != nil {
				a.Update(s, r.camera, r.cameraTarget, config.FixedDelta)
				a.RenderShadows(s, r.cameraTarget, r.geometry)
			}
			rl.BeginDrawing()
			rl.ClearBackground(rl.Black)
			rl.BeginMode3D(r.camera)
			r.drawDungeon(s)
			r.drawTelegraphs(s)
			r.drawEntities(s)
			rl.EndMode3D()
			switch name {
			case "intact-portrait", "first-portrait", "second-portrait":
				rl.DrawRenderBatchActive()
				im := captureFramebuffer()
				pixels := rl.LoadImageColors(im)
				if previous != nil {
					changed := 0
					for y := height / 12; y < height*8/9; y++ {
						for x := width / 4; x < 3*width/4; x++ {
							i := y*width + x
							a, b := pixels[i], previous[i]
							if a.R > b.R && a.R-b.R > 12 || b.R > a.R && b.R-a.R > 12 || a.G > b.G && a.G-b.G > 12 || b.G > a.G && b.G-a.G > 12 {
								changed++
							}
						}
					}
					if changed < 600 {
						t.Fatalf("%s %s: detached geometry invisible: %d pixels", r.Mode(), name, changed)
					}
					t.Logf("%s %s: %d changed silhouette/material pixels", r.Mode(), name, changed)
				}
				previous = append(previous[:0], pixels...)
				rl.UnloadImage(im)
			}
			captureMenuSize(t, name+"-"+string(r.Mode()), width, height)
			rl.EndDrawing()
		}
		for _, s := range live {
			e := s.Enemies[0]
			name := e.State
			if e.State != config.GolemSlam && e.State != config.GolemSlam+"_end" && e.State != config.GolemSweep {
				name = "stance"
			}
			capture(name+"-actual", s, true)
		}
		for i, name := range []string{"intact", "first", "second", "break"} {
			s := live[0]
			s.Tick = 130
			s.SwarmTick = 130
			s.Players = nil
			e := s.Enemies[0]
			e.State = "move"
			e.Velocity = p.Vec2{}
			e.Position = c
			e.Aim = c.Add(p.Vec2{X: .20, Y: 1})
			e.GolemBreaks = []uint8{0, 1, 3, 3}[i]
			e.GolemMantleTick = 50
			e.GolemBreastTick = 80
			if i == 3 {
				e.GolemBreastTick = 124
			}
			s.Enemies = []p.EnemyState{e}
			capture(name+"-portrait", s, true)
			s.Players = live[0].Players
			capture(name+"-play", s, false)
		}
		for _, name := range []string{"hp01-before", "hp01-after", "hp01-chips", "hp03-before", "hp03-after", "hp03-chips"} {
			ss := gameShots[name]
			r.cameraInitialized = false
			r.UpdateCamera(ss, 1, 1)
			r.Draw(ss, 1, c, nil, func() { captureMenuSize(t, name+"-game-"+string(r.Mode()), width, height) }, "")
		}

		if mode == 0 {
			r.ToggleMode("")
		}
	}
}
