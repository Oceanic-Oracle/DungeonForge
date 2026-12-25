package render

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func testShoutArea() p.Area {
	return p.Area{Owner: 1, Skill: p.Shout, CastTick: 120, Center: p.Vec2{X: 2, Y: -1}, Direction: p.Vec2{X: .8, Y: .6}, Radius: 5, Until: 4.55}
}
func testStompLegs() [2][3]point3 {
	return [2][3]point3{{v3(.16, .76, .01), v3(.18, .42, .13), v3(.17, .18, -.21)}, {v3(-.16, .76, -.01), v3(-.17, .54, .27), v3(-.18, .27, .25)}}
}

func TestGuardianStomp46ePhysicalPose(t *testing.T) {
	a := testShoutArea()
	base := worldPosition(a.Center, 0)
	yaw := float32(.37)
	legs := testStompLegs()
	mat := modelTransform(base, v3(1, 1, 1), yaw)
	anticipation := stompAt(a, -1.65).body(base, yaw, legs, .013)
	if math.Abs(float64(anticipation.legs[0][2].Y-.013)) > .0001 || math.Abs(float64(anticipation.legs[1][2].Y-(.013+.43))) > .0001 {
		t.Fatal("wrong raised boot / support foot", anticipation.legs)
	}
	impact := stompAt(a, 0).body(base, yaw, legs, .013)
	ground := shoutContactPoint(a)
	foot := rl.Vector3Transform(impact.legs[1][2], mat)
	if (p.Vec2{X: foot.X, Y: foot.Z}).Distance(ground) > .0001 || math.Abs(float64(foot.Y-.013)) > .0001 || math.Abs(float64(impact.legs[0][2].Y-.013)) > .0001 {
		t.Fatal("actual striking sole missed locked point", foot, ground, impact.legs)
	}
	if impact.shift.Y > -.13 || impact.legs[1][0].Y >= legs[1][0].Y || impact.legs[1][1] == legs[1][1] {
		t.Fatal("stomp simply translated model without knee/hip bend")
	}
	for i, leg := range impact.legs {
		for j := 1; j < 3; j++ {
			if rl.Vector3Distance(leg[j-1], leg[j]) > rl.Vector3Distance(legs[i][j-1], legs[i][j])*1.15 {
				t.Fatal("stretching stance", i, j, leg)
			}
		}
	}
	// The torso and sword socket translate/rotate together, preserving their
	// relative distance; source animation is not modified or restarted.
	shoulder, grip := v3(-.4, 1.35, 0), v3(-.6, .96, .28)
	if math.Abs(float64(rl.Vector3Distance(impact.upper(shoulder), impact.upper(grip))-rl.Vector3Distance(shoulder, grip))) > .0001 {
		t.Fatal("shoulder/weapon separated")
	}
	// Holding still keeps both feet planted; moving the authoritative actor
	// well away from the contact smoothly releases that old world anchor.
	moving := stompAt(a, 6).body(rl.Vector3Add(base, v3(1.5, 0, 1.2)), yaw, legs, .013)
	if moving.plant != 0 || moving.legs[0][2] != legs[0][2] || moving.legs[1][2] != legs[1][2] {
		t.Fatal("stranded foot during movement", moving)
	}
	if pose := stompAt(a, 13).body(base, yaw, legs, .013); pose.legs != legs || pose.shift != (point3{}) {
		t.Fatal("original pose not restored")
	}
}

func TestGuardianStomp46eBufferedAndLate(t *testing.T) {
	a := testShoutArea()
	h := p.PlayerState{ID: 1, Class: p.Guardian}
	f := skillFrame{snapshot: p.Snapshot{Tick: 120, SwarmTick: 118, Areas: []p.Area{a}}}
	early := f.guardianStomp(h)
	if early.lift < .25 {
		t.Fatal("missing already-confirmed anticipation", early)
	}
	if got := f.guardianStomp(h); !reflect.DeepEqual(got, early) {
		t.Fatal("repeat snapshot restarts stamp")
	}
	f.snapshot.SwarmTick = 120
	contact := f.guardianStomp(h)
	if contact.lift != 0 || contact.dip < .13 {
		t.Fatal("motion did not contact on tick", contact)
	}
	// A late first snapshot samples recovery. No artificial replay or delay.
	late := skillFrame{snapshot: p.Snapshot{Tick: 125, SwarmTick: 125, Areas: []p.Area{a}}}
	if pose := late.guardianStomp(h); pose.lift != 0 || pose.dip <= 0 || pose.weight >= 1 {
		t.Fatal("late snapshot replayed windup", pose)
	}
	for _, fps := range []float64{30, 60, 144} {
		var peak, minY float32
		minY = 1
		for n := 0; n < int(fps); n++ {
			t0 := -3 + float64(n)*p.TickRate/fps
			f.snapshot.Tick = 140
			f.snapshot.SwarmTick = 120 + t0
			pose := f.guardianStomp(h)
			peak = max(peak, pose.lift)
			minY = min(minY, -pose.dip)
			if t0 >= 0 && pose.lift != 0 {
				t.Fatal("post-contact second boot lift", fps, t0)
			}
		}
		if peak < .25 || minY > -.13 || f.guardianStomp(h).weight != 0 {
			t.Fatal("stamp not frame-rate independent", fps, peak, minY)
		}
	}
	h.Dead = true
	f.snapshot.SwarmTick = 120
	if f.guardianStomp(h).weight != 0 {
		t.Fatal("dead hero stamps")
	}
	h.Dead = false
	h.ID = 2
	if f.guardianStomp(h).weight != 0 {
		t.Fatal("other hero stamps")
	}
}

// Capture the original animated guardian being drawn, with a genuine
// sword pose layered simultaneously. Inspect the GPU mesh submissions for
// the existing boots, not a stand-in model or a disconnected drawing.
func TestGuardianStomp46eActualRig(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GPU")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(1100, 620, "Guardian stomp check")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	r := New()
	defer r.Close()
	r.InstallMap(1, dungeon.Standard())
	area := testShoutArea()
	area.Center = p.Vec2{}
	area.Direction = p.Vec2{Y: 1}
	hero := p.PlayerState{ID: 1, Class: p.Guardian, Position: area.Center, Aim: p.Vec2{X: .30, Y: 1}, AttackPending: true, AttackDuration: .6, AttackStateLeft: .24, SwordStep: 2, Resources: p.Resources{HP: 150, MaxHP: 150}}
	camera := rl.Camera3D{Position: v3(3.2, 2.7, 6.6), Target: v3(0, 1.08, 0), Up: v3(0, 1, 0), Fovy: 28}
	r.camera = camera
	s := r.stylized
	s.effects = &r.effects
	for order, tick := range []float64{118.4, 120, 121.8, 126, 133} {
		snap := p.Snapshot{RunID: 1, Tick: 133, SwarmTick: tick, Players: []p.PlayerState{hero}, Areas: []p.Area{area}}
		r.effects.update(snap)
		s.Update(snap, camera, point3{}, 1./60)
		rl.BeginDrawing()
		rl.ClearBackground(rgb(0x293443))
		rl.BeginMode3D(camera)
		s.outline = &wardOutline{}
		s.DrawPlayer(hero, snap.Tick)
		parts := s.outline.parts
		s.outline = nil
		rig := s.cryptActors["guardian"]
		if rig == nil {
			t.Fatal("missing source guardian rig")
		}
		bootID := rig.parts[bootPart].VaoID
		var boots []point3
		for _, part := range parts {
			if part.mesh.VaoID == bootID {
				boots = append(boots, rl.Vector3Transform(point3{}, part.transform))
			}
		}
		if len(boots) != 2 {
			t.Fatal("did not submit original two boot meshes", len(boots))
		}
		if order == 0 && (boots[1].Y < .25 || math.Abs(float64(boots[0].Y)) > .05) {
			t.Fatal("actual rig did not lift one boot", boots)
		}
		if order == 1 {
			sampled := s.actorPoses[1].last
			scale := s.placements["guardian"].scale.Y
			lift := rl.Vector3Scale(rl.Vector3Subtract(sampled[rig.head].Translation, sampled[rig.hip].Translation), .151)
			var legs [2][3]point3
			for i, leg := range rig.legs {
				for j, id := range leg {
					legs[i][j] = rl.Vector3Add(rl.Vector3Scale(sampled[id].Translation, scale), rl.Vector3Scale(lift, float32(2-j)/2))
				}
			}
			t.Logf("base sampled legs %v, stomp legs %v", legs, s.actorPoses[1].stomp.body(worldPosition(hero.Position, 0), s.actorPoses[1].yaw, legs, .013).legs)
			want := shoutContactPoint(area)
			if (p.Vec2{X: boots[1].X, Y: boots[1].Z}).Distance(want) > .04 || math.Abs(float64(boots[1].Y)) > .04 || math.Abs(float64(boots[0].Y)) > .04 {
				t.Fatal("actual rig sole missed impact", boots, want)
			}
		}
		if s.actorPoses[1].guardianSwing != 2 || s.actorPoses[1].clip != "sword_attack" {
			t.Fatal("interrupted sword clip", s.actorPoses[1].clip, s.actorPoses[1].guardianSwing)
		}
		rl.EndMode3D()
		captureGuardianStamp(t, fmt.Sprintf("guardian-stomp-%02d-3d", order))
		rl.EndDrawing()
	}
	// Repeat a running + swing sample with/without the cosmetic event at
	// exactly the same mixer clock. The stored source animation must be
	// bit-for-bit unchanged: only the displayed sockets are deformed.
	hero.Velocity = p.Vec2{Y: 3}
	running := p.Snapshot{RunID: 1, Tick: 133, SwarmTick: 120, Players: []p.PlayerState{hero}, Areas: []p.Area{area}}
	s.time += .2
	r.effects.update(running)
	rl.BeginDrawing()
	rl.ClearBackground(rgb(0x293443))
	rl.BeginMode3D(camera)
	s.DrawPlayer(hero, running.Tick)
	source := append([]rl.Transform(nil), s.actorPoses[1].last...)
	if !s.actorPoses[1].layered {
		t.Fatal("stomp disabled running sword layer")
	}
	running.Areas = nil
	r.effects.update(running)
	s.DrawPlayer(hero, running.Tick)
	if !reflect.DeepEqual(source, s.actorPoses[1].last) {
		t.Fatal("stomp contaminated sampled source animation")
	}
	rl.EndMode3D()
	rl.EndDrawing()
	hero.Velocity = p.Vec2{}
	r.ToggleMode("")
	for order, tick := range []float64{118.4, 120, 121.8, 126, 133} {
		snap := p.Snapshot{RunID: 1, Tick: 133, SwarmTick: tick, Players: []p.PlayerState{hero}, Areas: []p.Area{area}}
		r.effects.update(snap)
		rl.BeginDrawing()
		rl.ClearBackground(rgb(0x293443))
		rl.BeginMode3D(camera)
		r.geometry.outline = &wardOutline{}
		r.drawPlayerModel(hero, snap.Tick)
		parts := r.geometry.outline.parts
		r.geometry.outline = nil
		var boots []point3
		for _, part := range parts {
			// Identify the existing .24 x .14 x .40 boot boxes by their
			// actual mesh transform dimensions, excluding knee/torso blocks.
			origin := rl.Vector3Transform(point3{}, part.transform)
			width := rl.Vector3Distance(origin, rl.Vector3Transform(v3(1, 0, 0), part.transform))
			height := rl.Vector3Distance(origin, rl.Vector3Transform(v3(0, 1, 0), part.transform))
			depth := rl.Vector3Distance(origin, rl.Vector3Transform(v3(0, 0, 1), part.transform))
			if math.Abs(float64(width-.24)) < .001 && math.Abs(float64(height-.14)) < .001 && math.Abs(float64(depth-.40)) < .001 {
				boots = append(boots, rl.Vector3Transform(v3(0, -.5, 0), part.transform))
			}
		}
		if len(boots) != 2 {
			t.Fatal("actual voxel boot boxes not drawn", boots)
		}
		if order == 0 && (boots[1].Y < .25 || math.Abs(float64(boots[0].Y)) > .05) {
			t.Fatal("voxel missed grounded support/lift", boots)
		}
		if order == 1 {
			want := shoutContactPoint(area)
			if (p.Vec2{X: boots[1].X, Y: boots[1].Z}).Distance(want) > .08 || math.Abs(float64(boots[1].Y)) > .04 || math.Abs(float64(boots[0].Y)) > .04 {
				t.Fatal("voxel contact missed physical sole", boots, want)
			}
		}
		rl.EndMode3D()
		captureGuardianStamp(t, fmt.Sprintf("guardian-stomp-%02d-voxel", order))
		rl.EndDrawing()
	}
}
func captureGuardianStamp(t *testing.T, name string) {
	t.Helper()
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	im := captureFramebuffer()
	defer rl.UnloadImage(im)
	if !rl.ExportImage(*im, filepath.Join(dir, name+".png")) {
		t.Fatal("capture failed", name)
	}
}
