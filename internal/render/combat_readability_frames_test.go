package render

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Freeze public player/enemy snapshots in actual renderer, not a reconstruction of its HUD.
// This is a deliberately crowded presentation fixture, not a campaign encounter probability.
func TestCombatReadabilityFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 540, "DungeonForge combat readability")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer CloseUI()
	defer SetLanguage("en")
	// Hide focus under the skill bar; the test does not depend on host mouse coordinates.
	rl.SetMousePosition(12, 510)
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w, err := simulation.NewWorldWithLayout(15, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	for i, cl := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		if err := w.AddPlayer(p.EntityID(i+1), []string{"Aster", "Следопыт №7", "Etain"}[i], cl); err != nil {
			t.Fatal(err)
		}
	}
	var hall *dungeon.Room
	for _, room := range w.Dungeon.AllRooms() {
		if room.Role == dungeon.RoleCombat && (hall == nil || room.Bounds.Max.Sub(room.Bounds.Min).Length() > hall.Bounds.Max.Sub(hall.Bounds.Min).Length()) {
			hall = room
		}
	}
	if hall == nil {
		t.Fatal("no combat room")
	}
	hall.Visited = true
	c := hall.Bounds.Center()
	for i, offset := range []p.Vec2{{X: -.3, Y: 1.55}, {X: 1.1, Y: 1.1}, {X: -1.3, Y: 2}} {
		h := w.Players[p.EntityID(i+1)]
		h.Position, h.RoomID = c.Add(offset), hall.ID
	}
	s := w.Snapshot()
	s.Tick = 120
	s.SwarmTick = 120
	s.RunID = 1
	slices.SortFunc(s.Players, func(a, b p.PlayerState) int { return int(a.ID) - int(b.ID) })
	for i := range s.Players {
		h := &s.Players[i]
		h.Aim = p.Vec2{Y: 1}
		h.Offer = p.Offer{}
	}
	for i := range s.Rooms {
		if s.Rooms[i].ID == hall.ID {
			s.Rooms[i].Visited = true
			s.Rooms[i].State = "active"
			s.Rooms[i].EnemiesLeft = 8
		}
	}
	enemy := func(id p.EntityID, k p.EnemyKind, x, z float32, state string) p.EnemyState {
		return p.EnemyState{ID: id, Kind: k, RoomID: hall.ID, Position: c.Add(p.Vec2{X: x, Y: z}), Aim: c.Add(p.Vec2{X: -.1, Y: 1.2}), SwarmPoint: c, TargetID: 2, State: state, HP: 42, MaxHP: 80, PhaseTick: 112, ImpactTick: 138}
	}
	base := s
	base.Wave = p.WaveState{RoomID: hall.ID, Number: 4, Total: 8, Phase: p.WaveWarning}
	base.Enemies = []p.EnemyState{enemy(101, p.Necromancer, -.7, -.3, p.RaiseDead), enemy(102, p.Mimic, .8, .1, p.MimicSwallow), enemy(103, p.SkeletonCleric, -1.7, -1, "heal"), enemy(104, p.SkeletonArcher, -2.5, -1, "shoot"), enemy(105, p.BoneRat, 1.3, .3, "move"), enemy(106, p.BoneRat, 1.1, -.4, "move"), enemy(107, p.Zombie, -3, 1, "move"), enemy(108, p.Spearman, 2.1, 1, "thrust")}
	base.Enemies[6].FormerName = "WWWWWWWWWWWWWWWWWWWWWWWW"
	base.Players[1].Position = base.Enemies[1].Position
	base.Players[1].Conditions = &p.Conditions{p.Stun: {Source: 102, Start: 112, End: 138}}
	base.Projectiles = []p.ProjectileState{{ID: 75, Kind: p.Arrow, Hostile: true, OwnerID: 104, Velocity: p.Vec2{X: 8, Y: 1}, Position: c.Add(p.Vec2{X: -1.3, Y: 1.8}), Height: 1.1, Life: 1.1}, {ID: 76, Kind: p.SoulSickle, Hostile: true, OwnerID: 101, SpawnPosition: base.Enemies[0].Position, Position: c.Add(p.Vec2{X: 2, Y: -1}), Velocity: p.Vec2{X: -7, Y: 2}, Height: 1.03, Life: .7}}
	base.Areas = []p.Area{{Owner: 3, Skill: p.Sanctuary, CastTick: 96, Center: c, Radius: 4, Until: 9}}
	base.Hits = []p.HitEffect{{ID: 81, TargetID: 1, Position: base.Players[0].Position, Damage: 9, Tick: 119}, {ID: 82, TargetID: 1, Position: base.Players[0].Position, Damage: 12, Tick: 116}, {ID: 83, TargetID: 101, Position: base.Enemies[0].Position, Damage: 16, Tick: 115}, {ID: 84, TargetID: 101, Position: base.Enemies[0].Position, Damage: 20, Tick: 115}, {ID: 85, TargetID: 103, Position: base.Enemies[2].Position, Damage: 30, Heavy: true, Tick: 118}}
	boss := s
	boss.Players = slices.Clone(s.Players)
	boss.Enemies = []p.EnemyState{enemy(201, p.Lich, 0, -2.8, ""), enemy(202, p.LichCrystal, -1.4, -.9, ""), enemy(203, p.LichCrystal, 1.2, .9, ""), enemy(204, p.LichPrison, .25, 1.5, "")}
	boss.Lich = &p.LichState{ID: 201, Phase: 3, Action: p.LichPrisonCast, Start: 110, Contact: 126, End: 152, PrisonLock: 117, Origin: boss.Enemies[0].Position, Target: boss.Players[0].Position, TargetID: 1, Immune: true}
	boss.Players[0].Conditions = &p.Conditions{p.Root: {Source: 204, Start: 115, End: 170}}
	boss.Players[0].RootedUntil = 170.0 / p.TickRate
	boss.Projectiles = []p.ProjectileState{{ID: 77, Kind: p.LichBolt, OwnerID: 201, Hostile: true, Position: c.Add(p.Vec2{X: 1.05}), Velocity: p.Vec2{Y: 7}, Height: 1.1, Life: .9}}
	boss.Lich.Zones = []p.LichZone{{Kind: p.LichCurse, Position: c.Add(p.Vec2{X: -.5}), Radius: 2, Start: 105, Impact: 130, End: 148}}
	for _, mode := range []string{"3d", "voxel"} {
		func() {
			r := New(Options{Renderer: mode, AssetRoot: "../../assets/stylized"})
			defer r.Close()
			d, err := w.Dungeon.Public().Install()
			if err != nil {
				t.Fatal(err)
			}
			r.InstallMap(1, d)
			r.Run.Mode = "maze"
			r.Run.Seed = 15
			for _, size := range [][2]int{{800, 540}, {1280, 720}} {
				rl.SetWindowSize(size[0], size[1])
				rl.PollInputEvents()
				rl.SetMousePosition(12, size[1]-22)
				for _, lang := range []string{"en", "ru"} {
					SetLanguage(lang)
					r.distance = 16
					r.UpdateCamera(base, 1, 1)
					// Move the ungrabbed third participant to the visible side edge, keeping
					// both the caster and mimic in the crowded centre in the exact same camera.
					crowd := base
					crowd.Players = slices.Clone(base.Players)
					screen := rl.Vector2{X: float32(size[0] - 22), Y: float32(size[1]) * .63}
					ray := rl.GetScreenToWorldRay(screen, r.camera)
					floor := rl.Vector3Add(ray.Position, rl.Vector3Scale(ray.Direction, -ray.Position.Y/ray.Direction.Y))
					crowd.Players[2].Position = p.Vec2{X: floor.X, Y: floor.Z}
					for _, scenario := range []struct {
						name string
						snap p.Snapshot
					}{{"horde", crowd}, {"crypt", boss}, {"bag", crowd}} {
						ss := scenario.snap
						inventory := scenario.name == "bag"
						m := Menu{Settings: config.DefaultClientSettings()}
						m.Settings.ReducedMotion = true
						m.Settings.Language = lang
						if inventory {
							m.OpenInventory(true)
						}
						r.HideInteraction, r.HideRunDialogs = inventory, inventory
						r.UpdateCamera(ss, 1, 1)
						m.BeginUIFrame(time.Now(), true)
						r.Draw(ss, 1, c, nil, nil, "")
						r.Draw(ss, 1, c, nil, func() {
							if inventory {
								m.Overlay(ss.Players[0], func(p.Action) { t.Error("capture sent gameplay action") })
							}
							captureMenuSize(t, fmt.Sprintf("49c-%s-%s-%s-%d", scenario.name, mode, lang, size[0]), size[0], size[1])
						}, "")
						if !inventory {
							ids := []p.EntityID{101, 102, 103, 108, 3}
							if scenario.name == "crypt" {
								ids = []p.EntityID{202, 203, 204}
							}
							checkPackedCombat49C(t, r, fmt.Sprintf("%s/%s/%s/%d", scenario.name, mode, lang, size[0]), ids)
						}
						if scenario.name == "horde" && lang == "en" {
							// The wall clock includes actual software/hardware driver work. Do not
							// compare to native Windows FPS or to runs on a different device.
							var samples []time.Duration
							for range 12 {
								start := time.Now()
								r.Draw(ss, 1, c, nil, nil, "")
								samples = append(samples, time.Since(start))
							}
							slices.Sort(samples)
							t.Logf("dense frames %s %dx%d median %.2f ms p90 %.2f ms (12, frame wall time)", mode, size[0], size[1], float64(samples[6])/1e6, float64(samples[10])/1e6)
						}
					}
				}
			}
			// Separate supplemental frames keep the 24 matched crowd captures
			// above unchanged. They prove free-space hit feedback and actual
			// visible-body edge clipping, plus cancellation on the next draw.
			for _, size := range [][2]int{{800, 540}, {1280, 720}} {
				rl.SetWindowSize(size[0], size[1])
				rl.PollInputEvents()
				rl.SetMousePosition(12, size[1]-22)
				for _, lang := range []string{"en", "ru"} {
					SetLanguage(lang)
					verifyCombatEdge49C(t, r, base, c, mode, lang, size)
				}
			}

		}()
	}
}

func checkPackedCombat49C(t *testing.T, r *Renderer, description string, critical []p.EntityID) {
	t.Helper()
	w, h := float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight())
	world, nums := r.worldPlates.out, r.numberPlates.out
	reserved := r.worldPlates.used[:len(r.worldPlates.used)-len(world)]
	assertPlateGeometry49C(t, world, w, h, reserved)
	assertPlateGeometry49C(t, nums, w, h, r.worldPlates.used)
	ids := make([]p.EntityID, 0, len(world))
	for _, v := range world {
		ids = append(ids, v.spec.id)
	}
	for _, id := range critical {
		if !slices.ContainsFunc(world, func(v enemyPlatePlacement) bool { return v.spec.id == id && !v.compact }) {
			t.Errorf("%s missing critical source %d in %v", description, id, ids)
		}
	}
	hitIDs := make([]p.EntityID, 0, len(nums))
	for _, v := range nums {
		hitIDs = append(hitIDs, v.spec.id)
	}
	t.Logf("%s: packed world IDs %v, hit IDs %v", description, ids, hitIDs)
}

func verifyCombatEdge49C(t *testing.T, r *Renderer, base p.Snapshot, c p.Vec2, mode, lang string, size [2]int) {
	t.Helper()
	r.HideInteraction, r.HideRunDialogs = false, false
	r.worldPlates.reset()
	r.numberPlates.reset()
	m := Menu{Settings: config.DefaultClientSettings()}
	m.Settings.ReducedMotion = true
	m.Settings.Language = lang
	m.BeginUIFrame(time.Now(), true)
	r.distance = 16
	r.UpdateCamera(base, 1, 1)
	floorAt := func(x, y float32) p.Vec2 {
		ray := rl.GetScreenToWorldRay(rl.Vector2{X: x, Y: y}, r.camera)
		floor := rl.Vector3Add(ray.Position, rl.Vector3Scale(ray.Direction, -ray.Position.Y/ray.Direction.Y))
		return p.Vec2{X: floor.X, Y: floor.Z}
	}
	w, h := float32(size[0]), float32(size[1])
	s := base
	s.Players = slices.Clone(base.Players)
	s.Players[1].Conditions = nil
	s.Players[1].Position = floorAt(w*.32, h*.67)
	s.Players[2].Position = floorAt(w-22, h*.63)
	s.Enemies = []p.EnemyState{base.Enemies[0], base.Enemies[6]}
	s.Enemies[0].State = "move" // confirmed interruption
	s.Enemies[0].Position = floorAt(w*.66, h*.56)
	s.Enemies[1].Position = floorAt(24, h*.63)
	s.Wave = p.WaveState{}
	s.Projectiles = nil
	s.Areas = nil
	s.Hits = []p.HitEffect{
		{ID: 91, TargetID: 1, Damage: 9, Position: s.Players[0].Position, Tick: s.Tick - 2},
		{ID: 92, TargetID: 1, Absorbed: 15, Position: s.Players[0].Position, Tick: s.Tick - 1},
		{ID: 93, TargetID: 101, Damage: 16, Position: s.Enemies[0].Position, Tick: s.Tick - 1},
		{ID: 94, TargetID: 101, Damage: 22, Heavy: true, Position: s.Enemies[0].Position, Tick: s.Tick - 1},
	}
	r.UpdateCamera(s, 1, 1)
	// Let the native framebuffer catch up with the live window resize.
	r.Draw(s, 1, c, nil, nil, "")
	r.Draw(s, 1, c, nil, func() { captureMenuSize(t, fmt.Sprintf("49c-edge-%s-%s-%d", mode, lang, size[0]), size[0], size[1]) }, "")
	checkPackedCombat49C(t, r, fmt.Sprintf("edge/%s/%s/%d", mode, lang, size[0]), []p.EntityID{3, 101, 107})
	if len(r.numberPlates.out) != len(s.Hits) {
		t.Errorf("%s/%s/%d free-space feedback visible %d/%d", mode, lang, size[0], len(r.numberPlates.out), len(s.Hits))
	}
	if _, ok := r.worldPlates.previous[102]; ok {
		t.Error("removed mimic caption persisted")
	}
	if v, ok := r.worldPlates.previous[101]; !ok || v.spec.priority != plateState {
		t.Error("interrupt caption did not retire")
	}
	if v, ok := r.worldPlates.previous[107]; !ok || v.spec.width > 126 {
		t.Error("long name exceeded its viewport-safe footprint")
	}
	// The same necromancer starts another actual authoritative cast; no
	// text from the previous state should be cached. Then he dies and the
	// edge hero departs. A new snapshot is enough to erase both labels.
	s.Enemies[0].State = p.RaiseDead
	r.Draw(s, 1, c, nil, nil, "")
	if v, ok := r.worldPlates.previous[101]; !ok || v.spec.priority != plateAction {
		t.Error("new cast not reflected")
	}
	s.Enemies[0].State = "move"
	r.Draw(s, 1, c, nil, nil, "")
	if v, ok := r.worldPlates.previous[101]; !ok || v.spec.priority != plateState {
		t.Error("interrupted cast did not retire on next draw")
	}
	s.Enemies[0].Dead = true
	s.Players[2].Position = floorAt(w+300, h*.63)
	s.Hits = nil
	r.Draw(s, 1, c, nil, nil, "")
	if _, ok := r.worldPlates.previous[101]; ok {
		t.Error("dead caster label persisted")
	}
	if _, ok := r.worldPlates.previous[3]; ok {
		t.Error("offscreen player label persisted")
	}
	if len(r.numberPlates.previous) != 0 || len(r.numberPlates.out) != 0 {
		t.Error("old hit numbers persisted after removal")
	}
}
