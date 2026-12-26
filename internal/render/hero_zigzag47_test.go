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

// W held while A and D alternate, with the mouse aimed independently.
func TestHeroGroundZigzagContinuous(t *testing.T) {
	for _, fps := range []float64{30, 60, 144} {
		for _, period := range []float64{.05, .10, .18, .27, .39, .65} {
			for _, aim := range []float32{0, math.Pi / 2, math.Pi, -math.Pi / 2} {
				t.Run(fmt.Sprintf("fps=%g/period=%g/aim=%g", fps, period, aim), func(t *testing.T) {
					var w groundWalk
					var at p.Vec2
					var count [2]int
					var maxReach, maxFrame, maxSeparation float32
					var supportDistance [2]float32
					var maxSupportDistance float32
					for frame := 0; frame < int(8*fps); frame++ {
						dir := p.Vec2{X: 1, Y: 1}.Normalize()
						if int(float64(frame)/fps/period)%2 == 1 {
							dir.X *= -1
						}
						v := dir.Mul(config.PlayerSpeed)
						at = at.Add(v.Mul(float32(1 / fps)))
						old := w
						w.sampleHero(1, 100+float64(frame)/fps*p.TickRate, at, v, aim, false)
						if frame == 0 {
							continue
						}
						for leg := range w.sole {
							reach := w.sole[leg].Distance(at)
							maxReach = max(maxReach, reach)
							maxFrame = max(maxFrame, w.sole[leg].Distance(old.sole[leg]))
							if old.swing[leg] && !w.swing[leg] {
								count[leg]++
								supportDistance[leg] = 0
							}
							if !w.swing[leg] && !old.swing[leg] {
								supportDistance[leg] += v.Length() * float32(1/fps)
								maxSupportDistance = max(maxSupportDistance, supportDistance[leg])
								if old.sole[leg] != w.sole[leg] {
									t.Errorf("planted foot slides")
								}
							}
						}
						maxSeparation = max(maxSeparation, w.sole[0].Distance(w.sole[1]))
					}
					t.Logf("max reach %.3f; max frame %.3f; max feet separation %.3f; contacts %v", maxReach, maxFrame, maxSeparation, count)
					if maxReach > .82 || maxSeparation > 1.24 || maxFrame > float32(3.01*float64(config.PlayerSpeed)/fps) || maxSupportDistance > 1.3 || count[0] < 10 || count[1] < 10 || int(math.Abs(float64(count[0]-count[1]))) > 1 {
						t.Errorf("legs overstretch or do not alternate")
					}
				})
			}
		}
	}
}

// Real game inputs W+A/W+D then S+A/S+D, both renderer paths, actual
// authoritative 30 Hz movement and ordinary interpolated 60 Hz rendering.
func TestHeroGroundActualZigzagFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 450, "47zigzag QA")
	defer rl.CloseWindow()
	defer CloseUI()
	defer LoadUIFont()()
	root := os.Getenv("DUNGEONFORGE_ZIGZAG_FRAMES")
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
			if err = w.AddPlayer(id, string(class), class); err != nil {
				t.Fatal(err)
			}
			w.Players[id].Position = p.Vec2{X: float32(i-1) * 1.8, Y: -4}
		}
		r := New(Options{Renderer: string(mode), DisableShadows: true})
		m, err := w.Dungeon.Public().Install()
		if err != nil {
			r.Close()
			t.Fatal(err)
		}
		r.InstallMap(1, m)
		interp := view.NewInterpolator()
		now := time.Unix(100, 0)
		interp.Add(w.Snapshot(), now)
		type measure struct {
			prev                    groundWalk
			ready                   bool
			contacts                [2]int
			reach, maxFrame, maxSep float32
		}
		stats := map[p.EntityID]*measure{1: {}, 2: {}, 3: {}}
		for tick := 1; tick <= 118; tick++ {
			dir := p.Vec2{X: 1, Y: 1}.Normalize()
			if tick/2%2 == 1 {
				dir.X *= -1
			}
			if tick >= 60 {
				dir.Y *= -1
			}
			for _, hero := range w.Players {
				aim := p.Vec2{X: 1}
				if hero.ID == 2 {
					aim = p.Vec2{Y: 1}
				} else if hero.ID == 3 {
					aim = p.Vec2{X: -1}
				}
				if err = w.ApplyInput(hero.ID, p.Input{Sequence: uint32(tick), Move: dir, Aim: aim}); err != nil {
					r.Close()
					t.Fatal(err)
				}
			}
			w.Step(config.FixedDelta)
			if tick%2 != 0 {
				continue
			}
			now = now.Add(2 * time.Second / 30)
			interp.Add(w.Snapshot(), now)
			for frame := 0; frame < 4; frame++ {
				s := interp.Sample(1, now.Add(time.Duration(frame)*time.Second/60))
				at := s.Players[1].Position
				r.cameraInitialized = false
				r.UpdateCamera(s, 1, 1)
				r.cameraTarget = worldPosition(at, .9)
				r.camera.Target = r.cameraTarget
				r.camera.Position = rl.Vector3Add(r.camera.Target, v3(2.4, 4, 8.5))
				r.camera.Fovy = 42
				r.Draw(s, 1, p.Vec2{X: 1}, nil, func() {
					if root != "" && frame == 2 && (tick == 12 || tick == 24 || tick == 36 || tick == 48 || tick == 60 || tick == 64 || tick == 70 || tick == 90 || tick == 110) {
						rl.DrawRenderBatchActive()
						im := captureFramebuffer()
						defer rl.UnloadImage(im)
						if !rl.ExportImage(*im, filepath.Join(root, fmt.Sprintf("zigzag-%s-%03d.png", mode, tick))) {
							t.Error("capture frame")
						}
					}
				}, "")
				for _, h := range s.Players {
					var gait *groundWalk
					if mode == ModeStylized && r.stylized != nil {
						if pose := r.stylized.actorPoses[h.ID]; pose != nil {
							gait = &pose.walk
						}
					} else {
						gait = r.geometry.walks[h.ID]
					}
					if gait == nil || !gait.hero {
						t.Errorf("missing gait %s %d", mode, h.ID)
						continue
					}
					st := stats[h.ID]
					st.maxSep = max(st.maxSep, gait.sole[0].Distance(gait.sole[1]))
					for leg := range gait.sole {
						st.reach = max(st.reach, gait.sole[leg].Distance(h.Position))
						if st.ready {
							st.maxFrame = max(st.maxFrame, gait.sole[leg].Distance(st.prev.sole[leg]))
							if st.prev.swing[leg] && !gait.swing[leg] {
								st.contacts[leg]++
							}
						}
					}
					st.prev = *gait
					st.ready = true
				}
			}
		}
		for id, st := range stats {
			t.Logf("%s hero=%d max reach %.3f, frame %.3f, separation %.3f, contacts %v", mode, id, st.reach, st.maxFrame, st.maxSep, st.contacts)
			if st.reach > .88 || st.maxFrame > .36 || st.maxSep > 1.3 || st.contacts[0] < 6 || st.contacts[1] < 6 {
				t.Errorf("unstable gait for %s/%d", mode, id)
			}
		}
		r.Close()
	}
}
