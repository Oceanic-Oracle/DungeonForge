package render

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAegisFrames(t *testing.T) {
	dir := os.Getenv("AEGIS_FRAMES")
	if dir == "" {
		t.Skip("requires GL")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Aegis")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	w, err := simulation.NewWorldWithLayout(260026, dungeon.TrainingLayout(260026))
	if err != nil {
		t.Fatal(err)
	}
	for i, k := range []p.ClassID{p.Guardian, p.Cleric, p.Ranger} {
		if err := w.AddPlayer(p.EntityID(i+1), string(k), k); err != nil {
			t.Fatal(err)
		}
	}
	r := New()
	defer r.Close()
	for range 2 {
		for _, sz := range [][3]int{{800, 540, 30}, {1280, 720, 60}} {
			fps := sz[2]
			rl.SetWindowSize(sz[0], sz[1])
			for _, name := range []string{"solo", "party", "rare", "wall", "renew", "basic"} {
				r.InstallMap(0, w.Dungeon)
				s := w.Snapshot()
				c := p.Vec2{Y: 2}
				if name == "wall" {
					c = p.Vec2{X: 3, Y: -7.35}
				}
				radius := float32(4)
				if name == "rare" {
					radius = 6
				}
				if name == "solo" {
					s.Players = s.Players[:1]
				}
				for j := range s.Players {
					h := &s.Players[j]
					h.Position = c.Add([]p.Vec2{{}, {X: -2, Y: 1}, {X: 5}}[j])
					if name == "wall" && j == 1 {
						h.Position = p.Vec2{X: 1, Y: -9}
					}
					h.Aim = p.Vec2{Y: 1}
					h.ShieldUntil = 0
				}
				if name == "wall" && w.Dungeon.LineClear(c, s.Players[1].Position) {
					t.Fatal("missing wall")
				}
				q := c.Add(p.Vec2{X: -1, Y: 2})
				s.Enemies = []p.EnemyState{{Kind: p.SkeletonArcher, Trait: p.ThunderMark, ID: 80, RoomID: "hub", HP: 80, MaxHP: 100, Position: c.Add(p.Vec2{X: 2, Y: 2}), Aim: p.Vec2{Y: -1}}}
				s.TraitAreas = []p.TraitArea{{Source: 80, Kind: p.ThunderMark, Start: 298, Until: 328, Locked: true, Position: q}}
				for i := -1; i <= 4*fps; i++ {
					if name != "party" && i > fps/3 {
						break
					}
					s.Tick = uint64(300 + i*30/fps)
					s.FrameOffset = float32(i)/float32(fps) - float32(int(s.Tick)-300)/30
					s.Areas = nil
					if i >= 0 && i < 3*fps/5 {
						s.Areas = []p.Area{{Skill: p.Aegis, Center: c, Radius: radius, Until: 10.6}}
						if name == "basic" {
							s.Areas = nil
							if i*10 < 3*fps {
								s.Areas = []p.Area{{Skill: p.Aegis, Center: s.Players[1].Position, Radius: .7, Until: 10.3}}
							}
						}
					}
					for j := range s.Players {
						h := &s.Players[j]
						if name == "renew" && i < 0 {
							h.ShieldUntil = 11
						}
						if i >= 0 && name != "basic" && h.Position.Distance(c) <= radius && w.Dungeon.LineClear(c, h.Position) {
							h.ShieldUntil = 14
						}
					}
					r.UpdateCamera(s, 1, 1/float32(fps))
					r.Draw(s, 1, c.Add(p.Vec2{Y: 3}), nil, func() {
						if i >= 0 {
							wantOutline := name != "basic" && i < 4*fps
							if (len(r.outline.parts) > 0) != wantOutline || wantOutline && (r.outline.mask.Texture.Width != int32(sz[0]) || r.outline.mask.Texture.Height != int32(sz[1])) {
								t.Fatalf("%s frame %d: unexpected shield mask", name, i)
							}
						}
						if name == "solo" && i == 0 && (r.effects.shields[1] == nil || r.effects.shields[1].anchor == (point3{})) {
							t.Fatal("missing shield anchor")
						}
						if (i >= 4*fps) != (r.effects.shields[1] == nil) && name == "party" && i >= 0 {
							t.Fatalf("shield at %d/%d", i, fps)
						}
						if i != 0 && i != fps/6 && i != fps/3 && i != fps/2 && i != 3*fps/5 && i != 4*fps-1 && i != 4*fps {
							return
						}
						rl.DrawRenderBatchActive()
						im := rl.LoadImageFromScreen()
						defer rl.UnloadImage(im)
						f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%d-%s-%03d.jpg", r.Mode(), sz[0], name, i)))
						if err != nil {
							t.Fatal(err)
						}
						defer f.Close()
						if err = jpeg.Encode(f, im.ToImage(), &jpeg.Options{Quality: 94}); err != nil {
							t.Fatal(err)
						}
					}, "")
				}
			}
		}
		r.ToggleMode("")
	}
}
