package render

import (
	"image"
	"image/gif"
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

// Optional real-time previews from training snapshots. Shots use a fixed
// camera and sample every other simulation tick regardless of GPU speed.
func Test46ASkillReel(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_SKILL_REELS")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL and a capture directory")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(880, 540, "Skill reels")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	previous := russian
	SetLanguage("ru")
	defer func() { russian = previous }()
	r := New()
	defer r.Close()
	colors, table := captureColors()
	var scene uint64
	var changes gif.GIF
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		var film gif.GIF
		for _, id := range config.UpgradeableSkills[class] {
			if expandedVisuals[id] == nil {
				continue
			}
			w, err := simulation.NewWorldWithLayout(p.TrainingSeed, dungeon.TrainingLayout(p.TrainingSeed))
			if err != nil {
				t.Fatal(err)
			}
			w.EnableTraining("off")
			if err = w.AddPlayer(1, "Hero", class); err != nil {
				t.Fatal(err)
			}
			h := w.Players[1]
			h.Position = p.Vec2{X: -2.3}
			h.RoomID = "hub"
			origin := h.Position
			distance := float32(4.3)
			switch id {
			case p.ShieldBash, p.IronStep, p.Riposte, p.CenserSweep:
				distance = 1.85
			case p.Wallpin:
				distance = 3.1
			case p.VotiveThread, p.ChainGrasp, p.RoyalFalcon:
				distance = 5.5
			}
			aim := origin.Add(p.Vec2{X: distance})
			spawn := func(id p.EntityID, q p.Vec2) {
				w.Enemies[id] = &simulation.Enemy{ID: id, RoomID: "hub", Kind: p.SkeletonWarrior, HP: 900, MaxHP: 900, Radius: .42, Position: q, Aim: origin, State: "stunned", StateLeft: 5}
			}
			spawn(91, aim)
			if id == p.Flintskip || id == p.SeraphDescent {
				spawn(92, aim.Add(p.Vec2{X: -1, Y: -2.1}))
				spawn(93, aim.Add(p.Vec2{X: -1, Y: 2.1}))
			}
			if id == p.SunNeedle || id == p.VotiveThread {
				spawn(92, origin.Add(p.Vec2{X: 2.4}))
			}
			epoch := w.Snapshot().Training.Epoch
			send := func(a p.Action) {
				a.Sequence = h.LastActionSequence + 1
				a.Epoch = epoch
				if err := w.ApplyAction(1, a); err != nil {
					t.Fatal(id, err)
				}
			}
			send(p.Action{Kind: p.ActionTraining, Command: "bind", Slot: p.SlotQ, Upgrade: p.Upgrade{Ability: id}})
			m, err := w.Dungeon.Public().Install()
			if err != nil {
				t.Fatal(err)
			}
			scene++
			r.InstallMap(scene, m)
			r.cameraInitialized = false
			r.UpdateCamera(w.Snapshot(), 1, 1)
			focus := origin.Add(p.Vec2{X: distance * .5})
			if id == p.HareTurn || id == p.LastBastion || id == p.CenserSweep {
				focus = origin
			}
			r.camera.Target = worldPosition(focus, .9)
			r.camera.Position = rl.Vector3Add(r.camera.Target, v3(2.1, 6.8, 9.5))
			r.camera.Fovy = 42
			if id == p.JudgmentBell || id == p.SeraphDescent {
				r.camera.Target = worldPosition(aim, 1.15)
				r.camera.Position = rvAdd(r.camera.Target, v3(10, 8.5, 4))
				r.camera.Fovy = 47
				if id == p.SeraphDescent {
					r.camera.Target.Y = 2.75
					r.camera.Position = rvAdd(r.camera.Target, v3(11.5, 9.5, 4))
				}
			}
			duration := 36
			if id == p.VotiveThread || id == p.SeraphDescent || id == p.PilgrimOil {
				duration = 68
			}
			highlight := id == p.ShieldBash || id == p.IronStep || id == p.SeraphDescent
			seen := false
			for tick := -6; tick < duration; tick++ {
				if tick == 0 {
					send(p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, HasAim: true, AimPoint: aim})
				}
				if tick == 24 && id == p.PilgrimOil {
					w.Enemies[91].BurnRemaining = 1
					w.Enemies[91].NextBurn = w.Tick + 30
				}
				if tick == 12 && (id == p.FletchingWind || id == p.Riposte || id == p.LastBastion) {
					pos := origin.Add(p.Vec2{X: 3.5})
					w.Projectiles[96] = &simulation.Projectile{ID: 96, OwnerID: 91, Kind: p.Arrow, Hostile: true, Position: pos, SpawnPosition: pos, Velocity: p.Vec2{X: -16}, Life: 1, Damage: 9, Height: 1, Radius: .1}
				}
				if tick == 16 && id == p.QuarryBell {
					w.Projectiles[97] = &simulation.Projectile{ID: 97, OwnerID: 1, Kind: p.Arrow, Position: origin, SpawnPosition: origin, Velocity: p.Vec2{X: 18}, Life: 1, Damage: 14, Height: 1, Radius: .1}
				}
				w.Step(config.FixedDelta)
				if !highlight && tick%2 != 0 {
					continue
				}
				s := w.Snapshot()
				s.Training.Epoch = 0 // Hide training labels in the recording.
				r.Draw(s, 1, aim, nil, func() {
					name := Text(config.Classes[class].Abilities[id].Name)
					rl.DrawRectangle(90, 110, 700, 34, rgb(0x141923))
					drawText(name, 440-textWidth(name, 19)/2, 116, 19, rgb(0xffdb94))
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					pixels := rl.LoadImageColors(im)
					defer rl.UnloadImageColors(pixels)
					frame := image.NewPaletted(image.Rect(0, 0, 700, 318), colors)
					for y := range 318 {
						for x, c := range pixels[(110+y)*880+90 : (110+y)*880+790] {
							frame.Pix[y*700+x] = table[int(c.R>>3)<<10|int(c.G>>3)<<5|int(c.B>>3)]
						}
					}
					film.Image = append(film.Image, frame)
					delay := 7 - len(film.Delay)%3/2
					if highlight {
						delay = 3 + len(changes.Image)%3/2
						changes.Image = append(changes.Image, frame)
						changes.Delay = append(changes.Delay, delay)
					}
					film.Delay = append(film.Delay, delay)
				}, "")
				seen = seen || len(r.skillLight.quads) > 0
			}
			if !seen {
				t.Fatalf("%s produced no light", id)
			}
		}
		writeSkillReel(t, dir, string(class), &film)
	}
	writeSkillReel(t, dir, "changes", &changes)
}
func writeSkillReel(t *testing.T, dir, name string, film *gif.GIF) {
	t.Helper()
	file, err := os.Create(filepath.Join(dir, name+".gif"))
	if err != nil {
		t.Fatal(err)
	}
	err = gif.EncodeAll(file, film)
	if closeErr := file.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
}
