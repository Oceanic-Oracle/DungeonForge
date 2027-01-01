package render

import (
	"bytes"
	"fmt"
	"math"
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
	defer LoadUIFont()()
	r := New()
	defer r.Close()
	if r.geometry.shader.ID == 0 {
		t.Fatal("missing voxel shader")
	}
	graphicsRoundTrip(t, r)
	// A t.Run callback starts a different goroutine, without this window's GL context.
	heroInputSocketRegression(t, r)
}

func graphicsRoundTrip(t *testing.T, r *Renderer) {
	r.InstallMap(0, dungeon.Standard())
	r.camera = rl.Camera3D{Position: rl.Vector3{X: 1, Y: 3.3, Z: 6.4}, Target: rl.Vector3{Y: 1, Z: -1}, Up: rl.Vector3{Y: 1}, Fovy: 23}
	var snap protocol.Snapshot
	for j, kind := range []protocol.EnemyKind{protocol.SkeletonWarrior, protocol.SkeletonArcher, protocol.SkeletonCleric} {
		x := float32(j)*2.5 - 2.5
		snap.Enemies = append(snap.Enemies, protocol.EnemyState{ID: protocol.EntityID(j + 10), Kind: kind, Position: protocol.Vec2{X: x, Y: -1}, Aim: protocol.Vec2{X: 1, Y: 7}})
	}
	frame := func(name string) []byte {
		snap, local, choosing := rewardScene(snap, 1)
		snap = r.effects.prepareSwords(snap)
		r.effects.update(snap)
		r.effects.fire = &r.flames
		if r.stylized != nil {
			r.stylized.effects = &r.effects
		}
		r.updateRoomLighting(snap)
		r.updateGates(snap.Doors, 0)
		s := r.stylized
		if s != nil {
			if !s.shadowsEnabled {
				t.Fatal("missing shadow map")
			}
			s.Update(snap, r.camera, r.cameraTarget, 0)
			s.RenderShadows(snap, r.cameraTarget, r.geometry)
			if name == "unshadowed" {
				s.setInt("shadowsEnabled", 0)
			}
		}
		rl.BeginDrawing()
		rl.ClearBackground(rl.Black)
		rl.BeginMode3D(r.camera)
		r.drawDungeon(snap)
		r.drawFountains(snap, 1)
		r.drawCurse(snap, 1)
		r.drawTelegraphs(snap)
		r.drawTraps(snap, 1)
		r.drawDashEffects(snap)
		r.skillLight.begin(r.camera)
		r.drawEntities(snap)
		r.drawSkills(snap)
		r.skillLight.draw(&r.flames)
		r.fires(snap)
		r.drawHitEffects3D(snap)
		rl.EndMode3D()
		if len(snap.Enemies) > 0 && snap.Enemies[0].Trait != "" {
			r.drawHealthBars(snap)
			rl.DrawRenderBatchActive()
		}
		if choosing {
			r.drawUpgrade(local)
			rl.DrawRenderBatchActive()
		}
		if local.Deal.Token != 0 {
			DrawDeal(local)
			rl.DrawRenderBatchActive()
		}
		im := captureFramebuffer()
		if dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); dir != "" && name != "" {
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
		saved := snap
		camera := r.camera
		r.camera.Position = v3(.5, 4.6, 6.6)
		r.camera.Target = v3(0, .6, 0)
		r.camera.Fovy = 31
		snap = protocol.Snapshot{Tick: 20}
		empty := frame("swarm-empty")
		snap.Curse = protocol.Curse{Room: "test", Open: true}
		if bytes.Equal(empty, frame("curse-"+string(r.Mode()))) {
			t.Fatal("missing fountain")
		}
		snap.Curse = protocol.Curse{}
		snap.Players = []protocol.PlayerState{{ID: 1, Class: protocol.Guardian, Resources: protocol.Resources{HP: 175, MaxHP: 180}}}
		beforeRune := frame("before-rune")
		snap.Players[0].Rune = protocol.Rune{Due: 50}
		if bytes.Equal(beforeRune, frame("rune-"+string(r.Mode()))) {
			t.Fatal("missing rune")
		}
		snap.Players[0].Rune = protocol.Rune{}
		snap.Players[0].Deal = protocol.Deal{Token: 1, Upgrade: protocol.Upgrade{Ability: protocol.BasicAttack, Rarity: "Epic"}}
		if bytes.Equal(beforeRune, frame("deal-"+string(r.Mode()))) {
			t.Fatal("missing deal")
		}
		snap.Players = nil
		for i, trait := range []protocol.Trait{protocol.BurningTrail, protocol.ThunderMark, protocol.Commander} {
			snap.Enemies = []protocol.EnemyState{saved.Enemies[i], saved.Enemies[(i+1)%3]}
			snap.Enemies[0].Position = protocol.Vec2{X: -1}
			snap.Enemies[1].Position = protocol.Vec2{X: 1}
			snap.Enemies[0].Trait = trait
			if trait == protocol.ThunderMark {
				snap.TraitAreas = []protocol.TraitArea{{Source: snap.Enemies[0].ID, Kind: trait, Until: 36}}
			}
			name := string(trait) + "-" + string(r.Mode())
			before := frame(name)
			if trait == protocol.Commander {
				snap.Enemies[1].CommandedBy = snap.Enemies[0].ID
			} else if trait == protocol.BurningTrail {
				snap.TraitAreas = []protocol.TraitArea{{Source: snap.Enemies[0].ID, Kind: trait, Active: true, Until: snap.Tick + 90}}
			} else {
				snap.TraitAreas[0].Active = true
				snap.Tick = 37
			}
			if bytes.Equal(before, frame(name+"-active")) {
				t.Error("missing trait effect", name)
			}
			snap = protocol.Snapshot{Tick: 20}
		}
		snap.Wave = protocol.WaveState{Phase: protocol.WaveWarning, Number: 2, Total: 3, NextTick: 40, Warnings: []protocol.Vec2{{X: -1}, {X: 1}}}
		if !bytes.Equal(empty, frame("horde-"+string(r.Mode()))) {
			t.Error("unexpected spawn warnings", r.Mode())
		}
		snap.Wave = protocol.WaveState{}
		snap.Enemies = []protocol.EnemyState{{ID: 80, Kind: protocol.BoneRat, Position: protocol.Vec2{X: -1}, Aim: protocol.Vec2{Y: 1}}}
		rat := frame("rat-" + string(r.Mode()))
		snap.Enemies = append(snap.Enemies, protocol.EnemyState{ID: 81, Kind: protocol.ExplodingSkull, Position: protocol.Vec2{X: 1}, Aim: protocol.Vec2{X: 1, Y: 1}})
		both := frame("swarm-" + string(r.Mode()))
		snap.Enemies[0].State, snap.Enemies[0].ImpactTick = "bite", 25
		snap.Enemies[1].State, snap.Enemies[1].ImpactTick = "fuse", 39
		snap.Enemies[1].SwarmPoint = snap.Enemies[1].Position
		snap.Enemies[0].SwarmPoint = snap.Enemies[0].Position.Add(protocol.Vec2{Y: config.RatFlightDistance})
		if bytes.Equal(empty, rat) || bytes.Equal(rat, both) || bytes.Equal(both, frame("swarm-warning-"+string(r.Mode()))) {
			t.Error("missing swarm model or warning", r.Mode())
		}
		snap.Enemies = snap.Enemies[:1]
		snap.Projectiles = []protocol.ProjectileState{{Kind: protocol.Arrow, Position: protocol.Vec2{X: -2}, Velocity: protocol.Vec2{X: 18}, Radius: .18, Height: config.BowHeight}}
		frame("rat-shot-" + string(r.Mode()))
		snap = saved
		r.camera = camera
		clearFrame := frame("before-ghost")
		snap.Ghosts = []protocol.PlayerState{{ID: 99, Class: protocol.Ranger, Aim: protocol.Vec2{X: -1, Y: -.4}, Position: protocol.Vec2{X: 1.2}}}
		if bytes.Equal(clearFrame, frame("ghost-"+string(r.Mode()))) {
			t.Error("ghost not visible")
		}
		snap.Ghosts = nil
		// Compare at the same time so animated braziers cannot satisfy the
		// pixel check. All tested areas must still be alive at this tick.
		snap.Tick = 13
		clearFrame = frame("before-areas")
		for _, skill := range []protocol.SkillID{protocol.Rain, protocol.PowerShot, protocol.Snare, protocol.Heal, protocol.HolyFire, protocol.Wave, protocol.Sanctuary} {
			snap.LightPulses = nil
			snap.Areas = []protocol.Area{{Skill: skill, Center: protocol.Vec2{Y: -1}, Radius: 2.5, CastTick: 10, Until: frameTime(snap) + .25, StrongFinal: skill == protocol.Rain}}
			if skill == protocol.HolyFire {
				snap.LightPulses = []protocol.LightPulse{{Skill: skill, Tick: 10, Center: snap.Areas[0].Center}}
			}
			if skill == protocol.Rain {
				snap.Areas[0].CastTick = 0
				snap.Areas[0].VolleyCount = 8
				snap.Areas[0].Until = 4
			}
			if bytes.Equal(clearFrame, frame(string(skill)+"-"+string(r.Mode()))) {
				t.Error("missing area", skill)
			}
		}
		snap.Areas = []protocol.Area{{Skill: protocol.Dash, Radius: .9, Until: frameTime(snap) + config.TrailSeconds, Path: []protocol.Vec2{{X: -2}, {X: 2}}}}
		if bytes.Equal(clearFrame, frame("trail-"+string(r.Mode()))) {
			t.Error("trail not visible")
		}
		snap.Areas[0].Until = frameTime(snap)
		if !bytes.Equal(clearFrame, frame("expired-trail-"+string(r.Mode()))) {
			t.Error("trail visible after expiry")
		}
		for _, radius := range []float32{0, .6} {
			snap.Areas = []protocol.Area{{Skill: protocol.BasicAttack, Until: frameTime(snap) + .15, Radius: radius, Path: []protocol.Vec2{{X: -2}, {X: 2}}}}
			attack := frame(fmt.Sprintf("attack-%s-%.1f", r.Mode(), radius))
			if bytes.Equal(clearFrame, attack) {
				t.Error("basic attack effect not visible", r.Mode(), radius)
			}
			if radius > 0 {
				if !bytes.Equal(attack, frame("wave-repeat-"+string(r.Mode()))) {
					t.Error("wave changed on repeated snapshot", r.Mode())
				}
				snap.Areas[0].Until = frameTime(snap)
				if !bytes.Equal(clearFrame, frame("wave-expired-"+string(r.Mode()))) {
					t.Error("expired wave still visible", r.Mode())
				}
			}
		}
		snap.Tick = 4
		snap.Players = []protocol.PlayerState{{ID: 1, Class: protocol.Guardian, Aim: protocol.Vec2{Y: 1}}}
		snap.Areas = []protocol.Area{{Skill: protocol.Cleave, Owner: 1, Path: []protocol.Vec2{{X: 1}}, Radius: 4.5, Direction: protocol.Vec2{X: 1}}}
		sector := frame("sector-" + string(r.Mode()))
		snap.Areas[0].Direction = protocol.Vec2{}
		circle := frame("circle-" + string(r.Mode()))
		if bytes.Equal(clearFrame, sector) || bytes.Equal(circle, sector) || bytes.Equal(circle, clearFrame) {
			t.Error("cleave geometry", r.Mode())
		}
		snap = saved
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
		// The cleric carry bounds are checked on final submitted sockets in
		// heroInputSocketRegression, driven by actual movement, not a raw clip.
		s := r.stylized
		rig := s.cryptActors["ranger"]
		poses := s.poseTransforms["ranger"]
		grip := rl.Vector3Scale(poses[rig.grip].Translation, s.placements["ranger"].scale.Y)
		if grip.X > -.4 || grip.Y < .48 || grip.Z < .12 {
			t.Errorf("bow outside carry position at step %d: %v", i, grip)
		}
	}
	{ // Compare the cast and base stance at identical render times.
		scene := r.stylized
		rig := scene.cryptActors["cleric"]
		for i, speed := range []float32{0, 1} {
			h := protocol.PlayerState{ID: protocol.EntityID(650 + i), Class: protocol.Cleric, Velocity: protocol.Vec2{Y: speed}, AttackPending: true, AttackDuration: .65, AttackStateLeft: .53}
			var last point3
			for j := range 3 {
				scene.time += 1. / 120
				scene.DrawPlayer(h, snap.Tick)
				poses := scene.poseTransforms["cleric"]
				head, grip := poses[rig.head], rl.Vector3Subtract(poses[rig.grip].Translation, poses[rig.arms[1][0]].Translation)
				if j > 0 && grip == last {
					t.Error("cast frozen between snapshots")
				}
				last = grip
				chest, foot := poses[rig.chest], poses[rig.legs[0][2]]
				base := h
				base.ID += 10
				base.AttackPending = false
				scene.DrawPlayer(base, snap.Tick)
				stance := scene.poseTransforms["cleric"]
				if stance[rig.head].Rotation != head.Rotation || stance[rig.legs[0][2]] != foot {
					t.Error("cast changed gaze or foot placement")
				}
				if stance[rig.chest].Rotation == chest.Rotation {
					t.Error("torso frozen during cast")
				}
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
		snap.Players[i].SwordStep = uint8(i + 1)
		snap.Players[i].ID += 1000
		snap.Players[i].AttackStateLeft = .24
	}
	frame("sword-contact")
	for i := range snap.Players {
		snap.Players[i].AttackStateLeft = .01
	}
	frame("recovery")
	guardianSwingFrames(t, r, &snap, enemies[0], frame)
	swordContactFrames(t, r, &snap, frame)
	snap.Enemies = nil
	r.camera = runCamera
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

	graph, err := dungeon.GraphLayout().NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	maze, err := dungeon.GenerateMaze(42)
	if err != nil {
		t.Fatal(err)
	}
	md, err := maze.Layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := md.Public().Encode()
	if err != nil {
		t.Fatal(err)
	}
	md, err = dungeon.DecodeMap(raw)
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(4, md)
	var far *dungeon.Door
	for _, room := range md.AllRooms() {
		snap.Rooms = append(snap.Rooms, protocol.RoomState{ID: room.ID, Visited: true})
		for _, door := range md.RoomDoors(room) {
			if door.Inward.X != 0 && (far == nil || door.Position.Distance(md.Start) > far.Position.Distance(md.Start)) {
				far = door
			}
		}
	}
	if far == nil || far.Position.Distance(md.Start) < 100 {
		t.Fatal("no remote side door")
	}
	r.camera.Target = worldPosition(far.Position, 1)
	r.cameraTarget = r.camera.Target
	r.camera.Position = rl.Vector3Add(r.camera.Target, v3(6*far.Inward.X, 4, 5))
	r.camera.Fovy = 40
	snap.Doors = []protocol.DoorState{{ID: far.ID, Position: far.Position, Width: far.Width}}
	for range 2 {
		name := "maze-" + string(r.Mode())
		clear(r.gates.motion)
		snap.Doors[0].Closed = true
		closed := frame(name + "-closed")
		clear(r.gates.motion)
		snap.Doors[0].Closed = false
		if bytes.Equal(closed, frame(name+"-open")) {
			t.Fatal("remote gate", name)
		}
		r.ToggleMode("")
	}
	checkThreshold := func(name string, d *dungeon.Dungeon, gate *dungeon.Door) {
		t.Helper()
		saved := r.camera
		defer func() { r.camera = saved }()
		room := d.Room(d.FindRoom(gate.Position.Add(gate.Inward)))
		snap = protocol.Snapshot{}
		index := 0
		for _, other := range d.AllRooms() {
			if other == room {
				index = len(snap.Rooms)
			}
			snap.Rooms = append(snap.Rooms, protocol.RoomState{ID: other.ID, Visited: other != room})
			for _, door := range d.RoomDoors(other) {
				snap.Doors = append(snap.Doors, protocol.DoorState{ID: door.ID, Position: door.Position, Width: door.Width})
			}
		}
		for _, f := range d.Fountains {
			snap.Fountains = append(snap.Fountains, protocol.FountainState{ID: f.ID, Position: f.Position})
		}
		r.cameraTarget = worldPosition(gate.Position.Add(gate.Inward.Mul(2)), 0)
		r.camera = rl.NewCamera3D(rl.Vector3Add(r.cameraTarget, v3(0, 20, 0)), r.cameraTarget, worldPosition(gate.Inward, 0), 13, rl.CameraOrthographic)
		// The camera is perpendicular to the floor, with +screen up pointing inside.
		light := func(pixels []byte, depth float32) int {
			x, y := rl.GetScreenWidth()/2, rl.GetScreenHeight()/2-int((depth-2)*float32(rl.GetScreenHeight())/13)
			total := 0
			for j := -3; j <= 3; j++ {
				for i := -6; i <= 6; i++ {
					k := 4 * ((y+j)*rl.GetScreenWidth() + x + i)
					total += int(pixels[k]) + int(pixels[k+1]) + int(pixels[k+2])
				}
			}
			return total / (7 * 13 * 3)
		}
		for range 2 {
			key := name + "-" + string(r.Mode())
			r.camera.Fovy = 13 // ToggleMode restores the gameplay field of view.
			snap.Rooms[index].Visited = false
			dark := frame(key + "-before")
			if name == "remote" {
				original := r.camera
				r.camera.Target = worldPosition(gate.Position.Add(gate.Inward.Mul(4)), 0)
				r.camera.Position = rl.Vector3Add(r.camera.Target, v3(0, 20, 0))
				r.camera.Up = worldPosition(gate.Inward.Perp(), 0)
				rotated := frame(key + "-rotated")
				r.camera = original
				if light(rotated, 2) != 0 {
					t.Error(key, "rotation revealed room")
				}
			}
			if room.Role == dungeon.RoleRest {
				room.Role = dungeon.RoleCombat
				combat := frame(key + "-combat")
				room.Role = dungeon.RoleRest
				// Compare the entire doorway and floor without unrelated flickering torches.
				w, h := rl.GetScreenWidth(), rl.GetScreenHeight()
				for y := 0; y < h; y++ {
					a, b := 4*(y*w+w/2-h/4), 4*(y*w+w/2+h/4)
					if !bytes.Equal(dark[a:b], combat[a:b]) {
						t.Error(key, "rest revealed by appearance")
						break
					}
				}
			}
			snap.Rooms[index].Visited = true
			lit := frame(key + "-after")
			corridor, edge, middle, deep := light(dark, -1.8), light(dark, 1.1), light(dark, 2.2), light(dark, 4)
			t.Log(key, corridor, edge, middle, deep, light(lit, 4))
			if corridor < 5 || edge < 6 || middle >= edge || deep != 0 || light(lit, 4) < 6 {
				t.Error(key, "invalid threshold fade", corridor, edge, middle, deep, light(lit, 4))
			}
			r.ToggleMode("")
		}
	}
	checkThreshold("remote", md, far)
	r.InstallMap(5, graph)
	r.camera.Target = v3(9, 1, 0)
	r.cameraTarget = r.camera.Target
	r.camera.Position = v3(3, 5, 5)
	r.camera.Fovy = 40
	for i, g := range graph.RoomDoors(graph.Room("f")) {
		checkThreshold(fmt.Sprintf("spring-%d", i), graph, g)
	}
	r.InstallMap(6, graph)
	gate := graph.Doors["s/s-b"]
	snap = protocol.Snapshot{Doors: []protocol.DoorState{{ID: gate.ID, Position: gate.Position, Width: gate.Width, Closed: true}}}
	for i := 0; i < 2; i++ {
		name := "graph-" + string(r.Mode())
		snap.Doors[0].Closed = true
		clear(r.gates.motion)
		closed := frame(name + "-closed")
		snap.Doors[0].Closed = false
		clear(r.gates.motion)
		if bytes.Equal(closed, frame(name+"-open")) {
			t.Fatal("missing side gate", name)
		}
		r.ToggleMode("")
	}
}

func guardianSwingFrames(t *testing.T, r *Renderer, snap *protocol.Snapshot, enemy protocol.EnemyState, frame func(string) []byte) {
	t.Helper()
	for range 2 {
		for _, speed := range []float32{0, 1} {
			for _, distance := range []string{"near", "edge"} {
				snap.Enemies = nil
				for i := range snap.Players {
					p := &snap.Players[i]
					p.ID += 10
					p.Position.X = float32(i-1)*3.6 - .85
					p.Velocity.Y = speed
					p.AttackDuration = float32(config.SwordChain[i].Ticks) / protocol.TickRate
					e := enemy
					e.ID += protocol.EntityID(i)
					e.Position = p.Position
					if distance == "near" {
						e.Position.Y += .70
						e.Position.X += .48
					} else {
						// Place each target just inside its step's sector.
						angle := math.Acos(float64(config.SwordChain[i].MinDot)) - .01
						radius := config.Classes[protocol.Guardian].AttackRange
						e.Position.X += radius * float32(math.Sin(angle))
						e.Position.Y += radius * float32(math.Cos(angle))
					}
					snap.Enemies = append(snap.Enemies, e)
				}
				previousPercent := 0
				for _, percent := range []int{0, 40, 52, 54, 60, 66, 68, 76, 96} {
					if r.stylized != nil {
						// All three steps are displayed side by side at equal phase.
						r.stylized.time += .006 * float32(percent-previousPercent)
						previousPercent = percent
					}
					for i := range snap.Players {
						p := &snap.Players[i]
						p.AttackStateLeft = p.AttackDuration * float32(100-percent) / 100
					}
					for _, camera := range []struct {
						name string
						pos  point3
						fovy float32
					}{{"front", v3(-.6, 2, 5.5), 43}, {"top", v3(-.6, 11, .01), 26}} {
						r.camera.Position = camera.pos
						r.camera.Target = v3(-.6, 1, 0)
						r.camera.Fovy = camera.fovy
						frame(fmt.Sprintf("sword-%s-%s-%g-%s-%02d", r.Mode(), camera.name, speed, distance, percent))
					}
					if distance == "edge" && percent >= 52 && percent <= 68 {
						checkGuardianTips(t, r, snap.Players, percent)
					}
				}
			}
		}
		// Keep one actor across consecutive attacks, with no idle snapshot.
		saved := *snap
		hero := snap.Players[0]
		hero.Position = protocol.Vec2{}
		hero.ID += 100
		hero.AvatarStart, hero.AvatarUntil = 1, 10
		snap.Tick = 30
		snap.Players = []protocol.PlayerState{hero}
		snap.Enemies = nil
		r.camera.Position = v3(0, 7, .01)
		r.camera.Target = v3(0, 0, 0)
		r.camera.Fovy = 62
		for i, aim := range []protocol.Vec2{{Y: 1}, {X: 1}, {Y: -1}} {
			p := &snap.Players[0]
			p.SwordStep, p.Aim = uint8(i+1), aim
			p.AttackDuration = float32(config.SwordChain[i].Ticks) / protocol.TickRate
			p.AttackStateLeft = p.AttackDuration
			frame(fmt.Sprintf("avatar-%s-%d-start", r.Mode(), i+1))
			if r.stylized != nil {
				r.stylized.time += .6 * p.AttackDuration
			}
			p.AttackStateLeft = .4 * p.AttackDuration
			snap.Tick += uint64(math.Ceil(float64(config.SwordChain[i].Ticks) * .6))
			frame(fmt.Sprintf("avatar-%s-%d-contact", r.Mode(), i+1))
			if r.stylized != nil {
				r.stylized.time += .4 * p.AttackDuration
			}
			snap.Tick += uint64(math.Floor(float64(config.SwordChain[i].Ticks) * .4))
			p.AttackStateLeft = .01
			frame(fmt.Sprintf("avatar-%s-%d-end", r.Mode(), i+1))
		}
		*snap = saved
		r.ToggleMode("")
	}
}

// Measure from the rendered grip, including the rig's scale and torso lift.
// The server resolves the entire cone once, as the tip crosses its centre.
func checkGuardianTips(t *testing.T, r *Renderer, players []protocol.PlayerState, percent int) {
	t.Helper()
	for _, p := range players {
		var tip point3
		if s := r.stylized; s != nil {
			rig := s.cryptActors["guardian"]
			pose := s.actorPoses[p.ID].last
			grip := pose[rig.grip]
			lift := rl.Vector3Scale(rl.Vector3Subtract(pose[rig.head].Translation, pose[rig.hip].Translation), .151)
			grip.Translation = rl.Vector3Add(rl.Vector3Scale(grip.Translation, s.placements["guardian"].scale.Y), lift)
			tip = rl.Vector3Transform(v3(0, 1.139, 0), socketMatrix(grip, v3(0, 0, 1), math.Pi/2))
		} else {
			hand, axis, _ := swordArc(p.SwordStep, swordTempo(float32(percent)/100)).voxelSwordPose(0)
			tip = rl.Vector3Add(hand, rl.Vector3Scale(axis, 1.25))
		}
		if percent == 52 || percent == 68 {
			sign := float32(1)
			if percent == 52 {
				sign = -1
			}
			if p.SwordStep == 2 {
				sign = -sign
			}
			if tip.X*sign < 1.25 || (p.SwordStep == 3 && (tip.Y < 1.05 || tip.Y > 1.5)) {
				t.Errorf("%s step %d at %d%%: unexpected tip %v", r.Mode(), p.SwordStep, percent, tip)
			}
		}
		if p.Velocity.Y == 0 {
			t.Logf("%s step=%d %d%% tip=(%.2f %.2f %.2f)", r.Mode(), p.SwordStep, percent, tip.X, tip.Y, tip.Z)
		}
		// For 3D retain the same bounds on actual contact frames in
		// heroInputSocketRegression; this synthetic helper only reconstructs
		// pre-correction clip transforms rather than final mesh submissions.
		if r.stylized == nil && percent == 60 && (math.Abs(float64(tip.X)) > .22 || tip.Z < 1.95 || tip.Z > 2.42) {
			t.Errorf("step %d contact off centre %v", p.SwordStep, tip)
		}
	}
}
