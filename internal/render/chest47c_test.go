package render

import (
	"fmt"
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

// Test the *same* transformation used by DrawMesh, not just the angle.
// The previous sign mistake visibly sent the lid through the cavity even
// though the shared logical opening state was correct.
func TestChest47c1PhysicalHingeDirection(t *testing.T) {
	for _, scale := range []float32{.4, 1, 1.6} {
		body := rl.MatrixMultiply(rl.MatrixScale(scale, scale, scale), rl.MatrixTranslate(8, .23, -11))
		hinge := rl.Vector3Transform(v3(0, .7, -.48), body)
		front := v3(0, 0, .96)
		previousZ := hinge.Z + .96*scale
		for i := 0; i <= 100; i++ {
			open := float32(i) / 100
			m := chestLidMatrix(body, open)
			for _, x := range []float32{-.58, 0, .58} {
				got := rl.Vector3Transform(v3(x, 0, 0), m)
				want := rl.Vector3Transform(v3(x, .7, -.48), body)
				if rl.Vector3Distance(got, want) > .0001 {
					t.Fatal("hinge moved", open, got, want)
				}
			}
			edge := rl.Vector3Transform(front, m)
			if edge.Y < hinge.Y-.0001 || edge.Z > previousZ+.0001 {
				t.Fatal("lid clipped down into cavity or moved forwards", open, hinge, edge, previousZ)
			}
			if i == 50 && edge.Y < hinge.Y+.65*scale {
				t.Fatal("mid opening not lifted", edge, hinge)
			}
			if i == 100 && (edge.Y < hinge.Y+.90*scale || edge.Z > hinge.Z-.15*scale) {
				t.Fatal("lid not raised above and behind hinge", edge, hinge)
			}
			previousZ = edge.Z
		}
	}
}

func TestChest47cLidPresentation(t *testing.T) {
	now := 1.0
	r := Renderer{runID: 1}
	r.chest.clock = func() float64 { return now }
	c := &r.chest
	v := &p.Relics{OfferToken: 9, Nearby: p.RelicDrop{Room: "chest", Kind: p.Feather, Rank: 1}}
	h := p.PlayerState{RoomID: "chest", Relics: v}
	s := p.Snapshot{RunID: 1, Chests: []p.Chest{{Room: "chest"}}}
	observe := func() { c.observe(s, h, &r.rats) }
	observe()
	if !r.OpenChest(h) {
		t.Fatal("cannot locally preview")
	}
	now += .52
	c.pending = true
	r.RejectChest()
	now += .6
	observe()
	if c.progress("chest", now) != 0 || len(c.permanent) != 0 {
		t.Fatal("rejected preview became permanent")
	}
	// Receive a peer's successful claim during a partially opened preview.
	if !r.OpenChest(h) {
		t.Fatal("missing personal offer")
	}
	now += .23
	from := c.progress("chest", now)
	s.Chests[0].Opened = true
	observe()
	r.CloseChest()
	if got := c.progress("chest", now); got != from {
		t.Fatal("shared receipt jumped", from, got)
	}
	for range 40 {
		now += .016
		next := c.progress("chest", now)
		if next < from {
			t.Fatal("lid closed after shared claim")
		}
		from = next
	}
	if from != 1 || !r.OpenChest(h) || !r.LidRaised() {
		t.Fatal("personal offer disabled/delayed by peer claim")
	}
	r.CloseChest()
	now += 1
	if c.progress("chest", now) != 1 {
		t.Fatal("cancelled opened chest")
	}
	// A subsequent old/stale snapshot cannot lower the already-open lid.
	s.Chests[0].Opened = false
	observe()
	if c.progress("chest", now) != 1 {
		t.Fatal("late packet reversed the open state")
	}
	s.Chests[0].Opened = true
	fresh := chestArt{clock: c.clock}
	fresh.observe(s, h, &r.rats)
	if fresh.progress("chest", now) != 1 {
		t.Fatal("reconnect replayed previously opened lid")
	}
	if _, appearing := fresh.age("chest", now); appearing {
		t.Fatal("reconnect replayed landing")
	}
	// Legacy maze server compatibility, but not a fresh training instance
	// of the same room ID after center/repeat preserved inventory history.
	s.Chests[0].Opened = false
	v.History = []p.RelicDrop{{Room: "chest", Kind: p.Feather, Rank: 1}}
	legacy := chestArt{clock: c.clock}
	legacy.observe(s, h, &r.rats)
	if legacy.progress("chest", now) != 1 {
		t.Fatal("legacy local history lost")
	}
	s.Training.Epoch = 2
	training := chestArt{clock: c.clock}
	training.observe(s, h, &r.rats)
	if training.progress("chest", now) != 0 {
		t.Fatal("stale training history opened fresh chest")
	}
}

// Draw an actual normal-maze room and authentic server-generated relic
// offers in the same game camera and mesh pipeline as the live client.
func TestChest47cPhysicalFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GPU")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(1280, 720, "47c chest")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer CloseUI()
	defer SetLanguage("ru")
	SetLanguage("ru")
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w, err := simulation.NewWorldWithLayout(15, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Mira", p.Guardian); err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(2, "Ranger", p.Ranger); err != nil {
		t.Fatal(err)
	}
	room := w.Dungeon.Room("m01")
	w.Players[1].Position = room.Bounds.Center()
	w.Step(config.FixedDelta)
	for i := 0; i < 400 && room.State == dungeon.RoomActive; i++ {
		for _, e := range w.Enemies {
			e.Dead = true
		}
		w.Step(config.FixedDelta)
	}
	state := w.Snapshot()
	if len(state.Chests) != 1 || state.Chests[0].Opened {
		t.Fatal("fixture")
	}
	at := state.Chests[0].Position
	w.Players[1].Position = at.Add(p.Vec2{X: 1.55})
	w.Players[2].Position = at.Add(p.Vec2{X: -1.55})
	before := w.Snapshot()
	before.RunID = 1
	h, _ := LocalPlayer(before, 1)
	v := h.Relics
	if err = w.ApplyAction(1, p.Action{Kind: p.ActionClaim, Sequence: 1, Chest: v.Nearby.Room, OfferToken: v.OfferToken, RelicRevision: v.Revision, Choice: 0}); err != nil {
		t.Fatal(err)
	}
	after := w.Snapshot()
	after.RunID = 1
	if !after.Chests[0].Opened {
		t.Fatal("actual claim did not open fixture")
	}
	world, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []Mode{ModeStylized, ModeVoxel} {
		// Run on the GL context's locked OS thread, not t.Run's new goroutine.
		func() {
			r := New(Options{Renderer: string(mode), DisableShadows: false, AssetRoot: "../../assets/stylized"})
			defer r.Close()
			if err := r.ActorLoadError(); err != nil {
				t.Fatal(err)
			}
			r.InstallMap(1, world)
			r.Run.Mode = "maze"
			r.Run.Seed = 15
			now := 1.0
			r.chest.clock = func() float64 { return now }
			r.distance = 11 // ordinary in-game near zoom; no altered art/model geometry
			// Use the same camera for the entire local sequence, with the player
			// positioned alongside the chest instead of concealing the hinge.
			capture := func(s p.Snapshot, id p.EntityID, name string, ui bool) {
				t.Helper()
				hero, _ := LocalPlayer(s, id)
				r.UpdateCamera(s, id, 0.05)
				r.Draw(s, id, at, nil, func() {
					if ui {
						r.DrawChest(hero, func(p.Action) {})
					}
					if dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); dir != "" {
						if err := os.MkdirAll(dir, 0755); err != nil {
							t.Fatal(err)
						}
						rl.DrawRenderBatchActive()
						im := captureFramebuffer()
						defer rl.UnloadImage(im)
						path := filepath.Join(dir, fmt.Sprintf("chest47c-%s-%s.png", mode, name))
						if !rl.ExportImage(*im, path) {
							t.Fatal(path)
						}
						if !ui {
							// Detail crop of the real gameplay framebuffer, not a
							// separately rendered look-dev model.
							q := rl.GetWorldToScreen(worldPosition(at, .72), r.camera)
							x := max(float32(0), min(float32(im.Width-300), q.X-150))
							y := max(float32(0), min(float32(im.Height-260), q.Y-130))
							rl.ImageCrop(im, rl.NewRectangle(x, y, 300, 260))
							if !rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("chest47c-%s-%s-detail.png", mode, name))) {
								t.Fatal(name)
							}
						}
					}
				}, "")
			}
			capture(before, 1, "01-closed", false)
			if !r.OpenChest(h) {
				t.Fatal("could not open")
			}
			now += .10
			capture(before, 1, "02-latch", false)
			now += .19
			capture(before, 1, "03-lifting", false)
			now += .25
			capture(before, 1, "04-open-preview", false)
			if !r.LidRaised() {
				t.Fatal("menu did not appear at fully lifted lid")
			}
			capture(before, 1, "05-personal-offer", true)
			r.chest.pending = true
			post, _ := LocalPlayer(after, 1)
			if r.ChestOpen(after, post) {
				t.Fatal("successful claim left UI open")
			}
			now += .032
			capture(after, 1, "06-claimed-empty", false)
			if r.chest.progress(after.Chests[0].Room, now) != 1 {
				t.Fatal("receipt lowered lid")
			}
			// Real unclaimed peer snapshot, clean renderer windows (like join).
			r.ResetRunWindows()
			r.chest.clock = func() float64 { return now }
			r.cameraInitialized = false
			capture(after, 2, "07-peer-reconnect", false)
			h2, _ := LocalPlayer(after, 2)
			if !r.OpenChest(h2) || !r.LidRaised() {
				t.Fatal("peer cannot claim from already-open chest")
			}
			capture(after, 2, "08-peer-personal-offer", true)
			r.CloseChest()
			now += .6
			capture(after, 2, "09-peer-cancel", false)
			if r.chest.progress(after.Chests[0].Room, now) != 1 {
				t.Fatal("peer cancel lowered lid")
			}
		}()
	}
}
