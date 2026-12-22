package render

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image"

	"image/gif"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestForgeFrames(t *testing.T) {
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
	rl.InitWindow(800, 540, "Forge")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	r := New()
	defer r.Close()
	r.InstallMap(1, dungeon.Standard())
	w := simulation.NewWorld(42)
	if err := w.AddPlayer(1, "Aster", p.Guardian); err != nil {
		t.Fatal(err)
	}
	s := w.Snapshot()
	s.RunID = 1
	hero := &s.Players[0]
	hero.Position = p.Vec2{}
	hero.Aim = p.Vec2{Y: 1}
	var film gif.GIF
	palette, lut := captureColors()
	save := func(name string) {
		file, err := os.Create(filepath.Join(dir, name+"-"+string(r.Mode())+".gif"))
		if err != nil {
			t.Fatal(err)
		}
		err = gif.EncodeAll(file, &film)
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
		film = gif.GIF{}
	}
	frame := func(name string, menu bool, delay int) {
		r.UpdateCamera(s, 1, 1)
		capture := func() {
			if name == "" && delay == 0 {
				return
			}
			rl.DrawRenderBatchActive()
			im := captureFramebuffer()
			defer rl.UnloadImage(im)
			if name != "" && !rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("%s-%s-%d.png", name, r.Mode(), im.Width))) {
				t.Fatal(name)
			}
			if delay > 0 {
				dst := image.NewPaletted(image.Rect(0, 0, int(im.Width), int(im.Height)), palette)
				for i, c := range rl.LoadImageColors(im) {
					dst.Pix[i] = lut[int(c.R>>3)<<10|int(c.G>>3)<<5|int(c.B>>3)]
				}
				film.Image = append(film.Image, dst)
				film.Delay = append(film.Delay, delay)
			}
		}
		if menu {
			r.DrawDealScene(s, 1, capture)
		} else {
			r.Draw(s, 1, hero.Position.Add(hero.Aim.Mul(4)), nil, capture, "")
		}
	}
	for pass := 0; pass < 2; pass++ {
		s.Enemies = nil
		s.Areas = nil
		hero.AvatarUntil = 0
		hero.AttackPending = false
		hero.AttackDuration = 0
		hero.AttackStateLeft = 0
		hero.AttackCooldown = 0
		hero.Position = p.Vec2{}
		hero.Velocity = p.Vec2{}
		s.Curse = p.Curse{Room: hero.RoomID, Open: true, Position: p.Vec2{X: -1.6}}
		hero.Deal = p.Deal{Token: 1, Upgrade: p.Upgrade{Ability: p.Cleave, Rarity: "Epic"}}
		for _, width := range []int{1280, 800} {
			rl.SetWindowSize(width, map[int]int{1280: 720, 800: 540}[width])
			rl.PollInputEvents()
			frame("", false, 0)
			if os.Getenv("AVATAR_CAPTURE") != "" {
				s.Curse = p.Curse{}
				hero.Deal = p.Deal{}
				s.Tick = 330
				hero.AvatarStart = 300
				hero.AvatarUntil = 14
				for _, sign := range []float32{1, -1} {
					hero.Aim = p.Vec2{Y: sign}
					for j := 0; j < 10; j++ {
						frame("", false, 0)
					}
					frame(fmt.Sprintf("pose%g", sign), false, 0)
				}
				continue
			}
			for _, lang := range []string{"en", "ru"} {
				SetLanguage(lang)
				for _, hp := range []int{130, 175} {
					hero.Resources.HP = float32(hp)
					frame(fmt.Sprintf("%s-%d", lang, hp), true, 0)
				}
				deal := hero.Deal
				hero.Deal = p.Deal{}
				frame(lang+"-unavailable", false, 0)
				hero.Deal.Accepted = true
				hero.Resources.MaxHP, hero.Resources.HP = 160, 160
				frame(lang+"-accepted", false, 0)
				hero.Deal = p.Deal{Declined: true}
				hero.Resources.MaxHP, hero.Resources.HP = 180, 175
				frame(lang+"-declined", false, 0)
				hero.Deal = p.Deal{}
				hero.Resources.MaxHP, hero.Resources.HP = 20, 20
				frame(lang+"-low", false, 0)
				hero.Resources.MaxHP, hero.Resources.HP = 180, 175
				hero.Deal = deal
			}
		}
		if os.Getenv("AVATAR_CAPTURE") != "" {
			hero.AvatarUntil = 0
		} else {
			for i := 0; i < 33; i++ {
				s.Tick = uint64(i * 3)
				hero.Position.X = max(0, 4-float32(i)*.27)
				hero.Aim = p.Vec2{X: -1}
				hero.Velocity.X = 0
				if i < 15 {
					hero.Velocity.X = -3
				}
				frame("", i >= 28, 10)
			}
			save("deal")
		}
		hero.Deal = p.Deal{}
		s.Curse = p.Curse{}
		for i := 0; i < 6; i++ {
			s.Enemies = append(s.Enemies, p.EnemyState{ID: p.EntityID(20 + i), Kind: p.SkeletonWarrior, Position: p.Vec2{X: float32(i%3)*2 - 2, Y: 2 + float32(i/3)*2}, Aim: p.Vec2{Y: -1}, HP: 60, MaxHP: 60})
		}
		for _, scene := range []string{"cleave", "spin", "avatar", "rain"} {
			if os.Getenv("AVATAR_CAPTURE") != "" && scene != "avatar" {
				continue
			}
			for i := 0; i < 30; i++ {
				s.Tick = uint64(300 + i)
				s.FrameOffset = 0
				hero.AvatarUntil = 0
				if scene == "spin" {
					hero.AvatarStart = 200
					hero.AvatarUntil = 15
				}
				hero.Aim = p.Vec2{Y: 1}
				hero.Position = p.Vec2{}
				hero.Velocity = p.Vec2{}
				s.Areas = nil
				delay := 3 + i%3/2
				if scene == "rain" {
					s.Tick = uint64(300 + i*2)
					delay = 7 - i%3/2
					if s.Tick < 345 {
						s.Areas = []p.Area{{Owner: 2, Skill: p.Rain, Center: p.Vec2{Y: 2}, CastTick: 225, VolleyCount: 8, Until: 11.5, Radius: 3.5, StrongFinal: true}}
					}
				} else if scene == "avatar" {
					delay = 7 - i%3/2
					s.Tick = uint64(300 + i*2)
					hero.AvatarStart = 301
					hero.AvatarUntil = 11.5
					hero.Position.X = float32(math.Sin(float64(i) * .2))
					hero.Velocity.X = 3 * float32(math.Cos(float64(i)*.2))
					hero.Aim.X = hero.Velocity.X
					if i < 8 {
						hero.Position.Y = float32(i-8) * .1
						hero.Velocity.Y = 1.5
					}
					if i >= 20 {
						hero.Velocity = p.Vec2{}
						hero.Position.X = -.76
						hero.Aim = p.Vec2{Y: -1}
					}
					if i >= 16 {
						hero.Position.X -= 2
					}
					if i >= 16 && i < 22 {
						s.Dashes = []p.DashEffect{{EntityID: 1, StartTick: 332, From: p.Vec2{}, To: p.Vec2{X: -2}}}
					} else {
						s.Dashes = nil
					}
					hero.AttackCooldown = max(0, float32(15-i)/15)
					hero.AttackPending = i >= 6 && i < 15
					hero.AttackDuration = .6
					hero.AttackStateLeft = float32(15-i) / 15
				} else if i >= 3 && i < 20 {
					dir := p.Vec2{Y: 1}
					radius := float32(3.5)
					if scene == "spin" {
						dir = p.Vec2{}
						radius = 4.5
						hero.AvatarUntil = 15
						hero.AvatarStart = 200
					}
					if i > 5 {
						hero.Aim = p.Vec2{X: 1}
					}
					s.Areas = []p.Area{{Owner: 1, Skill: p.Cleave, CastTick: 303, Until: 10.65, Radius: radius, Direction: dir, Path: []p.Vec2{{Y: 1}, {Y: 2}}}}
				}
				name := ""
				if i == 4 || i == 7 || i == 10 || i == 15 || i == 23 || i == 28 {
					name = fmt.Sprintf("%s-%04dms", scene, (s.Tick-300)*1000/30)
				}
				frame(name, false, delay)
			}
			save(scene)
		}
		for i := 0; i < 16; i++ {
			s.Enemies = append(s.Enemies, p.EnemyState{ID: p.EntityID(50 + i), Kind: p.BoneRat, Position: p.Vec2{X: float32(i%8) - 4, Y: float32(i/8) - 3}})
		}
		hero.AvatarUntil = 20
		hero.AvatarStart = 250
		ally := *hero
		ally.Class = p.Ranger
		ally.AvatarUntil = 0
		ally.ID = 2
		ally.Position.X = 2
		s.Players = []p.PlayerState{*hero, ally}
		hero = &s.Players[0]
		for _, fps := range []int{30, 60} {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start := time.Now()
			for i := 0; i < fps; i++ {
				s.Tick = uint64(300 + i*30/fps)
				s.FrameOffset = float32(i*30%fps) / float32(fps*30)
				s.Areas = []p.Area{{Owner: 2, Skill: p.Rain, CastTick: 270, VolleyCount: 8, Until: 13, Radius: 4.5}, {Owner: 1, Skill: p.Cleave, CastTick: 300, Radius: 4.5, Path: []p.Vec2{{Y: 1}}}}
				frame("", false, 0)
			}
			elapsed := time.Since(start)
			runtime.ReadMemStats(&after)
			t.Logf("%s %d Hz %.2f ms/frame %d B/frame heap %.1f MiB", r.Mode(), fps, float64(elapsed.Microseconds())/float64(fps*1000), (after.TotalAlloc-before.TotalAlloc)/uint64(fps), float64(after.HeapAlloc)/1048576)
		}
		s.Players = s.Players[:1]
		r.ToggleMode("")
	}
}
