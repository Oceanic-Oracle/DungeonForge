package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"dungeonforge/internal/simulation"
	"fmt"
	"math"
	"testing"
	"time"
	"unsafe"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Regression for final world-space rig sockets through ordinary server inputs,
// normal 15 Hz snapshot interpolation and actual color/depth mesh submissions.
// Do not move a hero by hand or fabricate an attack or SwordContact.
func heroInputSocketRegression(t *testing.T, r *Renderer) {
	t.Helper()
	if r.stylized == nil {
		t.Fatal("3D renderer required")
	}
	r.Run.Mode = "training"
	type scenario struct {
		class     p.ClassID
		snapshots []p.Snapshot
	}
	var traces []scenario
	for _, class := range []p.ClassID{p.Cleric, p.Guardian} {
		world, err := simulation.NewWorldWithLayout(p.TrainingSeed, dungeon.TrainingLayout(p.TrainingSeed))
		if err != nil {
			t.Fatal(err)
		}
		world.EnableTraining("")
		if err = world.AddPlayer(1, "Rig regression", class); err != nil {
			t.Fatal(err)
		}
		hero := world.Players[1]
		var seq, actions uint32
		step := func(move, aim p.Vec2, attack bool) p.Snapshot {
			epoch := world.Snapshot().Training.Epoch
			seq++
			if err := world.ApplyInput(1, p.Input{Epoch: epoch, Sequence: seq, Move: move, Aim: aim}); err != nil {
				t.Fatal(err)
			}
			if attack && hero.AttackCooldown <= .00001 && !hero.AttackPending {
				actions++
				if err := world.ApplyAction(1, p.Action{Kind: p.ActionAttack, Epoch: epoch, Sequence: actions}); err != nil {
					t.Fatal(err)
				}
			}
			world.Step(config.FixedDelta)
			snap := world.Snapshot()
			snap.RunID = 1
			return snap
		}
		trace := scenario{class: class}
		idle, forward := p.Vec2{}, p.Vec2{Y: 1}
		if class == p.Cleric {
			// Start, carry forward, strafe, backtrack, turn, stop, cast while moving.
			last := hero.Position
			var distance float32
			for i := 1; i <= 220; i++ {
				move, aim := idle, forward
				attack := false
				switch {
				case i <= 10:
				case i <= 32:
					move = forward
				case i <= 54:
					move = p.Vec2{X: 1}
				case i <= 76:
					move = p.Vec2{Y: -1}
				case i <= 98:
					move = p.Vec2{X: -1}
				case i <= 128:
					move = []p.Vec2{{X: 1, Y: .5}, {X: -1, Y: .5}, {X: -1, Y: -.5}, {X: 1, Y: -.5}}[((i-99)/5)%4]
					aim = p.Vec2{X: 1}
				case i <= 144:
					aim = []p.Vec2{{Y: 1}, {X: 1}, {Y: -1}, {X: -1}}[((i-129)/4)%4]
				case i <= 160:
					aim = p.Vec2{X: 1}
				default:
					move = p.Vec2{Y: .42}
					if i > 190 {
						move.Y = -.42
					}
					aim = p.Vec2{X: 1}
					attack = true
				}
				trace.snapshots = append(trace.snapshots, step(move, aim, attack))
				distance += hero.Position.Distance(last)
				last = hero.Position
				if hero.RoomID != "hub" || hero.Dead {
					t.Fatal("carry fixture left training hub")
				}
			}
			if distance < 8 || actions < 2 {
				t.Fatal("insufficient real movement/casts", distance, actions)
			}
		} else {
			// Walk to the existing training yard, bypassing the solid fountains.
			for _, goal := range []p.Vec2{{X: -1.3, Y: -5}, {X: -1.3, Y: -11.5}, {X: -2.3, Y: -14}, {X: -2.3, Y: -21}, {X: -1.3, Y: -24}, {X: -1.3, Y: -29.5}, {X: -2.3, Y: -32}, {X: -2.3, Y: -39}, {X: -1.3, Y: -42}, {X: -1.3, Y: -48}, {X: 1.28, Y: -57}} {
				for n := 0; ; n++ {
					delta := goal.Sub(hero.Position)
					dist := delta.Length()
					if dist < .13 {
						break
					}
					if n > 180 {
						t.Fatal("training yard route blocked", hero.Position, goal)
					}
					dir := delta.Normalize()
					step(dir.Mul(min(1, dist/.22)), dir, false)
				}
			}
			if hero.RoomID != "yard" {
				t.Fatal("training yard not reached")
			}
			target := p.Vec2{X: 3, Y: -57}
			for i := 1; i <= 120; i++ {
				trace.snapshots = append(trace.snapshots, step(idle, target.Sub(hero.Position).Normalize(), i >= 12))
			}
			if actions < 6 {
				t.Fatal("insufficient real sword attacks", actions)
			}
		}
		traces = append(traces, trace)
	}
	for _, trace := range traces {
		for _, fps := range []int{30, 60, 144} {
			// Keep each replay on the locked OS thread that owns the GL window.
			t.Logf("checking hero input sockets: %s/%dHz", trace.class, fps)
			assertHeroInputSockets(t, r, trace.class, trace.snapshots, fps)
		}
	}
}

// Origin and exact submitted matrix of each final rig part. The observer
// receives values only, so it cannot change the render pass or the mesh.
type heroSocketCapture struct {
	gear, hand, base  rl.Matrix
	gearCount, gloves int
}

func (c *heroSocketCapture) part(part int, m, base rl.Matrix) {
	switch part {
	case gearPart:
		c.gear = m
		c.base = base
		c.gearCount++
	case glovePart:
		c.hand = m
		c.gloves++ // right/weapon hand is drawn after left.
	}
}

func assertHeroInputSockets(t *testing.T, r *Renderer, class p.ClassID, trace []p.Snapshot, fps int) {
	t.Helper()
	layout, err := dungeon.TrainingLayout(p.TrainingSeed).NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, layout)
	s := r.stylized
	rig := s.cryptActors[string(class)]
	if rig == nil {
		t.Fatal("missing authored hero rig", class)
	}
	interp := view.NewInterpolator()
	baseTick := trace[0].Tick
	packets := []p.Snapshot{trace[0]}
	for _, snap := range trace[1:] {
		if snap.Tick%p.SnapshotEvery == 0 {
			packets = append(packets, snap)
		}
	}
	epoch := time.Unix(1, 0)
	frames := int(math.Ceil(float64(trace[len(trace)-1].Tick-baseTick)/p.TickRate*float64(fps))) + 1
	var colorPose, depthPose heroSocketCapture
	s.observeCryptPart = func(name string, shadow bool, part int, m, base rl.Matrix) {
		if name != string(class) {
			return
		}
		if shadow {
			depthPose.part(part, m, base)
		} else {
			colorPose.part(part, m, base)
		}
	}
	defer func() { s.observeCryptPart = nil }()
	pack := 0
	var settled float64
	var steadyFrames, shadowFrames, readbacks int
	minVisible := int(^uint(0) >> 1)
	var lastCycle float64
	contacts := map[uint8]int{}
	seenHits := map[[3]uint64]bool{}
	for fi := 0; fi <= frames; fi++ {
		sec := float64(fi) / float64(fps)
		now := epoch.Add(time.Duration(sec * float64(time.Second)))
		for pack < len(packets) && float64(packets[pack].Tick-baseTick)/p.TickRate <= sec+1e-9 {
			snap := packets[pack]
			interp.Add(snap, epoch.Add(time.Duration(float64(snap.Tick-baseTick)/p.TickRate*float64(time.Second))))
			pack++
		}
		raw := interp.Sample(1, now)
		rawHero, ok := LocalPlayer(raw, 1)
		if !ok {
			t.Fatal("local hero missing")
		}
		raw.Players = []p.PlayerState{rawHero} // isolate, without changing simulation.
		show := r.effects.prepareSwords(raw)
		r.effects.update(show)
		r.effects.fire = &r.flames
		s.effects = &r.effects
		h, ok := LocalPlayer(show, 1)
		if !ok {
			t.Fatal("visual hero missing")
		}
		r.cameraTarget = worldPosition(h.Position, .96)
		r.camera.Target = r.cameraTarget
		r.camera.Position = rl.Vector3Add(r.camera.Target, v3(2.6, 3.8, 5.6))
		r.camera.Fovy = 42
		r.updateRoomLighting(show)
		r.prepareScenes(show)
		r.updateGates(show.Doors, 1/float32(fps))
		var hits []p.HitEffect
		if class == p.Guardian && h.AttackPending {
			for _, hit := range show.Hits {
				if hit.Sword == nil || hit.Sword.Owner != h.ID || hit.Sword.Step != h.SwordStep {
					continue
				}
				key := [3]uint64{hit.Tick, uint64(hit.Sword.Step), uint64(hit.TargetID)}
				if seenHits[key] {
					continue
				}
				seenHits[key] = true
				hits = append(hits, hit)
			}
		}
		s.Update(show, r.camera, r.cameraTarget, 1/float32(fps))
		colorPose, depthPose = heroSocketCapture{}, heroSocketCapture{}
		shadow := fi%fps == 0 || len(hits) > 0
		if shadow {
			s.RenderShadows(show, r.cameraTarget, r.geometry)
		} else {
			s.setInt("shadowsEnabled", 0)
		}
		rl.BeginDrawing()
		rl.ClearBackground(rl.Black)
		rl.BeginMode3D(r.camera)
		s.DrawPlayer(h, show.Tick)
		rl.EndMode3D()
		rl.DrawRenderBatchActive()
		// A CPU-side submission or matching transform does not prove that the
		// driver drew the model. Read before the back buffer is swapped.
		var pixelErr error
		if fi == 0 || fi == fps || len(hits) > 0 {
			var visible int
			visible, pixelErr = isolatedHeroPixels()
			minVisible = min(minVisible, visible)
			readbacks++
		}
		rl.EndDrawing()
		if pixelErr != nil {
			t.Fatalf("%s/%dHz frame %d, contacts %d: %v", class, fps, fi, len(hits), pixelErr)
		}
		if colorPose.gearCount != 1 || colorPose.gloves != 2 {
			t.Fatal("missing final weapon/hand submissions", fi, colorPose.gearCount, colorPose.gloves)
		}
		if shadow {
			shadowFrames++
			if colorPose != depthPose {
				t.Fatal("shadow differs from color final socket", fi)
			}
		}
		gear := rl.Vector3Transform(point3{}, colorPose.gear)
		hand := rl.Vector3Transform(point3{}, colorPose.hand)
		if d := rl.Vector3Distance(gear, hand); d > 1e-5 {
			t.Fatal("visible grip disconnected", fi, d)
		}
		// Check the full visible mesh, not just the socket that may stand high
		// above the shaft, blade or lower limb of the equipment.
		mesh := rig.parts[gearPart]
		if mesh.Vertices == nil || mesh.VertexCount == 0 {
			t.Fatal("missing weapon vertices")
		}
		vertices := unsafe.Slice(mesh.Vertices, int(mesh.VertexCount)*3)
		for j := 0; j < len(vertices); j += 3 {
			y := rl.Vector3Transform(v3(vertices[j], vertices[j+1], vertices[j+2]), colorPose.gear).Y
			if math.IsNaN(float64(y)) || y < 0 {
				t.Fatal("weapon mesh under floor", fi, y)
			}
		}
		if class == p.Cleric {
			walk := s.actorPoses[h.ID].walk
			if fi > 0 && walk.cycle+1e-6 < lastCycle {
				t.Fatal("walking phase reset", fi)
			}
			lastCycle = walk.cycle
			if h.Velocity.Length() > .15 && !h.AttackPending {
				settled += 1 / float64(fps)
				if settled >= .22 {
					steadyFrames++
					grip := rl.Vector3Transform(gear, rl.MatrixInvert(colorPose.base))
					// The original carry bounds are retained: now apply them
					// to the actual rendered weapon, after torso/stance corrections.
					if grip.Z < .3 || grip.X > -.25 || grip.Y < .78 {
						t.Fatal("final cleric running grip", fi, grip)
					}
				}
			} else {
				settled = 0
			}
		}
		for _, hit := range hits {
			progress := 1 - h.AttackStateLeft/h.AttackDuration
			if abs32(progress-.6) > 1e-5 {
				t.Fatal("server contact not at visible contact pose", fi, progress)
			}
			dir := hit.Sword.Direction
			a3 := rl.Vector3Transform(v3(0, .147, 0), colorPose.gear)
			b3 := rl.Vector3Transform(v3(0, 1.139, 0), colorPose.gear)
			a, b := p.Vec2{X: a3.X, Y: a3.Z}, p.Vec2{X: b3.X, Y: b3.Z}
			delta := b.Sub(h.Position)
			forward, lateral := delta.Dot(dir), delta.Dot(dir.Perp())
			// Same centre/reach bounds as the old synthetic fixture, but
			// measured on the final drawn blade during a real server hit.
			if abs32(lateral) > .22 || forward < 1.95 || forward > 2.42 {
				t.Fatal("final sword contact off centre", hit.Sword.Step, forward, lateral)
			}
			var found bool
			for _, enemy := range show.Enemies {
				if enemy.ID != hit.TargetID {
					continue
				}
				found = true
				axis := b.Sub(a)
				if axis.Dot(axis) < 1e-8 {
					t.Fatal("degenerate sword blade")
				}
				nearest := a.Add(axis.Mul(max(0, min(1, enemy.Position.Sub(a).Dot(axis)/axis.Dot(axis)))))
				if gap := enemy.Position.Distance(nearest); gap > config.Monsters[enemy.Kind].Radius {
					t.Fatal("visible sword missed actual contacted target", hit.Sword.Step, gap)
				}
			}
			if !found {
				t.Fatal("authoritative target missing", hit.TargetID)
			}
			contacts[hit.Sword.Step]++
		}
	}
	if shadowFrames < 2 {
		t.Fatal("insufficient shadow checks")
	}
	if class == p.Cleric && steadyFrames < fps {
		t.Fatal("insufficient running samples", steadyFrames)
	}
	if class == p.Guardian {
		for step := uint8(1); step <= 3; step++ {
			if contacts[step] < 2 {
				t.Fatalf("step %d: need two real contacts, got %d", step, contacts[step])
			}
		}
	}
	t.Logf("%s/%dHz: %d rendered frames, %d shadow matches, %d steady samples, actual contacts %v; %d framebuffer samples, at least %d visible hero pixels", class, fps, frames+1, shadowFrames, steadyFrames, contacts, readbacks, minVisible)
}

// Only the centered hero is drawn over black in this fixture. Check a generous
// minimum silhouette rather than a GPU- or antialiasing-specific image hash.
func isolatedHeroPixels() (int, error) {
	im := captureFramebuffer()
	if im == nil || im.Data == nil {
		return 0, fmt.Errorf("no hero framebuffer")
	}
	defer rl.UnloadImage(im)
	if im.Format != rl.UncompressedR8g8b8a8 || im.Width <= 0 || im.Height <= 0 || int(im.Width) != rl.GetRenderWidth() || int(im.Height) != rl.GetRenderHeight() {
		return 0, fmt.Errorf("unexpected hero framebuffer %dx%d, format %v", im.Width, im.Height, im.Format)
	}
	w, h := int(im.Width), int(im.Height)
	raw := unsafe.Slice((*byte)(im.Data), w*h*4)
	for _, i := range []int{0, w - 1, (h - 1) * w, w*h - 1} {
		if raw[4*i] != 0 || raw[4*i+1] != 0 || raw[4*i+2] != 0 {
			return 0, fmt.Errorf("isolated hero background is not clear")
		}
	}
	visible := 0
	for y := h / 4; y < 3*h/4; y++ {
		for x := w / 4; x < 3*w/4; x++ {
			i := 4 * (y*w + x)
			if max(raw[i], raw[i+1], raw[i+2]) > 16 {
				visible++
			}
		}
	}
	if want := max(32, w*h/4000); visible < want {
		return visible, fmt.Errorf("hero missing from framebuffer: %d visible center pixels, need at least %d", visible, want)
	}
	return visible, nil
}
