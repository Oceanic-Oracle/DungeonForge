package render

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestRadianceFrames(t *testing.T) {
	dir := os.Getenv("RS_FRAMES")
	if dir == "" {
		t.Skip("requires GL")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Radiance")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	l := dungeon.TrainingLayout(260026)
	w, err := simulation.NewWorldWithLayout(260026, l)
	if err != nil {
		t.Fatal(err)
	}
	for i, k := range []p.ClassID{p.Cleric, p.Guardian, p.Ranger} {
		if err := w.AddPlayer(p.EntityID(i+1), string(k), k); err != nil {
			t.Fatal(err)
		}
	}
	s := w.Snapshot()
	battle := radianceBattle(t)

	r := New()
	defer r.Close()
	r.InstallMap(0, w.Dungeon)
	c := p.Vec2{X: 3, Y: 4}
	for _, sz := range [][3]int{{800, 540, 30}, {1280, 720, 60}} {
		fps := sz[2]
		rl.SetWindowSize(sz[0], sz[1])
		for range 2 {
			r.InstallMap(0, w.Dungeon)
			name := fmt.Sprintf("%s-%d-%d", r.Mode(), sz[0], fps)
			frame := func(i int, save bool) {
				if i < 5*fps {
					u := float32(i) / float32(fps)
					s.Tick = 300 + uint64(i*30/fps)
					s.FrameOffset = u - float32(s.Tick-300)/30
					for j := range s.Players {
						h := &s.Players[j]
						h.Position = c.Add([]p.Vec2{{}, {X: -2, Y: 1}, {X: 2, Y: 1}}[j])
						h.Aim = p.Vec2{Y: -1}
						if j == 1 {
							h.AvatarStart = 296
							h.AvatarUntil = 14
							h.Position.X += float32(math.Sin(float64(u) * 4))
							h.Velocity.X = 4 * float32(math.Cos(float64(u)*4))
							v := radial(float64(u) * 4)
							h.Aim = p.Vec2{X: v.X, Y: v.Z}
						}
					}
					s.Players[0].Position.X -= min(3, max(0, (u-.72)*15))
					s.Enemies = nil
					for j := range 12 {
						pos := c.Add(p.Vec2{X: float32(j%6) - 3, Y: -1.55 - float32(j/6)*1.5})
						e := p.EnemyState{ID: p.EntityID(50 + j), Kind: p.SkeletonWarrior, RoomID: "hub", HP: 80, MaxHP: 100, Position: pos, Aim: p.Vec2{Y: 1}, State: "move"}
						if j == 0 {
							e.Trait = p.BurningTrail
						}
						if j == 3 {
							e.BurnUntil = 11.6
						}
						s.Enemies = append(s.Enemies, e)
					}
					s.TraitAreas = []p.TraitArea{{Source: 50, Kind: p.BurningTrail, Position: c.Add(p.Vec2{X: -1.6, Y: -.7}), Start: 300, Active: u > .25, Until: 356}}
					if u >= 356./30-10 {
						s.TraitAreas = nil
					}
					s.Areas = nil
					if u >= .5 && u < 1.05 {
						s.Areas = append(s.Areas, p.Area{Owner: 1, CastTick: 315, Skill: p.Wave, Center: c, Radius: 4, Until: 11.05})
					}
					if u > .72 && u < 2.3 {
						s.Areas = append(s.Areas, p.Area{Skill: p.Dash, Path: []p.Vec2{c, s.Players[0].Position}, Radius: .6, Until: 12.3})
					}
					if u >= 1.1 && u < 2.1 {
						s.Areas = append(s.Areas, p.Area{Owner: 1, CastTick: 123, Skill: p.Sanctuary, Center: c, Radius: 4, Until: 12.1})
					}
					s.LightPulses = nil
					if u >= .5 && u < 1 {
						s.LightPulses = []p.LightPulse{{Owner: 1, Skill: p.Wave, Tick: 315, Center: c, Allies: []p.LightContact{{ID: 3, At: s.Players[2].Position}}}}
						for _, enemy := range s.Enemies[:6] {
							s.LightPulses[0].Foes = append(s.LightPulses[0].Foes, p.LightContact{ID: enemy.ID, At: enemy.Position})
						}
					}
					if u >= 1.1 {
						tick := uint64(333)
						if u >= 2.1 {
							tick = 363
						}
						s.LightPulses = []p.LightPulse{{Owner: 1, Skill: p.Sanctuary, Tick: tick, Center: c, Allies: []p.LightContact{{ID: 3, At: s.Players[2].Position}}, Foes: []p.LightContact{{ID: 53, At: s.Enemies[3].Position}}}}
					}
					// Second camera cut isolates the torch, a miss and a cleanse.
					if u >= 2.5 {
						if i == fps*5/2 {
							d, err := l.NewDungeon()
							if err != nil {
								t.Fatal(err)
							}
							d.Props = append([]dungeon.Prop(nil), d.Props...)
							d.Props[0].Position = p.Vec2{X: -3, Y: -7}
							r.InstallMap(0, d)
						}
						q := p.Vec2{Y: -4}
						s.Players[0].Position = q
						s.Players[1].Position = q.Add(p.Vec2{X: -2, Y: -1})
						s.Players[2].Position = q.Add(p.Vec2{X: 1.75})
						s.Enemies = nil
						s.Areas = nil
						s.LightPulses = nil
						s.TraitAreas = nil
						if u < 3.17 {
							s.Players[2].RootedUntil = 14
						} else {
							s.Players[2].RootedUntil = 0
						}
						if u >= 3.17 && u < 3.72 {
							s.Areas = []p.Area{{Owner: 1, CastTick: 395, Skill: p.Wave, Center: q, Radius: 4, Until: 13.717}}
							s.LightPulses = []p.LightPulse{{Owner: 1, Tick: 395, Skill: p.Wave, Center: q, Allies: []p.LightContact{{ID: 3, At: s.Players[2].Position}}}}
						}
						if u >= 3.8 {
							s.Enemies = []p.EnemyState{{Kind: p.SkeletonArcher, Trait: p.ThunderMark, ID: 80, RoomID: "hub", HP: 80, MaxHP: 100, Position: q.Add(p.Vec2{X: 3, Y: -2}), Aim: q}}
							s.TraitAreas = []p.TraitArea{{Source: 80, Kind: p.ThunderMark, Start: 391, Until: 427, Locked: true, Position: q.Add(p.Vec2{X: 1, Y: 1})}}
							s.Areas = []p.Area{{Skill: p.Dash, Path: []p.Vec2{q.Add(p.Vec2{X: -3, Y: 1}), q}, Radius: .9, Until: 17}}
							if u >= 4.25 {
								s.LightPulses = []p.LightPulse{{Skill: p.HolyFire, Owner: 1, Tick: 427, Center: s.Enemies[0].Position}}
								s.Enemies[0].BurnUntil = 16
							}
						}
					}
				} else {
					if i == 5*fps {
						r.InstallMap(0, w.Dungeon)
					}
					idx := (i - 5*fps) * 30 / fps
					s = battle[idx]
					s.FrameOffset = float32(i*30%fps) / float32(fps*30)
				}
				r.UpdateCamera(s, 1, 1/float32(fps))
				r.Draw(s, 1, c.Add(p.Vec2{Y: -3}), nil, func() {
					if !save {
						return
					}
					rl.DrawRenderBatchActive()
					im := rl.LoadImageFromScreen()
					defer rl.UnloadImage(im)
					f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%03d.jpg", name, i)))
					if err != nil {
						t.Fatal(err)
					}
					defer f.Close()
					if err = jpeg.Encode(f, im.ToImage(), &jpeg.Options{Quality: 90}); err != nil {
						t.Fatal(err)
					}
				}, "")
			}
			for range 4 {
				frame(24*fps/30, false)
			}
			var a, b runtime.MemStats
			runtime.ReadMemStats(&a)
			start := time.Now()
			for i := range 24 {
				frame((18+i)*fps/30, false)
			}
			elapsed := time.Since(start)
			runtime.ReadMemStats(&b)
			t.Log(name, elapsed/24, (b.Mallocs-a.Mallocs)/24, "alloc/frame", (b.TotalAlloc-a.TotalAlloc)/24, "B/frame")
			r.ResetSession()
			for i := range fps * 9 {
				frame(i, true)
			}
			r.InstallMap(0, w.Dungeon)
			r.ToggleMode("")
			s = w.Snapshot()
		}
	}
}

func radianceBattle(t *testing.T) []p.Snapshot {
	w, err := simulation.NewWorldWithLayout(260026, dungeon.TrainingLayout(260026))
	if err != nil {
		t.Fatal(err)
	}
	for i, k := range []p.ClassID{p.Cleric, p.Guardian, p.Ranger} {
		id := p.EntityID(i + 1)
		if err := w.AddPlayer(id, string(k), k); err != nil {
			t.Fatal(err)
		}
		h := w.Players[id]
		h.Position = []p.Vec2{{}, {X: -2, Y: 1}, {X: 2, Y: 1}}[i]
		h.Resources.HP -= 50
	}
	h := w.Players[1]
	h.Skills[p.SlotQ], h.Skills[p.SlotE] = p.Wave, p.Sanctuary
	h.Upgrades[p.Upgrade{Ability: p.Dash, Rarity: "Rare"}] = true
	h.Upgrades[p.Upgrade{Ability: p.Sanctuary, Rarity: "Legendary"}] = true
	h.Upgrades[p.Upgrade{Ability: p.Wave, Rarity: "Legendary"}] = true
	w.Players[3].RootedUntil = 3
	for j := range 5 {
		id := p.EntityID(180 + j)
		w.Enemies[id] = &simulation.Enemy{ID: id, RoomID: "hub", Kind: p.SkeletonWarrior, HP: 900, MaxHP: 900, Radius: .45, Position: p.Vec2{X: float32(j) - 2, Y: -2.5}, State: "move", Threat: map[p.EntityID]float32{}, AttackCooldown: 20, LungeReadyAt: 20}
	}
	var frames []p.Snapshot
	for i := range 285 {
		var a p.Action
		switch i {
		case 15:
			a = p.Action{Kind: p.ActionAbility, Slot: p.SlotQ}
		case 21:
			h.Aim = p.Vec2{X: -1}
			a = p.Action{Kind: p.ActionDash}
		case 30:
			a = p.Action{Kind: p.ActionAbility, Slot: p.SlotE, HasAim: true, AimPoint: p.Vec2{X: -1}}
		}
		if i == 15 || i == 21 || i == 30 {
			a.Sequence = uint32(i)
			if err := w.ApplyAction(1, a); err != nil {
				t.Fatal(i, err)
			}
		}
		snap := w.Snapshot()
		if i == 15 && (len(snap.LightPulses) == 0 || len(snap.LightPulses[0].Foes) != 5 || len(snap.LightPulses[0].Allies) != 1) {
			t.Fatal(snap.LightPulses)
		}
		if i == 270 && (len(snap.LightPulses) == 0 || snap.LightPulses[0].Tick != 270 || len(snap.Areas) != 0) {
			t.Fatal(snap.LightPulses, snap.Areas)
		}
		if i < 90 || i >= 255 {
			frames = append(frames, snap)
		}
		w.Step(1. / 30)
	}
	return frames
}
func TestRadianceBattle(t *testing.T) { radianceBattle(t) }
