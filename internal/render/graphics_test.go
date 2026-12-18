package render

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Run with DUNGEONFORGE_RENDER_TEST=1 on a desktop with OpenGL 3.3.
func TestGraphicsRoundTrip(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1100, 390, "DungeonForge render check")
	defer rl.CloseWindow()
	r := New()
	defer r.Close()
	r.InstallMap(0, dungeon.Standard())
	r.camera = rl.Camera3D{Position: rl.Vector3{X: 1, Y: 3.3, Z: 6.4}, Target: rl.Vector3{Y: 1, Z: -1}, Up: rl.Vector3{Y: 1}, Fovy: 23}
	var snap protocol.Snapshot
	for j, kind := range []protocol.EnemyKind{protocol.SkeletonWarrior, protocol.SkeletonArcher, protocol.SkeletonCleric} {
		x := float32(j)*2.5 - 2.5
		snap.Enemies = append(snap.Enemies, protocol.EnemyState{ID: protocol.EntityID(j + 10), Kind: kind, Position: protocol.Vec2{X: x, Y: -1}, Aim: protocol.Vec2{X: 1, Y: 7}})
	}
	frame := func(name string) []byte {
		snap, local, choosing := rewardScene(snap, 1)
		r.updateRoomLighting(snap)
		r.updateGates(snap.Doors, 0)
		s := r.stylized
		if s != nil {
			if !s.shadowsEnabled {
				t.Fatal("missing shadow map")
			}
			s.Update(snap, r.camera, r.cameraTarget, 0)
			s.RenderShadows(snap, r.cameraTarget)
			if name == "unshadowed" {
				s.setInt("shadowsEnabled", 0)
			}
		}
		rl.BeginDrawing()
		if choosing {
			r.backdrop.begin()
		}
		rl.ClearBackground(rl.Black)
		rl.BeginMode3D(r.camera)
		r.drawDungeon(snap)
		r.drawFountains(snap, 1)
		r.drawTelegraphs(snap)
		r.drawTraps(snap, 1)
		r.drawEntities(snap)
		r.drawSkills(snap)
		r.drawDashEffects(snap)
		rl.EndMode3D()
		if choosing {
			r.backdrop.end()
			r.drawUpgrade(local)
			rl.DrawRenderBatchActive()
		}
		im := rl.LoadImageFromScreen()
		if dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Error(err)
			} else if !rl.ExportImage(*im, filepath.Join(dir, name+".png")) {
				t.Errorf("failed to export %s", name)
			}
		}
		data := bytes.Clone(unsafe.Slice((*byte)(im.Data), im.Width*im.Height*4))
		rl.UnloadImage(im)
		rl.EndDrawing()
		return data
	}
	r.distance = 12
	frame("warmup")
	for pass := 0; pass < 2; pass++ {
		clearFrame := frame("before-ghost")
		snap.Ghosts = []protocol.PlayerState{{ID: 99, Class: protocol.Ranger, Aim: protocol.Vec2{X: -1, Y: -.4}, Position: protocol.Vec2{X: 1.2}}}
		if bytes.Equal(clearFrame, frame("ghost-"+string(r.Mode()))) {
			t.Error("ghost not visible")
		}
		snap.Ghosts = nil
		for _, skill := range []protocol.SkillID{protocol.Rain, protocol.PowerShot, protocol.Snare, protocol.Heal, protocol.HolyFire, protocol.Wave, protocol.Sanctuary} {
			snap.Areas = []protocol.Area{{Skill: skill, Center: protocol.Vec2{Y: -1}, Radius: 2.5, Until: .25, StrongFinal: skill == protocol.Rain}}
			if bytes.Equal(clearFrame, frame(string(skill)+"-"+string(r.Mode()))) {
				t.Error("missing area", skill)
			}
		}
		snap.Areas = []protocol.Area{{Skill: protocol.Dash, Radius: .9, Path: []protocol.Vec2{{X: -2}, {X: 2}}}}
		if bytes.Equal(clearFrame, frame("trail-"+string(r.Mode()))) {
			t.Error("trail not visible")
		}
		for _, radius := range []float32{0, .6} {
			snap.Areas = []protocol.Area{{Skill: protocol.BasicAttack, Until: .15, Radius: radius, Path: []protocol.Vec2{{X: -2}, {X: 2}}}}
			if bytes.Equal(clearFrame, frame(fmt.Sprintf("attack-%s-%.1f", r.Mode(), radius))) {
				t.Error("basic attack effect not visible", r.Mode(), radius)
			}
		}
		snap.Areas = []protocol.Area{{Skill: protocol.Cleave, Radius: 4.5, Center: protocol.Vec2{Y: 3.5}, Direction: protocol.Vec2{X: 1}}}
		sector := frame("sector-" + string(r.Mode()))
		snap.Areas[0].Direction = protocol.Vec2{}
		circle := frame("circle-" + string(r.Mode()))
		if bytes.Equal(clearFrame, sector) || bytes.Equal(circle, sector) || bytes.Equal(circle, clearFrame) {
			t.Error("cleave geometry", r.Mode())
		}
		snap.Areas = nil
		snap.Dashes = []protocol.DashEffect{{From: protocol.Vec2{X: -2}, To: protocol.Vec2{X: 2}, Teleport: true}}
		if bytes.Equal(clearFrame, frame("blink-"+string(r.Mode()))) {
			t.Error("blink not visible")
		}
		snap.Dashes = nil
		r.ToggleMode("")
	}
	r.camera.Fovy = 23
	unshadowed := frame("unshadowed")
	original := frame("high")
	lit := 0
	for i, v := range original {
		if int(unshadowed[i])-int(v) > 10 {
			lit++
		}
	}
	if lit < 1000 {
		t.Fatal("shadow map had no visible effect")
	}
	for i := 1; i <= 3; i++ {
		r.ToggleMode("")
		frame("low")
		frame("low")
		r.ToggleMode("")
		r.camera.Fovy = 23
		if r.distance != 12 {
			t.Error("3D zoom lost")
		}
		frame("first")
		got := frame(fmt.Sprintf("restored%d", i))
		// MSAA resolve can round individual channels by one level.
		for j, v := range original {
			if delta := int(v) - int(got[j]); delta > 1 || delta < -1 {
				t.Errorf("cycle %d changed pixel %d by %d", i, j/4, delta)
				break
			}
		}
	}
	for i, class := range []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric} {
		snap.Players = append(snap.Players, protocol.PlayerState{ID: protocol.EntityID(i + 1), Class: class, Position: protocol.Vec2{X: float32(i)*2.5 - 2.5, Y: -1}, Aim: protocol.Vec2{Y: 1}})
	}
	enemies := snap.Enemies
	snap.Enemies = nil
	frame("party")
	for i := range snap.Players {
		snap.Players[i].Velocity.Y = 1
	}
	frame("run-start")
	for i := 0; i < 4; i++ {
		r.stylized.time += .18
		frame(fmt.Sprintf("run-%d", i))
		for _, name := range []string{"ranger", "cleric"} {
			s := r.stylized
			rig := s.cryptActors[name]
			poses := s.poseTransforms[name]
			grip := rl.Vector3Scale(poses[rig.grip].Translation, s.placements[name].scale.Y)
			if name == "ranger" {
				if grip.X > -.4 || grip.Y < .48 || grip.Z < .12 {
					t.Errorf("bow outside carry position at step %d: %v", i, grip)
				}
			} else if grip.Z < .3 || grip.X > -.25 || grip.Y < .78 {
				t.Errorf("%s running grip at step %d: %v", name, i, grip)
			}
		}
	}
	runCamera := r.camera
	runners := snap.Players
	snap.Players = runners[1:2]
	r.camera.Position = v3(-5, 2, 1)
	r.camera.Target = v3(0, 1, -1)
	frame("run-side")
	rangerPose := r.stylized.actorPoses[snap.Players[0].ID]
	if rangerPose.bowRun != 1 {
		t.Error("ranger did not settle into running grip")
	}
	snap.Players[0].Velocity = protocol.Vec2{}
	frame("stop-start")
	r.stylized.time += animationTransition / 2
	frame("stop-mid")
	if rangerPose.bowRun <= 0 || rangerPose.bowRun >= 1 {
		t.Error("ranger grip should blend while stopping")
	}
	r.stylized.time += animationTransition
	frame("idle-side")
	r.camera.Position = v3(-1.7, 5.8, 2.8)
	r.camera.Target = v3(0, .9, -1)
	frame("idle-above")
	r.camera.Position.X = 1.7
	frame("idle-front")
	if rangerPose.bowRun != 0 {
		t.Error("ranger kept running grip after stopping")
	}
	snap.Players = runners
	r.camera = runCamera
	for i := range snap.Players {
		snap.Players[i].Velocity.Y = 0
	}
	party := snap.Players
	snap.Players = nil
	for i := 0; i < 3; i++ {
		p := party[0]
		p.ID = protocol.EntityID(101 + i)
		p.Position = party[i].Position
		p.AttackPending, p.AttackDuration = true, .6
		p.AttackStateLeft = .6 - .15*float32(i+1)
		snap.Players = append(snap.Players, p)
	}
	frame("swing")
	for i := range snap.Players {
		snap.Players[i].AttackStateLeft = .01
	}
	frame("recovery")
	for i := range snap.Players {
		snap.Players[i].AttackStateLeft = .6
	}
	frame("return-start")
	r.stylized.time += .36
	frame("sweep-contact")
	for i := range snap.Players {
		snap.Players[i].AttackStateLeft = .01
	}
	frame("sweep-end")
	for i := range snap.Players {
		snap.Players[i].AttackStateLeft = .6
	}
	frame("overhead-start")
	r.stylized.time += .22
	frame("overhead-windup")
	r.stylized.time += .14
	frame("overhead-contact")
	snap.Players = party
	cam := r.camera
	r.camera.Position = v3(4.5, 12, 10)
	r.camera.Target = v3(0, 0, 0)
	r.camera.Fovy = 43
	frame("crypt")
	r.camera = cam
	for i := range snap.Players {
		snap.Players[i].AttackPending = true
		snap.Players[i].Velocity.Y = 1
	}
	frame("ready")
	r.stylized.time += .28
	frame("party-combat")
	for i := range snap.Players {
		p := &snap.Players[i]
		p.Aim = protocol.Vec2{X: 1}
		p.AttackDuration = .6
		p.AttackStateLeft = .6
	}
	frame("draw-start")
	r.stylized.time += .27
	for i := range snap.Players {
		snap.Players[i].AttackStateLeft = .33
	}
	frame("full-draw")
	now := time.Now()
	shots := view.NewInterpolator()
	shots.Add(protocol.Snapshot{Tick: 1, Players: append([]protocol.PlayerState(nil), snap.Players...)}, now)
	r.stylized.time += .03
	for i := range snap.Players {
		snap.Players[i].AttackStateLeft = .30
	}
	origin := snap.Players[2].Position.Add(protocol.Vec2{X: config.StaffForward, Y: -config.StaffSide})
	snap.Projectiles = []protocol.ProjectileState{{Kind: protocol.Bolt, OwnerID: snap.Players[2].ID, Position: origin, SpawnPosition: origin, Height: config.StaffHeight, Velocity: protocol.Vec2{X: 1}}}
	ranger := snap.Players[1]
	start := ranger.Position.Add(protocol.Vec2{X: config.BowForward, Y: -config.BowSide})
	snap.Projectiles = append(snap.Projectiles, protocol.ProjectileState{ID: 91, Kind: protocol.Arrow, OwnerID: ranger.ID, Position: start.Add(protocol.Vec2{X: .64}), SpawnPosition: start, Height: config.BowHeight, Velocity: protocol.Vec2{X: 19}})
	shots.Add(protocol.Snapshot{Tick: 3, Players: snap.Players, Projectiles: snap.Projectiles}, now)
	snap.Projectiles = shots.Sample(ranger.ID, now).Projectiles
	frame("staff-release")
	r.stylized.time += .06
	snap.Projectiles = shots.Sample(ranger.ID, now.Add(time.Second/15)).Projectiles
	frame("arrow-flight")
	snap.Projectiles = nil
	snap.Players = nil
	for i := 0; i < 5; i++ {
		snap.Players = append(snap.Players, protocol.PlayerState{ID: protocol.EntityID(210 + i), Class: protocol.Cleric, Position: protocol.Vec2{X: float32(i-2) * 1.58, Y: -1}, Aim: protocol.Vec2{X: .65, Y: 1}, AttackPending: true, AttackDuration: .65, AttackStateLeft: .65 * (.4 - .09*float32(i))})
	}
	frame("staff-recovery")
	for i := range snap.Players {
		p := &snap.Players[i]
		p.ID += 10
		p.Velocity.Y = 1
	}
	frame("staff-running-recovery")
	for i := range snap.Players {
		snap.Players[i].AttackStateLeft = .65
	}
	r.stylized.time += .03
	frame("staff-repeat")
	snap.Players = party
	for i := range snap.Players {
		snap.Players[i].Dead = true
		snap.Players[i].Aim = protocol.Vec2{Y: 1}
	}
	frame("fall")
	r.stylized.time += 2
	frame("fallen")
	r.stylized.time = 0
	snap.Enemies = enemies
	snap.Players = nil
	for i := range snap.Enemies {
		snap.Enemies[i].Velocity.Y = 1
	}
	r.stylized.time = .38
	frame("stride")
	for i, state := range []string{"attack", "shoot", "heal"} {
		snap.Enemies[i].State = state
	}
	frame("start")
	r.stylized.time += .29
	frame("combat")
	snap.Enemies = snap.Enemies[1:2]
	snap.Enemies[0].Position.X = -2.5
	snap.Enemies[0].Velocity = protocol.Vec2{}
	snap.Enemies[0].State = "throw_net"
	snap.Players = []protocol.PlayerState{{ID: 1, Class: protocol.Guardian, Position: protocol.Vec2{X: 2.5, Y: -1}, Aim: protocol.Vec2{X: -1}}}
	r.camera.Position = rl.Vector3{X: 1, Y: 5.1, Z: 7}
	r.camera.Target.Y = 1.55
	r.camera.Fovy = 26
	snap.Enemies[0].Aim = snap.Players[0].Position
	frame("windup")
	r.stylized.time += .45
	frame("throw")
	r.stylized.time += .05
	snap.Enemies[0].State = "recover_net"
	snap.Projectiles = []protocol.ProjectileState{{Kind: protocol.Net, SpawnPosition: protocol.Vec2{X: -1.74, Y: -.74}, Position: protocol.Vec2{X: -1.74, Y: -.74}, Velocity: protocol.Vec2{X: 7.71, Y: -.47}, Life: .55, Height: 1.45}}
	frame("release")
	r.stylized.time += .275
	p := &snap.Projectiles[0]
	p.Position = p.SpawnPosition.Add(p.Velocity.Mul(.275))
	p.Life = .275
	p.Height = 2.9
	frame("net")
	snap.Projectiles = nil
	snap.Players[0].RootedUntil = 1.5
	frame("caught")
	snap = protocol.Snapshot{Traps: []protocol.TrapState{{Hostile: true, Position: protocol.Vec2{X: -2.3}, ArmTime: .03}, {OwnerID: 1, Armed: true}, {Hostile: true, Triggered: true, Life: .42, Position: protocol.Vec2{X: 2.3}}}}
	r.camera.Position = v3(.4, 4.52, 5.25)
	r.camera.Target = v3(0, 0, 0)
	frame("traps")
	snap = protocol.Snapshot{
		Enemies: []protocol.EnemyState{{ID: 52, Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{X: -2.5}, Aim: protocol.Vec2{X: 1}, State: "lunge", LungeLeft: .32}},
		Players: []protocol.PlayerState{{ID: 53, Class: protocol.Ranger, Position: protocol.Vec2{X: -.45}, Aim: protocol.Vec2{X: -1}}},
	}
	r.camera.Position = v3(2, 7, 5)
	r.camera.Target = v3(0, .35, 0)
	frame("lunge")
	for key := range orders {
		if r.stylized.cryptActors[key] == nil {
			t.Errorf("%s is using a fallback", key)
		}
	}
	snap = protocol.Snapshot{}
	for _, d := range r.dungeon.Doors {
		snap.Doors = append(snap.Doors, protocol.DoorState{ID: d.ID, Position: d.Position, Closed: d.Closed, Width: d.Width})
	}
	for _, room := range r.dungeon.Rooms {
		snap.Rooms = append(snap.Rooms, protocol.RoomState{ID: room.ID, Visited: true})
		if room.ID == "fountain" {
			for _, f := range r.dungeon.Fountains {
				snap.Fountains = append(snap.Fountains, protocol.FountainState{ID: f.ID, Position: f.Position, Active: true})
			}
			snap.Players = []protocol.PlayerState{{ID: 2, Class: protocol.Cleric, Used: map[string]bool{"fountain_1": true}}, {ID: 1, Class: protocol.Guardian}}
		}
		r.cameraTarget = worldPosition(room.Bounds.Center(), 0)
		r.camera.Target = r.cameraTarget
		r.camera.Position = rl.Vector3Add(r.camera.Target, v3(5, 14, 10))
		r.camera.Fovy = 43
		if room.ID == "hall" {
			hall := &snap.Rooms[len(snap.Rooms)-1]
			hall.Visited = false
			dark := frame("hall-dark")
			// Aim across the far wall, with the doorway outside the frame.
			savedCamera := r.camera
			r.camera.Target = v3(0, 0, room.Bounds.Max.Y)
			r.camera.Position = rl.Vector3Add(r.camera.Target, v3(0, 10, .1))
			hidden := frame("hall-hidden-walls")
			for i := 0; i < len(hidden); i += 4 {
				if hidden[i] != 0 || hidden[i+1] != 0 || hidden[i+2] != 0 {
					t.Errorf("unexplored room outline visible at pixel %d", i/4)
					break
				}
			}
			r.camera = savedCamera
			hall.Visited = true
			lit := frame("hall-room")
			// Keep the camera fixed while moving the party's focus beyond the old light cutoff.
			target := r.cameraTarget
			r.cameraTarget.Z -= 30
			frame("hall-distant")
			// Each room up to and including the hall has four braziers.
			if want := 4 * len(snap.Rooms); r.stylized.litTorches != want {
				t.Errorf("expected all %d discovered torches to stay lit, got %d", want, r.stylized.litTorches)
			}
			r.cameraTarget = target
			brighter := 0
			for i := 1; i < len(lit); i += 4 {
				if int(lit[i])-int(dark[i]) > 12 {
					brighter++
				}
			}
			if brighter < 10000 {
				t.Errorf("hall did not light up on entry (%d pixels)", brighter)
			}
		} else {
			frame(string(room.ID) + "-room")
		}
		if room.ID == "fountain" {
			r.camera.Position = rl.Vector3Add(r.camera.Target, v3(1, 3.8, 3))
			full := frame("fountain-full")
			snap.Players[1].Used = map[string]bool{"fountain_1": true}
			empty := frame("fountain-empty")
			brighter := 0
			for i := 1; i < len(full); i += 4 {
				if int(full[i])-int(empty[i]) > 50 {
					brighter++
				}
			}
			if brighter < 1000 || r.geometry.waterTime < 0 {
				t.Error("missing personal fountain water or water shader")
			}
			snap.Players[1].Offer = protocol.Offer{Token: 1, Choices: [3]protocol.Reward{
				{Stat: "health"}, {Upgrade: protocol.Upgrade{Ability: protocol.Dash, Rarity: "Epic"}}, {Skill: protocol.Avatar},
			}}
			snap.WaitingForReward = true
			unloadFont := LoadUIFont()
			SetLanguage("ru")
			menu := frame("fountain-menu")
			originalChoice := snap.Players[1].Offer.Choices[0]
			snap.Players[1].Offer.Choices[0] = protocol.Reward{Upgrade: protocol.Upgrade{Ability: protocol.BasicAttack, Rarity: "Legendary"}}
			if bytes.Equal(menu, frame("attack-menu")) {
				t.Error("missing attack reward")
			}
			snap.Players[1].Offer.Choices[0] = originalChoice
			snap.Fountains = nil
			if !bytes.Equal(menu, frame("upgrade-without-fountain")) {
				t.Error("fountain visible behind upgrade menu")
			}
			snap.WaitingForReward = false
			SetLanguage("en")
			unloadFont()
			snap.Players = nil
		}
	}
	r.cameraTarget = v3(0, 0, 14)
	r.camera.Target = v3(0, 1.6, 14)
	r.camera.Position = v3(.7, 3.8, 20.5)
	r.camera.Fovy = 34
	frame("gates-open")
	r.camera.Position = v3(2.4, 8.2, 17.1)
	r.camera.Target = v3(0, 1.3, 12.9)
	frame("gates-recess")
	r.ToggleMode("")
	frame("gates-recess-low")
	r.ToggleMode("")
	r.camera.Position = v3(.7, 3.8, 20.5)
	r.camera.Target = v3(0, 1.6, 14)
	for i, d := range snap.Doors {
		if d.ID == "hall_in" {
			snap.Doors[i].Closed = true
		}
	}
	r.updateGates(snap.Doors, .28)
	frame("gates-swing")
	r.updateGates(snap.Doors, .28)
	frame("gates-shut")
	r.ToggleMode("")
	frame("gates-low")
	r.ToggleMode("")
	frame("gates-restored")
	for i := range snap.Doors {
		snap.Doors[i].Closed = false
	}
	r.updateGates(snap.Doors, 1)
	r.cameraTarget = v3(0, 0, 30)
	r.camera.Target = v3(0, 1.3, 31.1)
	r.camera.Position = v3(-2.4, 8.2, 26.9)
	frame("gates-exit")
	r.cameraTarget = v3(0, 0, 130)
	r.camera.Target = v3(0, 1.9, 130)
	r.camera.Position = v3(1, 3.8, 120)
	r.camera.Fovy = 30
	frame("throne-detail")
	rl.SetWindowSize(1280, 720)
	r.cameraTarget = v3(0, 0, 0)
	r.camera.Target = r.cameraTarget
	r.camera.Position = v3(4.08, 11.28, 8.64)
	r.camera.Fovy = 43
	for i, class := range []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric} {
		snap.Players = append(snap.Players, protocol.PlayerState{ID: protocol.EntityID(31 + i), Class: class, Position: protocol.Vec2{X: float32(i)*2.65 - 2.65, Y: 2}, Aim: protocol.Vec2{Y: -1}})
		snap.Enemies = append(snap.Enemies, protocol.EnemyState{ID: protocol.EntityID(41 + i), Kind: enemies[i].Kind, Position: protocol.Vec2{X: float32(i)*2.65 - 2.65, Y: -2}, Aim: protocol.Vec2{Y: 3}})
	}
	frame("encounter")
	generated, err := dungeon.Generate(42)
	if err != nil {
		t.Fatal(err)
	}
	b, err := generated.Layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	snap = protocol.Snapshot{}
	for i, d := range []*dungeon.Dungeon{dungeon.Standard(), b, dungeon.Standard()} {
		r.ToggleMode("")
		r.InstallMap(uint64(i+1), d)
		frame(fmt.Sprintf("map-%d-voxel", i))
		r.ToggleMode("")
		if len(r.stylized.world.floors) != len(d.Rooms)+len(d.Corridors) {
			t.Fatal("stale meshes")
		}
		for _, room := range d.Rooms {
			if _, ok := r.stylized.world.floors[room.Bounds]; !ok {
				t.Fatal("missing floor")
			}
		}
		frame(fmt.Sprintf("map-%d-3d", i))
	}
}
