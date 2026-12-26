package render

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestHeroGroundOrdinaryTravel(t *testing.T) {
	for _, fps := range []float64{30, 60, 144} {
		for _, dir := range []p.Vec2{{Y: 1}, {Y: -1}, {X: 1}, {X: -1}, {X: .70710678, Y: .70710678}, {X: -.70710678, Y: -.70710678}} {
			t.Run(fmt.Sprintf("%g-%v", fps, dir), func(t *testing.T) {
				var w groundWalk
				var steps [2]int
				var phaseStart float64
				var travelStart p.Vec2
				minSep := float32(10)
				for j := 0; j < int(3*fps); j++ {
					seconds := float64(j) / fps
					velocity := dir.Mul(config.PlayerSpeed)
					at := velocity.Mul(float32(seconds))
					// At side-on travel this repeatedly crosses ±90°.
					aim := float32(.19 * math.Sin(seconds*9))
					old := w
					w.sampleHero(2, 100+seconds*p.TickRate, at, velocity, aim, false)
					once := w
					w.sampleHero(2, 100+seconds*p.TickRate, at, velocity, aim, false)
					if w != once {
						t.Fatal("shadow/main pass gave different gait")
					}
					if j == int(fps) {
						phaseStart = w.cycle
						travelStart = at
					}
					if j < int(fps) {
						continue
					}
					for leg := range w.sole {
						if old.swing[leg] && !w.swing[leg] {
							steps[leg]++
						}
						if !w.swing[leg] && !old.swing[leg] &&
							(w.sole[leg] != old.sole[leg] || w.soleYaw[leg] != old.soleYaw[leg] || w.height[leg] != 0) {
							t.Fatal("support skated", j, leg, w.sole, old.sole)
						}
						if d := w.sole[leg].Distance(at); d > .68 {
							t.Fatal("overstretched leg", j, d)
						}
					}
					spacing := w.sole[1].Sub(w.sole[0]).Dot(walkSide(w.heading))
					minSep = min(minSep, spacing)
					// Same hip angle is actually used by the block-model renderer.
					hip0, _, _, _ := blockLeg(&w, worldPosition(at, 0), aim, 0, .1)
					hip1, _, _, _ := blockLeg(&w, worldPosition(at, 0), aim, 1, .1)
					mat := modelTransform(worldPosition(at, 0), v3(1, 1, 1), aim)
					x, z := rl.Vector3Transform(hip0, mat), rl.Vector3Transform(hip1, mat)
					actualSide := p.Vec2{X: z.X - x.X, Y: z.Z - x.Z}.Normalize()
					if actualSide.Dot(walkSide(w.heading)) < .9999 {
						t.Fatal("voxel hips did not turn with gait", actualSide, w.heading)
					}
				}
				travel := w.at.Distance(travelStart)
				stride := travel / float32(w.cycle-phaseStart)
				if abs32(stride-2*heroHalfCycle) > .003 || minSep < .18 || abs32(float32(steps[0]-steps[1])) > 1 {
					t.Fatal("shuffle or crossed legs", stride, minSep, steps)
				}
			})
		}
	}
}

func TestHeroGroundTurnStopAndReverse(t *testing.T) {
	var w groundWalk
	var at p.Vec2
	for tick := 0; tick < 200; tick++ {
		dir := p.Vec2{Y: 1}
		aim := float32(0)
		switch {
		case tick < 30:
		case tick < 60:
			dir = p.Vec2{X: 1}
		case tick < 90:
			dir = p.Vec2{X: -1}
		case tick < 110:
			dir = p.Vec2{X: .7071, Y: -.7071}
			aim = math.Pi * .9
		case tick < 135:
			dir = p.Vec2{}
			aim = math.Pi * .9
		case tick < 165:
			dir = p.Vec2{Y: -1}
			aim = math.Pi * .9
		default:
			dir = p.Vec2{}
			aim = 0
		}
		v := dir.Mul(config.PlayerSpeed)
		at = at.Add(v.Mul(config.FixedDelta))
		old := w
		w.sampleHero(1, float64(100+tick), at, v, aim, false)
		if tick == 0 {
			continue
		}
		if sep := w.sole[1].Sub(w.sole[0]).Dot(walkSide(w.heading)); sep < .035 {
			t.Fatalf("crossed: tick %d %.3f heading %.2f step %v", tick, sep, w.heading, w.heroStep.index)
		}
		for leg := range w.sole {
			if !old.swing[leg] && !w.swing[leg] && old.sole[leg] != w.sole[leg] {
				t.Fatalf("planted foot moved tick=%d leg=%d from %v to %v", tick, leg, old.sole[leg], w.sole[leg])
			}
			if d := w.sole[leg].Distance(at); d > .9 {
				t.Fatalf("leg overextends pivot tick=%d leg=%d d=%.3f", tick, leg, d)
			}
			if d := w.sole[leg].Distance(old.sole[leg]); d > .60 {
				t.Fatalf("foot jump tick=%d leg=%d d=%.3f", tick, leg, d)
			}
		}
	}
	for i := range w.sole {
		if w.height[i] > .0001 || w.swing[i] || w.sole[i].Distance(w.at.Add(walkSide(w.heading).Mul(float32(2*i-1)*heroWalkWidth))) > .045 {
			t.Fatal("did not settle at rest", w.sole, w.height, w.heading)
		}
	}
	before := w
	w.sampleHero(1, w.tick+1, w.at.Add(p.Vec2{X: 4}), p.Vec2{}, 0, false)
	if w.heroStep.active || w.sole[0].Distance(before.sole[0]) < 3 {
		t.Fatal("teleport dragged feet")
	}
	w.sampleHero(1, w.tick+1, w.at, p.Vec2{}, 0, true)
	if w.weight != 0 {
		t.Fatal("death stance overridden")
	}
}

// Real 30Hz server movement, rendered interpolation at 60Hz, both graphics
// modes and all three existing class models. No fabricated actor velocity or
// pose timeline: the game processes input and sends its normal Snapshot.
func TestHeroGroundActualMovementFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(880, 495, "47fix hero gait")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	root := os.Getenv("DUNGEONFORGE_GAIT_FRAMES")
	if root != "" {
		if err := os.MkdirAll(root, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []Mode{ModeStylized, ModeVoxel} {
		w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
		if err != nil {
			t.Fatal(err)
		}
		for i, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
			id := p.EntityID(i + 1)
			if err = w.AddPlayer(id, fmt.Sprint(class), class); err != nil {
				t.Fatal(err)
			}
			w.Players[id].Position = p.Vec2{X: float32(i-1)*1.8 - 2.8, Y: -2}
		}
		r := New()
		if r.Mode() != mode {
			r.ToggleMode("")
		}
		m, err := w.Dungeon.Public().Install()
		if err != nil {
			r.Close()
			t.Fatal(err)
		}
		r.InstallMap(1, m)
		link := view.NewInterpolator()
		now := time.Now()
		link.Add(w.Snapshot(), now)
		seen := map[p.EntityID]float64{}
		for tick := 1; tick <= 126; tick++ {
			move := p.Vec2{X: 1}
			aim := p.Vec2{Y: 1}
			switch {
			case tick <= 34:
			case tick <= 64:
				move = p.Vec2{Y: 1}
			case tick <= 92:
				move = p.Vec2{X: -.7071, Y: -.7071}
			case tick <= 113:
				move = p.Vec2{Y: -1}
			default:
				move = p.Vec2{}
			}
			// Aim briefly oscillates across the sidestep boundary.
			if tick <= 34 {
				aim = p.Vec2{X: .12 * float32(math.Sin(float64(tick)*.7)), Y: 1}.Normalize()
			}
			for id := range w.Players {
				if err = w.ApplyInput(id, p.Input{Sequence: uint32(tick), Move: move, Aim: aim}); err != nil {
					r.Close()
					t.Fatal(err)
				}
			}
			w.Step(config.FixedDelta)
			if tick%2 != 0 {
				continue
			}
			now = now.Add(2 * time.Second / 30)
			link.Add(w.Snapshot(), now)
			for j := 0; j < 4; j++ {
				s := link.Sample(1, now.Add(time.Duration(j)*time.Second/60))
				at := s.Players[1].Position
				r.cameraInitialized = false
				r.UpdateCamera(s, 1, 1)
				r.cameraTarget = worldPosition(at, .9)
				r.camera.Target = r.cameraTarget
				r.camera.Position = rl.Vector3Add(r.camera.Target, v3(2.4, 4.0, 7.8))
				r.camera.Fovy = 42
				r.Draw(s, 1, aim, nil, func() {
					if root != "" && j == 2 && (tick == 22 || tick == 26 || tick == 30 || tick == 52 || tick == 78 || tick == 104 || tick == 126) {
						rl.DrawRenderBatchActive()
						im := captureFramebuffer()
						defer rl.UnloadImage(im)
						if !rl.ExportImage(*im, filepath.Join(root, fmt.Sprintf("hero-%s-%03d.png", mode, tick))) {
							t.Error("capture")
						}
					}
				}, "")
				for _, h := range s.Players {
					var gait *groundWalk
					if r.stylized != nil && mode == ModeStylized {
						if pose := r.stylized.actorPoses[h.ID]; pose != nil {
							gait = &pose.walk
						}
					} else {
						gait = r.geometry.walks[h.ID]
					}
					if gait == nil || !gait.hero || gait.weight != 1 {
						t.Errorf("%v missing hero gait %v tick=%d", mode, h.ID, tick)
						continue
					}
					seen[h.ID] = gait.cycle
				}
			}
		}
		for id, cycle := range seen {
			if cycle < 5 {
				t.Errorf("%v class ID %v did not travel: cycle %.2f", mode, id, cycle)
			}
		}
		r.Close()
	}
}
