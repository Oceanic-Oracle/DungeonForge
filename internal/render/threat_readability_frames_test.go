package render

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
	"time"
	"unsafe"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// A deterministic *presentation fixture*: this is not campaign or balance evidence.
// The timeline passes ordinary public snapshot fields through the actual frame
// entry point; no debug visibility, larger colliders or alternate VFX are used.
func threatFrame(layout *dungeon.Dungeon, tick uint64, boss bool) p.Snapshot {
	room := layout.Room("warrior")
	c := room.Bounds.Center()
	at := func(x, y float32) p.Vec2 { return c.Add(p.Vec2{X: x, Y: y}) }
	s := p.Snapshot{RunID: 1, Tick: tick, SwarmTick: float64(tick),
		Rooms: []p.RoomState{{ID: "start", Visited: true, State: dungeon.RoomCleared}, {ID: room.ID, Visited: true, State: dungeon.RoomActive, EnemiesLeft: 4}}}
	for i, class := range []p.ClassID{p.Guardian, p.Cleric, p.Ranger} {
		pos := []p.Vec2{at(.25, 1.2), at(-1.25, 1.3), at(2.4, .85)}[i]
		s.Players = append(s.Players, p.PlayerState{ID: p.EntityID(i + 1), Name: []string{"Guard", "Cleric", "Ranger"}[i], Class: class, RoomID: room.ID, Position: pos, Aim: p.Vec2{Y: -1}, Level: 1,
			Resources: p.Resources{HP: 90, MaxHP: 100, Mana: 35, MaxMana: 50, Ordinary: 2, MaxOrdinary: 2, Heavy: 1, MaxHeavy: 2}})
	}
	// Keep real area boundaries and contact feedback around the actors in both scenes.
	s.Areas = []p.Area{{Owner: 2, Skill: p.Sanctuary, CastTick: 61, Center: at(-.6, .5), Radius: 3.3, Until: 9}}
	pulseAt := tick - tick%17
	s.LightPulses = []p.LightPulse{{Owner: 2, Skill: p.Sanctuary, Tick: pulseAt, Center: at(-.6, .5), Allies: []p.LightContact{{ID: 1, At: s.Players[0].Position}, {ID: 3, At: s.Players[2].Position}}}}
	s.Players[0].AvatarStart = 65
	s.Players[0].AvatarUntil = 9
	s.Players[0].ShieldUntil = 9
	enemy := func(id p.EntityID, kind p.EnemyKind, pos p.Vec2) p.EnemyState {
		return p.EnemyState{ID: id, RoomID: room.ID, Kind: kind, Position: pos, Aim: s.Players[0].Position, HP: 64, MaxHP: 80, State: "move"}
	}
	shot := func(id, owner p.EntityID, kind p.ProjectileKind, start, pos, dir p.Vec2, height, radius float32) {
		s.Projectiles = append(s.Projectiles, p.ProjectileState{ID: id, OwnerID: owner, Kind: kind, SpawnPosition: start, Position: pos, Velocity: dir, Hostile: true, Height: height, Radius: radius, Life: 1.55})
	}
	if boss {
		s.Rooms[1].EnemiesLeft = 1
		e := enemy(99, p.Lich, at(-1.7, -2.5))
		s.Enemies = []p.EnemyState{e}
		act := p.LichVolley
		if tick >= 117 {
			act = p.LichRecover
		}
		k := p.LichState{ID: 99, Phase: 2, Action: act, Start: 96, End: 117, Target: s.Players[0].Position, Origin: e.Position, Direction: p.Vec2{Y: 1}, TargetID: 1,
			Zones: []p.LichZone{{Kind: p.LichCurse, Position: at(2, 1.8), Radius: 1.4, Start: 80, Impact: 105, End: 180}}}
		if act == p.LichRecover {
			k.Start = 117
			k.End = 144
			k.Contact = 117
			k.LastAction = p.LichVolley
		}
		s.Lich = &k
		if tick >= 117 && tick < 128 {
			for i := range 5 {
				dir := p.Vec2{X: .44 + float32(i-2)*.24, Y: 1}.Normalize()
				source := e.Position.Add(dir.Mul(.6))
				travel := float32(tick-117) * config.LichVolleySpeed / 30
				shot(p.EntityID(210+i), 99, p.LichBolt, source, source.Add(dir.Mul(travel)), dir.Mul(config.LichVolleySpeed), 1.38, config.LichVolleyRadius)
			}
		}
		return s
	}
	archer := enemy(70, p.SkeletonArcher, at(-3.2, -1.7))
	nec := enemy(71, p.Necromancer, at(2.5, -2.6))
	corpse := enemy(72, p.SkeletonWarrior, at(-2.2, .30))
	corpse.Dead = true
	corpse.HP = 0
	corpse.State = "dead"
	corpse.PhaseTick = 60
	if tick < 115 {
		archer.State = "shoot"
		archer.PhaseTick = 99
	}
	if tick < 111 {
		nec.State = p.SickleCast
		nec.PhaseTick = 90
		nec.ImpactTick = 111
	}
	if tick >= 111 && tick < 137 {
		from := nec.Position
		dir := p.Vec2{X: -.86, Y: .5}.Normalize()
		span := float32(12) * config.SickleSpeed / 30
		travel := min(span, float32(tick-111)*config.SickleSpeed/30)
		if tick >= 123 {
			travel = max(0, span-float32(tick-123)*config.SickleSpeed/30)
			shot(201, 71, p.SoulSickle, from, from.Add(dir.Mul(travel)), dir.Mul(-config.SickleSpeed), 1.03, config.SickleRadius)
		} else {
			shot(201, 71, p.SoulSickle, from, from.Add(dir.Mul(travel)), dir.Mul(config.SickleSpeed), 1.03, config.SickleRadius)
		}
		s.Projectiles[len(s.Projectiles)-1].Life = config.SickleLife - float32(tick-111)/p.TickRate
	}
	if tick >= 108 && tick < 117 {
		dir := s.Players[0].Position.Sub(archer.Position).Normalize()
		from := archer.Position.Add(dir.Mul(.42))
		shot(202, 70, p.Arrow, from, from.Add(dir.Mul(float32(tick-108)*config.ArcherArrowSpeed/30)), dir.Mul(config.ArcherArrowSpeed), .91, .1)
	}
	if tick >= 132 && tick < 160 {
		nec.State = p.CorpseBlast
		nec.PhaseTick = 132
		nec.ImpactTick = 160
		nec.SwarmPoint = corpse.Position
		nec.HealTargetID = corpse.ID
	}
	if tick >= 160 && tick <= 172 {
		nec.State = p.CorpseBlast + "_end"
		nec.PhaseTick = 160
		nec.SwarmPoint = corpse.Position
	}
	s.Enemies = []p.EnemyState{archer, nec, enemy(73, p.SkeletonWarrior, at(.7, -.8)), enemy(74, p.SkeletonWarrior, at(-.7, -2.0))}
	if tick < 160 {
		s.Enemies = append(s.Enemies, corpse)
	}
	if tick >= 117 && tick < 127 {
		s.Hits = []p.HitEffect{{ID: 1001, TargetID: 1, Tick: 117, Position: s.Players[0].Position, Damage: 15}}
	}
	if tick >= 160 && tick < 170 {
		s.Hits = []p.HitEffect{{ID: 1002, TargetID: 2, Tick: 160, Position: s.Players[1].Position, Damage: 18}}
	}

	return s
}

// Set DUNGEONFORGE_SCREENSHOTS to export the marked timeline frames, or
// DF_49B_MEASURE=1 to log a small local CPU+GPU frame-time sample.
func TestThreatReadabilityFrames49B(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 540, "DungeonForge v19 · threat layers")
	defer rl.CloseWindow()
	rl.SetTargetFPS(0)
	defer LoadUIFont()()
	saved := motion
	defer func() { motion = saved }()
	r := New()
	defer r.Close()
	r.HideRunDialogs = true
	root := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if root != "" {
		if err := os.MkdirAll(root, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		layout := dungeon.Standard()
		r.InstallMap(1, layout)
		r.distance = 14
		for _, reduced := range []bool{false, true} {
			motion.reduced = reduced
			for _, boss := range []bool{false, true} {
				names := map[uint64]string{102: "cue", 110: "arrow-flight", 115: "arrow-near", 117: "arrow-contact", 118: "sickle-out", 122: "sickle-apex", 123: "sickle-turn", 126: "sickle-return", 136: "sickle-catch", 143: "bones-cue", 158: "bones-late", 160: "bones-impact", 170: "bones-fade", 179: "clear"}
				last := uint64(179)
				label := "trio"
				if boss {
					label = "lich"
					last = 135
					names = map[uint64]string{102: "prepare", 116: "release-cue", 117: "birth", 121: "flight", 126: "near", 135: "fade"}
				}
				r.cameraInitialized = false
				for tick := uint64(100); tick <= last; tick++ {
					s := threatFrame(layout, tick, boss)
					r.UpdateCamera(s, 1, 1./30)
					name, save := names[tick]
					if !save && root == "" {
						continue
					}
					r.Draw(s, 1, s.Players[0].Position, nil, func() {
						if !save {
							return
						}
						rl.DrawRenderBatchActive()
						im := captureFramebuffer()
						if im == nil || im.Data == nil {
							t.Fatal("empty framebuffer")
						}
						defer rl.UnloadImage(im)
						buf := unsafe.Slice((*byte)(im.Data), int(im.Width)*int(im.Height)*4)
						var lit int
						for i := 0; i < len(buf); i += 4 {
							if max(buf[i], buf[i+1], buf[i+2]) > 75 {
								lit++
							}
						}
						if lit < 4000 {
							t.Fatalf("invalid scene %s/%d: %d", label, tick, lit)
						}
						if root != "" && !rl.ExportImage(*im, filepath.Join(root, fmt.Sprintf("49B-%s-%s-r%t-%03d-%s.png", r.Mode(), label, reduced, tick, name))) {
							t.Fatal("export")
						}
					}, "")
				}
			}
		}
		if os.Getenv("DF_49B_MEASURE") == "1" {
			for _, dense := range []bool{false, true} {
				s := threatFrame(layout, 115, false)
				if !dense {
					s.Enemies = nil
					s.Projectiles = nil
					s.Areas = nil
					s.LightPulses = nil
					s.Players = s.Players[:1]
					s.Players[0].AvatarUntil = 0
					s.Players[0].ShieldUntil = 0
				}
				samples := make([]time.Duration, 0, 24)
				for i := 0; i < 32; i++ {
					begin := time.Now()
					r.Draw(s, 1, s.Players[0].Position, nil, nil, "")
					if i >= 8 {
						samples = append(samples, time.Since(begin))
					}
				}
				sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
				t.Logf("local-frame %s dense=%t n=%d median=%s p95=%s", r.Mode(), dense, len(samples), samples[len(samples)/2], samples[len(samples)*95/100])
			}
		}
		r.ToggleMode("")
	}
}
