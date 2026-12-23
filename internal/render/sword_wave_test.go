package render

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

var swordWaveScenes = []string{"group", "avatar", "wall", "miss"}

// Static targets in the starting room let the capture and the HP checks
// use the same server snapshots. Only the Guardian's third hit is filmed.
func swordWaveScene(t *testing.T, name string) *simulation.World {
	t.Helper()
	w := simulation.NewWorld(42)
	if err := w.AddPlayer(1, "Aster", p.Guardian); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	h.Upgrades[p.Upgrade{Ability: p.BasicAttack, Rarity: "Legendary"}] = true
	h.Position = p.Vec2{X: -3}
	h.Aim = p.Vec2{X: 1}
	if name == "wall" {
		h.Position = p.Vec2{Y: 2}
		h.Aim = p.Vec2{Y: 1}
		w.Dungeon.Doors["start_out"].Closed = true
	}
	if name == "avatar" {
		h.AvatarUntil = 10
	}
	target := func(id p.EntityID, x, y float32) {
		pos := h.Position.Add(h.Aim.Mul(x)).Add(h.Aim.Perp().Mul(y))
		w.Enemies[id] = &simulation.Enemy{ID: id, Kind: p.SkeletonWarrior, RoomID: "start", HP: 200, MaxHP: 200, Radius: .4, Position: pos, Aim: h.Position}
	}
	target(10, 1.35, -.5)
	target(11, 4.2, 0)
	target(12, 5.55, .6)
	target(13, 5.45, -.66)
	swings := 3
	if name == "miss" {
		swings++
	}
	aim := h.Aim
	for i := 1; i <= swings; i++ {
		h.Aim = aim
		if name == "miss" && i == 2 {
			h.Aim = aim.Mul(-1)
		}
		if err := w.ApplyAction(1, p.Action{Kind: p.ActionAttack, Sequence: uint32(i)}); err != nil {
			t.Fatal(err)
		}
		for !h.AttackHitDone || (i < swings && h.AttackCooldown > 0) {
			w.Step(config.FixedDelta)
			if w.Tick > 80 {
				t.Fatal("missing contact")
			}
		}
	}
	s := w.Snapshot()
	if len(s.Areas) != 1 || s.Areas[0].Skill != p.BasicAttack || len(s.Areas[0].Path) != 2 || s.Areas[0].Path[0] != h.Position {
		t.Fatal(s.Areas)
	}
	end := s.Areas[0].Path[1]
	want := float32(185)
	if name == "wall" {
		want = 200
		if end.Y < 5.7 || end.Y > 5.8 || w.Dungeon.LineClear(h.Position, w.Enemies[11].Position) {
			t.Fatal("door did not clip wave", end)
		}
	} else if end != h.Position.Add(h.Aim.Mul(6)) {
		t.Fatal("range", end)
	}
	near := float32(200 - 18 - 20 - 28 - 15)
	if name == "avatar" {
		near = 200 - (18+20+28)*1.5 - 15
	} else if name == "miss" {
		near = 200 - 18 - 28 - 18 - 15
	}
	for id, hp := range map[p.EntityID]float32{10: near, 11: want, 12: want, 13: 200} {
		if got := w.Enemies[id].HP; got != hp {
			t.Fatalf("%s target %d HP %g want %g", name, id, got, hp)
		}
	}
	return w
}

func TestSwordWaveSnapshots(t *testing.T) {
	for _, name := range swordWaveScenes {
		w := swordWaveScene(t, name)
		s := w.Snapshot()
		a := s.Areas[0]
		for i := range 11 {
			got := waveVertices(t, w.Dungeon, a, frameTime(s))
			if len(got) == 0 || !slices.Equal(got, waveVertices(t, w.Dungeon, w.Snapshot().Areas[0], frameTime(s))) {
				t.Fatalf("%s frame %d empty or changed on replay", name, i)
			}
			w.Step(config.FixedDelta)
			s = w.Snapshot()
		}
		if len(s.Areas) != 0 || len(waveVertices(t, w.Dungeon, a, frameTime(s))) != 0 {
			t.Fatal("expired wave")
		}
	}
}

func TestSwordWaveLaunch(t *testing.T) {
	d := dungeon.Standard()
	a := p.Area{Skill: p.BasicAttack, Path: []p.Vec2{{}, {X: 6}}, Radius: .6, Until: .35}
	front := func(age float32, tip point3) float32 {
		var x float32
		swordWaveMesh(d, a, age, tip, func(u, v, w, z point3, _ color.RGBA) {
			x = max(x, u.X, v.X, w.X, z.X)
		})
		return x
	}
	tip := v3(2.58, 1.3, .09)
	if front(0, tip) != tip.X || front(.12, tip) != front(.12, point3{}) || front(.29, tip) != 6 {
		t.Fatal("wave must launch at the projected tip, detach and reach the endpoint")
	}
	a.Path[1].X = 3.78 // Avatar at a nearby gate.
	tip.X = 2.8
	for _, fps := range []int{30, 60, 120} {
		last := float32(0)
		for i := 0; float32(i)/float32(fps) < .35; i++ {
			x := front(float32(i)/float32(fps), tip)
			if x < last || x > a.Path[1].X {
				t.Fatalf("%d fps: invalid travel %g -> %g", fps, last, x)
			}
			last = x
		}
	}
}

func waveVertices(t *testing.T, d *dungeon.Dungeon, a p.Area, now float32) []point3 {
	t.Helper()
	origin := a.Path[0]
	delta := a.Path[1].Sub(origin)
	dir := delta.Normalize()
	var points []point3
	swordWaveMesh(d, a, now, point3{}, func(v0, v1, v2, v3 point3, c color.RGBA) {
		for _, v := range []point3{v0, v1, v2, v3} {
			at := p.Vec2{X: v.X, Y: v.Z}
			rel := at.Sub(origin)
			x, y := rel.Dot(dir), rel.Dot(dir.Perp())
			if x < -.0001 || x > delta.Length()+.0001 || y < -a.Radius-.0001 || y > a.Radius+.0001 || !d.LineClear(origin, at) {
				t.Fatalf("escaped damage lane at %v, path %v", at, a.Path)
			}
			points = append(points, v)
		}
	})
	return points
}

func TestSwordWaveCorner(t *testing.T) {
	d := dungeon.Standard()
	a := p.Area{Skill: p.BasicAttack, Path: []p.Vec2{{X: 1.75, Y: 2}, {X: 1.75, Y: 8}}, Radius: .6, Until: .35}
	if d.LineClear(a.Path[0], p.Vec2{X: 2.3, Y: 7}) {
		t.Fatal("missing corner")
	}
	for i := range 21 {
		if len(waveVertices(t, d, a, float32(i)/60)) == 0 {
			t.Fatal("missing wave", i)
		}
	}
	for _, other := range []p.Area{
		{Skill: p.Cleave, Path: a.Path, Radius: 4.5, Until: .35},
		{Skill: p.BasicAttack, Path: a.Path, Until: .35},
		{Skill: p.BasicAttack, Path: a.Path, Radius: .6, Until: 1},
	} {
		if len(waveVertices(t, d, other, .1)) != 0 {
			t.Fatal("unrelated or future effect", other)
		}
	}
}

func TestSwordWaveFrames(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" || dir == "" {
		t.Skip("requires GL and capture directory")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1100, 560, "Sword wave")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	r := New()
	defer r.Close()
	for pass := range 2 {
		if pass == 1 {
			r.ToggleMode("assets/stylized")
		}
		for _, name := range swordWaveScenes {
			w := swordWaveScene(t, name)
			r.InstallMap(1, w.Dungeon)
			h := w.Players[1]
			r.cameraTarget = worldPosition(h.Position.Add(h.Aim.Mul(3)), .65)
			r.camera = rl.Camera3D{Target: r.cameraTarget, Position: rl.Vector3Add(r.cameraTarget, worldPosition(h.Aim.Perp().Mul(6), 9)), Up: v3(0, 1, 0), Fovy: 29}
			for i := range 12 {
				s := w.Snapshot()
				s.RunID = 1
				r.Draw(s, 1, h.Position.Add(h.Aim.Mul(7)), nil, func() {
					if i == 0 && r.effects.swordTip == (point3{}) {
						t.Fatal("missing blade socket", r.Mode(), name)
					}
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					file := filepath.Join(dir, fmt.Sprintf("%s-%s-%02d.png", r.Mode(), name, i))
					if !rl.ExportImage(*im, file) {
						t.Fatal(file)
					}
				}, "")
				w.Step(config.FixedDelta)
			}
		}
	}
}
