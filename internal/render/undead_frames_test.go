package render

import (
	"image"
	"image/gif"
	"math"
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

func TestGhoulStrideAtDifferentRates(t *testing.T) {
	for _, hz := range []int{30, 60, 144} {
		g := PrimitiveGeometry{}
		e := p.EnemyState{Kind: p.Ghoul, State: "move", Velocity: p.Vec2{X: 4.8}}
		for i := 0; i <= hz; i++ {
			e.Position = e.Velocity.Mul(float32(i) / float32(hz))
			e.Aim = e.Position.Add(p.Vec2{X: 1})
			tick := float64(i*p.TickRate) / float64(hz)
			g.swarmFacing(e, tick) // shadow pass
			pose := g.swarmFacing(e, tick)
			if i == hz && (math.Abs(pose.gait-4.8/ghoulStride) > .001 || pose.walk != 1) {
				t.Fatal(hz, pose)
			}
		}
	}
	a, _ := ghoulStep(0)
	b, lift := ghoulStep(.3)
	if math.Abs(float64((a-b)*ghoulScale-.3*ghoulStride)) > .0001 || lift != 0 {
		t.Fatal("support foot slid")
	}
}

func TestSpiritFullCastAndRecovery(t *testing.T) {
	neutral := spiritMotionAt(p.EnemyState{}, 0)
	for _, tc := range []struct {
		name       string
		cast, rest uint64
	}{
		{"scream", config.SpiritScreamWindup, config.SpiritRecovery},
		{"cast_orb", config.SpiritOrbWindup, config.SpiritRecovery},
		{"touch", config.SpiritTouchWindup, config.SpiritRecovery},
		{"veil", config.SpiritVeilTicks, config.SpiritVeilRecovery},
	} {
		a := p.EnemyState{Kind: p.Spirit, State: tc.name, PhaseTick: 40, ImpactTick: 40 + tc.cast}
		end := float64(a.ImpactTick)
		b := p.EnemyState{Kind: p.Spirit, State: tc.name + "_end", PhaseTick: a.ImpactTick}
		if spiritMotionAt(a, 40) != neutral || spiritMotionAt(b, end+float64(tc.rest)) != neutral {
			t.Fatal(tc.name, "idle discontinuity")
		}
		if m := spiritMotionAt(a, end); m == neutral || m != spiritMotionAt(b, end) {
			t.Fatal(tc.name, "release pose dropped", m, spiritMotionAt(b, end))
		}
	}
}

func TestGhoulPoseAtContact(t *testing.T) {
	e := p.EnemyState{Kind: p.Ghoul, State: "leap", PhaseTick: 10, ImpactTick: 10 + config.GhoulWindup + config.GhoulFlight}
	peak := float64(e.PhaseTick) + config.GhoulWindup + config.GhoulFlight*.5
	if m := ghoulMotionAt(e, peak); m.lift != 0 || m.jaw < .9 {
		t.Fatal("stationary bite", m)
	}
	e.Velocity.X = 14
	if m := ghoulMotionAt(e, peak); m.lift < .5 || m.jaw < .9 {
		t.Fatal("leap", m)
	}
	if m := ghoulMotionAt(e, float64(e.ImpactTick)); m.lift != 0 || m.jaw != 0 || m.dive != 1 {
		t.Fatal("bite", m)
	}
	e.State, e.PhaseTick, e.ImpactTick = "claw", 50, 60
	one := ghoulMotionAt(e, 60)
	e.State, e.PhaseTick, e.ImpactTick = "claw_return", 60, 71
	if ghoulMotionAt(e, 60) != one {
		t.Fatal("pose snapped at first strike")
	}
	two := ghoulMotionAt(e, 71)
	if one.twist*two.twist >= 0 || one.rake[0] != 1 || two.rake[1] != 1 {
		t.Fatal(one, two)
	}
}

// A low inspection camera for anatomy and contact timing. Gameplay keeps
// the ordinary camera in TestGhoulFrames and TestSpiritFrames.
func TestUndeadFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const width, height = 864, 486
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(width, height, "Undead motion")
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
	room := w.Dungeon.Room("ghoul")
	c := room.Bounds.Center()
	room.Spawns = room.Spawns[:1]
	room.Spawns[0].Position = c.Add(p.Vec2{X: -6, Y: -1})
	hero := w.Players[1]
	hero.Position = c.Add(p.Vec2{X: 4, Y: .45})
	hero.Aim = p.Vec2{X: -1}
	var frames []p.Snapshot
	names := map[uint64]string{8: "stride", 15: "step"}
	for range 118 {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		if len(s.Enemies) != 1 {
			t.Fatal("missing ghoul")
		}
		frames = append(frames, s)
		e := s.Enemies[0]
		if e.PhaseTick == s.Tick {
			switch e.State {
			case "bite_ready":
				names[e.PhaseTick+config.GhoulTrackTicks+2] = "warning"
			case "land":
				names[e.PhaseTick-3] = "flight"
				names[e.PhaseTick] = "bite"
				names[e.PhaseTick+4] = "land"
			case "claw":
				names[e.ImpactTick-4] = "windup"
				names[e.ImpactTick] = "rake"
			case "claw_return":
				names[e.ImpactTick] = "return"
			}
		}
	}
	if len(names) != 9 {
		t.Fatal("incomplete attack sequence", names)
	}
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	palette, lut := captureColors()
	for range 2 {
		r.UpdateCamera(frames[0], 1, 1)
		var film gif.GIF
		capture := func(s p.Snapshot, name string, moving bool) {
			r.updateRoomLighting(s)
			if a := r.stylized; a != nil {
				a.Update(s, r.camera, r.cameraTarget, config.FixedDelta)
				a.RenderShadows(s, r.cameraTarget, r.geometry)
			}
			rl.BeginDrawing()
			rl.ClearBackground(rl.Black)
			rl.BeginMode3D(r.camera)
			r.drawDungeon(s)
			if moving {
				r.drawTelegraphs(s)
			}
			r.drawEntities(s)
			rl.EndMode3D()
			if name != "" {
				captureMenuSize(t, name+"-"+string(r.Mode()), width, height)
			}
			if moving && dir != "" && r.stylized != nil {
				rl.DrawRenderBatchActive()
				im := rl.LoadImageFromScreen()
				dst := image.NewPaletted(image.Rect(0, 0, width, height), palette)
				for i, c := range rl.LoadImageColors(im) {
					dst.Pix[i] = lut[int(c.R>>3)<<10|int(c.G>>3)<<5|int(c.B>>3)]
				}
				rl.UnloadImage(im)
				film.Image = append(film.Image, dst)
				film.Delay = append(film.Delay, 3+len(film.Delay)%3/2)
			}
			rl.EndDrawing()
		}
		r.cameraTarget = worldPosition(c, 0)
		r.camera.Target = worldPosition(c, .96)
		r.camera.Position = rl.Vector3Add(r.camera.Target, v3(.23, 1.04, 4.85))
		r.camera.Fovy = 30
		portrait := frames[0]
		portrait.Enemies = nil
		portrait.Players = nil
		for i, kind := range []p.EnemyKind{p.Ghoul, p.Spirit} {
			pos := c.Add(p.Vec2{X: float32(i)*1.8 - .9})
			portrait.Enemies = append(portrait.Enemies, p.EnemyState{ID: p.EntityID(770 + i), Kind: kind, Position: pos, Aim: pos.Add(p.Vec2{X: .4 - float32(i)*.78, Y: 1})})
		}
		capture(portrait, "pair", false)
		for _, s := range frames {
			at := s.Enemies[0].Position
			r.camera.Target = worldPosition(p.Vec2{X: min(hero.Position.X-1.6, at.X+2.6), Y: c.Y}, .94)
			r.camera.Position = rl.Vector3Add(r.camera.Target, v3(-.6, 1.82, 6.37))
			r.camera.Fovy = 35
			name := names[s.Tick]
			if r.stylized != nil || name != "" {
				capture(s, name, true)
			}
		}
		save := func(filename string) {
			if len(film.Image) == 0 {
				return
			}
			file, err := os.Create(filepath.Join(dir, filename))
			if err != nil {
				t.Fatal(err)
			}
			err = gif.EncodeAll(file, &film)
			if closeErr := file.Close(); closeErr != nil {
				t.Fatal(closeErr)
			}
			if err != nil {
				t.Fatal(err)
			}
			film = gif.GIF{}
		}
		save("ghoul.gif")
		r.camera.Target = worldPosition(c, 1.09)
		r.camera.Position = rl.Vector3Add(r.camera.Target, v3(.14, 2.92, 4.93))
		r.camera.Fovy = 36
		stills := map[uint64]string{22: "unravel", 30: "wisps", 50: "meal", 84: "remains"}
		for i := uint64(0); i < 114; i++ {
			if r.stylized == nil && stills[i] == "" {
				continue
			}
			s := portrait
			s.Tick = 200 + i
			rat := p.EnemyState{ID: 813, Kind: p.BoneRat, Position: c.Add(p.Vec2{Y: .35})}
			rat.Aim = rat.Position.Add(p.Vec2{X: .2, Y: 1})
			g := p.EnemyState{ID: 811, Kind: p.Ghoul, Position: c.Add(p.Vec2{X: -.95, Y: -.12}), Aim: rat.Position}
			sp := p.EnemyState{ID: 812, Kind: p.Spirit, Position: c.Add(p.Vec2{X: 1.14}), Aim: c.Add(p.Vec2{X: .86, Y: 1})}
			if i >= 10 {
				rat.Dead, rat.State, rat.PhaseTick = true, "dead", 210
				sp.Dead, sp.State, sp.PhaseTick = true, "dead", 210
			}
			const mealEnd = 220 + config.GhoulDevourTicks
			if i >= 20 && s.Tick < mealEnd {
				g.State, g.PhaseTick, g.ImpactTick, g.HealTargetID = "devour", 220, mealEnd, rat.ID
			}
			if i >= 71 {
				g.Dead, g.State, g.PhaseTick = true, "dead", 271
			}
			s.Enemies = []p.EnemyState{g, sp}
			if s.Tick < mealEnd {
				s.Enemies = append(s.Enemies, rat)
			}
			capture(s, stills[i], true)
		}
		save("remains.gif")
		r.ToggleMode("")
	}
}
