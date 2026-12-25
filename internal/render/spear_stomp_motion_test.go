package render

import (
	"fmt"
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

// Actual training room with two spear enemies and a normal equipped Shout.
// Real input/actions, ordinary server ticks and interpolated renderer, with
// immortality only so the camera stays available for the demonstration.
func TestSpearAndStompMotionPreview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_SPEAR_STOMP_MOTION")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL capture path")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(960, 540, "DungeonForge — spear and stomp")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Ariadne", p.Guardian); err != nil {
		t.Fatal(err)
	}
	for _, a := range []p.Action{
		{Kind: p.ActionTraining, Epoch: 1, Sequence: 1, Command: "immortal"},
		{Kind: p.ActionTraining, Epoch: 1, Sequence: 2, Command: "bind", Slot: p.SlotQ, Upgrade: p.Upgrade{Ability: p.Shout}},
	} {
		if err = w.ApplyAction(1, a); err != nil {
			t.Fatal(err)
		}
	}
	h := w.Players[1]
	room := w.Dungeon.Room("spears")
	if room == nil {
		t.Fatal("missing training spear room")
	}
	h.Position = room.Bounds.Center().Add(p.Vec2{Y: 4})
	r := New()
	defer r.Close()
	d, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, d)
	r.Run.Mode, r.Run.Seed = "training", 15
	r.distance = 17
	now0 := time.Unix(100, 0)
	interp := view.NewInterpolator()
	count := 0
	var cast uint64
	var firstAttack uint64
	seenStun, expired := false, false
	for i := 0; i < 420; i++ {
		before := w.Snapshot()
		target := room.Bounds.Center()
		var nearest float32 = 1e9
		within := 0
		for _, e := range before.Enemies {
			if e.Dead || e.Kind != p.Spearman || e.RoomID != room.ID {
				continue
			}
			dist := e.Position.Distance(h.Position)
			if dist < nearest {
				nearest = dist
				target = e.Position
			}
			if dist <= 5 {
				within++
			}
			if wind, active := config.SpearTiming(e.State); firstAttack == 0 && wind > 0 && active > 0 {
				firstAttack = before.Tick
			}
		}
		gap := target.Sub(h.Position)
		move := p.Vec2{}
		if nearest > 3.1 {
			move = gap.Normalize()
		} else if cast == 0 && i > 35 {
			move = gap.Normalize().Perp().Mul(.65)
		}
		if err = w.ApplyInput(1, p.Input{Epoch: before.Training.Epoch, Sequence: uint32(i + 1), Move: move, Aim: gap.Normalize()}); err != nil {
			t.Fatal(err)
		}
		// Let the spear pair demonstrate its movement and committed attacks,
		// then cast the actual stun when a victim is in range.
		if cast == 0 && firstAttack > 0 && before.Tick >= firstAttack+58 && within > 0 {
			if err = w.ApplyAction(1, p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, Epoch: before.Training.Epoch, Sequence: h.LastActionSequence + 1}); err == nil {
				cast = w.Tick
			}
		}
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		if cast > 0 {
			stun := false
			for _, e := range s.Enemies {
				if !e.Dead && e.Kind == p.Spearman && e.State == "stunned" {
					stun = true
					break
				}
			}
			seenStun = seenStun || stun
			if seenStun && !stun && s.Tick > cast+40 {
				expired = true
			}
		}
		if i%2 == 0 {
			now := now0.Add(time.Duration(float64(s.Tick) * float64(time.Second) / float64(p.TickRate)))
			interp.Add(s, now)
			for j := 0; j < 4; j++ {
				sample := interp.Sample(1, now.Add(time.Duration(j)*time.Second/60))
				r.UpdateCamera(sample, 1, 1./60)
				r.Draw(sample, 1, h.Position, nil, func() {
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					if !rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("frame-%04d.png", count))) {
						t.Fatal("export failed")
					}
					count++
				}, "")
			}
		}
		if cast > 0 && s.Tick >= cast+62 && expired {
			break
		}
		if cast == 0 && i > 200 {
			t.Fatal("no real shout after spear attack")
		}
	}
	if cast == 0 || firstAttack == 0 || !seenStun || !expired {
		t.Fatal("missing true cast, stun, or expiration", cast, firstAttack, seenStun, expired)
	}
	t.Logf("%d actual frames @60FPS, spear attack tick=%d, stomp tick=%d, target stun and expiry verified", count, firstAttack, cast)
}
