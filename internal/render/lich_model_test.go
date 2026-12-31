package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestLichModelMeshKitAndPhysicalProps(t *testing.T) {
	for _, voxel := range []bool{false, true} {
		parts := carveLich(voxel)
		for j, m := range parts {
			if len(m.vertices) == 0 || len(m.vertices)*2 != len(m.texcoords)*3 || len(m.paint) != len(m.texcoords)*2 {
				t.Fatal("empty or incomplete lich part", voxel, j)
			}
			for _, x := range m.vertices {
				if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
					t.Fatal("invalid mesh coordinate", voxel, j, x)
				}
			}
		}
		for _, part := range []int{lichCrystalBase, lichCrystalGem, lichPrisonRib} {
			radius := float32(config.LichCrystalRadius)
			if part == lichPrisonRib {
				radius = config.LichPrisonBody
			}
			m := parts[part]
			for i := 0; i < len(m.vertices); i += 3 {
				x, z := m.vertices[i], m.vertices[i+2]
				if float32(math.Hypot(float64(x), float64(z))) > radius+.08 {
					t.Fatal("prop mesh greatly exceeds hit body", voxel, part, x, z, radius)
				}
			}
		}
	}
}

func TestLichTabletsByPhase(t *testing.T) {
	_, _, boss := lichFXFixture()
	for phase := 1; phase <= 3; phase++ {
		k := protocol.LichState{ID: boss.ID, Phase: phase, Action: protocol.LichIdle, Direction: protocol.Vec2{Y: 1}}
		rig := buildLichPose(boss, protocol.Snapshot{Tick: 120, Lich: &k})
		for i := range 4 {
			m, strength := lichTabletPose(rig, 4, i)
			if (strength > .99) != (i < (phase-1)*2) {
				t.Fatal("unexpected active tablet", phase, i, strength)
			}
			if strength > 0 {
				next, _ := lichTabletPose(rig, 4+1.0/60, i)
				from, to := jointPoint(m, 0, 0, 0), jointPoint(next, 0, 0, 0)
				if d := rl.Vector3Distance(from, to); !(d > 0 && d < .04) {
					t.Fatal("discontinuous tablet motion", phase, i, d)
				}
			}
		}
	}
}

func TestLichCastPoseSocketsAndRecoverContinuity(t *testing.T) {
	e := protocol.EnemyState{ID: 1, Kind: protocol.Lich, Position: protocol.Vec2{X: 4, Y: -2}, Aim: protocol.Vec2{X: 4, Y: -1}}
	actions := []protocol.LichAction{protocol.LichVolley, protocol.LichCurse, protocol.LichTeleport,
		protocol.LichSummon, protocol.LichCrystals, protocol.LichDrain, protocol.LichRaise,
		protocol.LichPrisonCast, protocol.LichReap, protocol.LichCollapse}
	for i, action := range actions {
		phase := 1
		if i >= 3 {
			phase = 2
		}
		if i >= 8 {
			phase = 3
		}
		k := protocol.LichState{ID: e.ID, Phase: phase, Action: action, Start: 100, End: 128, Direction: protocol.Vec2{Y: 1}}
		for _, fps := range []float64{30, 60, 120, 144} {
			for tick := float64(k.Start); tick <= float64(k.End); tick += protocol.TickRate / fps {
				s := protocol.Snapshot{Lich: &k, Tick: 130, SwarmTick: tick}
				p := buildLichPose(e, s)
				staff, free, core := lichCastSockets(s, e)
				for _, v := range []point3{staff, free, core} {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || v.Y < .45 || v.Y > 3.5 {
						t.Fatal("invalid cast socket", action, fps, tick, v)
					}
				}
				for j := range p.shoulder {
					if d := rl.Vector3Distance(p.shoulder[j], p.elbow[j]); math.Abs(float64(d-.42)) > .0001 {
						t.Fatal("stretched upper arm", action, j, d)
					}
					if d := rl.Vector3Distance(p.elbow[j], p.wrist[j]); math.Abs(float64(d-.47)) > .0001 {
						t.Fatal("stretched forearm", action, j, d)
					}
				}
				want := rl.Vector3Transform(v3(0, lichStaffGemHeight, .012), rl.MatrixMultiply(p.staff, p.root))
				if rl.Vector3Distance(want, staff) > .00001 {
					t.Fatal("staff effect detached", action, staff, want)
				}
				next := protocol.Snapshot{Lich: &k, Tick: 130, SwarmTick: tick + .001}
				ns, nf, _ := lichCastSockets(next, e)
				if rl.Vector3Distance(staff, ns) > .004 || rl.Vector3Distance(free, nf) > .004 {
					t.Fatal("noncontinuous cast", action, tick)
				}
			}
		}
		before := buildLichPose(e, protocol.Snapshot{Lich: &k, Tick: k.End})
		rest := k
		rest.LastAction, rest.Action, rest.Contact, rest.Start, rest.End = action, protocol.LichRecover, k.End, k.End, k.End+24
		after := buildLichPose(e, protocol.Snapshot{Lich: &rest, Tick: rest.Start})
		for j := range before.wrist {
			if rl.Vector3Distance(before.wrist[j], after.wrist[j]) > .0001 {
				t.Fatal("cast/recover moved the held weapon", action, j)
			}
		}
		end := buildLichPose(e, protocol.Snapshot{Lich: &rest, Tick: rest.End})
		idle := rest
		idle.Action = protocol.LichIdle
		next := buildLichPose(e, protocol.Snapshot{Lich: &idle, Tick: rest.End})
		if rl.Vector3Distance(end.wrist[0], next.wrist[0]) > .0001 || rl.Vector3Distance(end.wrist[1], next.wrist[1]) > .0001 {
			t.Fatal("recover/idle jumped", action)
		}
	}
}

func TestLichDeathUnravelsAndStopsGlow(t *testing.T) {
	e := protocol.EnemyState{ID: 1, Kind: protocol.Lich, Dead: true, PhaseTick: 150, Aim: protocol.Vec2{Y: 1}}
	a := buildLichPose(e, protocol.Snapshot{Tick: 150})
	b := buildLichPose(e, protocol.Snapshot{Tick: 175})
	c := buildLichPose(e, protocol.Snapshot{Tick: 204})
	if a.fade != 0 || b.fade <= a.fade || c.fade != 1 || c.gesture.glow != 0 || c.gesture.hover != 0 {
		t.Fatal("incomplete lich collapse", a.fade, b.fade, c.fade, c.gesture)
	}
}

// Actual GPU preview in both game render modes; no concept-art rendering
// or external assets. Show a cast on the same anatomical kit as the idle.
func TestLichModelReview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL and export folder")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	const w, h = 1440, 820
	rl.InitWindow(w, h, "DungeonForge / Lich")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	r := New()
	defer r.Close()
	r.InstallMap(0, dungeon.Standard())
	for mode := 0; mode < 2; mode++ {
		for sheet := 0; sheet < 2; sheet++ {
			// A clear model-sheet camera, then a raised inspection
			// angle on the actual attackable support entities.
			r.camera = rl.Camera3D{Position: v3(0, 2.9, 10), Target: v3(0, 1.68, 0), Up: v3(0, 1, 0), Fovy: 6.25, Projection: rl.CameraOrthographic}
			spacing := float32(3.55)
			if sheet == 1 {
				spacing = 2.68
				r.camera.Position = v3(0, 6.7, 9.0)
				r.camera.Target.Y = .92
				r.camera.Fovy = 4.85
			}
			s := protocol.Snapshot{Tick: 120}
			if r.stylized != nil {
				r.stylized.Update(s, r.camera, r.camera.Target, 0)
				r.stylized.setInt("shadowsEnabled", 0)
			}
			rl.BeginDrawing()
			rl.ClearBackground(rgb(0x26303c))
			rl.DrawRectangleGradientV(0, 0, w, h, rgb(0x343e4a), rgb(0x1c2431))
			rl.BeginMode3D(r.camera)
			for j := 0; j < 3; j++ {
				pos := protocol.Vec2{X: float32(j-1) * spacing}
				if sheet == 0 {
					pos.X -= .15
				}
				id := protocol.EntityID(j + 1)
				e := protocol.EnemyState{ID: id, Kind: protocol.Lich, Position: pos}
				k := protocol.LichState{ID: id, Phase: j + 1, Direction: protocol.Vec2{X: .25, Y: .968}, Start: 96, End: 120}
				e.Aim = pos.Add(k.Direction)
				rl.DrawCylinder(worldPosition(pos, -.044), .83, .83, .07, 32, rgb(0x18212a))
				if sheet == 0 {
					k.Action = []protocol.LichAction{protocol.LichIdle, protocol.LichRaise, protocol.LichReap}[j]
					if j == 2 {
						k.Direction = protocol.Vec2{X: -.45, Y: .89}
						e.Aim = pos.Add(k.Direction)
					}
					s.Lich = &k
					drawLich(r.geometry, e, s, r.stylized)
					fx := newLichSpellMesh(&r.kingWake, r.camera, nil, "", pos, true)
					fx.lichSoulFire(buildLichPose(e, s), float32(lichTime(s)/protocol.TickRate))
					fx.flush()
				} else {
					switch j {
					case 0:
						k.Action = protocol.LichCurse
						s.Lich = &k
						drawLich(r.geometry, e, s, r.stylized)
					case 1:
						e.Kind = protocol.LichCrystal
						drawLich(r.geometry, e, s, r.stylized)
					case 2:
						center := pos
						hero := protocol.PlayerState{ID: 99, Class: protocol.Guardian, Position: center, Aim: protocol.Vec2{X: -.744, Y: .668}}
						if r.stylized != nil {
							r.stylized.DrawPlayer(hero, 120)
						} else {
							r.drawPlayerModel(hero, 120)
						}
						e.Kind = protocol.LichPrison
						e.Position = center.Add(hero.Aim.Mul(config.LichPrisonSocket))
						e.Aim, e.SwarmPoint = center, center
						drawLich(r.geometry, e, s, r.stylized)
					}
				}
			}
			rl.EndMode3D()
			drawText("DUNGEONFORGE / ЛИЧ", 38, 26, 32, rgb(0xc3e6e3))
			labels := []string{"I  ОЖИДАНИЕ", "II  ВОСКРЕШЕНИЕ", "III  ЖАТВА"}
			if sheet == 1 {
				labels = []string{"ЛИЧ", "ЗАЩИТНЫЙ КРИСТАЛЛ", "КОСТЯНАЯ ТЮРЬМА"}
			}
			for j, label := range labels {
				x := int32(95 + j*455)
				rl.DrawRectangle(x, 728, 42, 4, rgb(0xa286ce))
				drawText(label, x, 748, 21, rgb(0xcdd8dc))
			}
			rl.DrawRenderBatchActive()
			im := captureFramebuffer()
			name := filepath.Join(dir, fmt.Sprintf("lich-%s-%d.png", r.Mode(), sheet))
			ok := rl.ExportImage(*im, name)
			rl.UnloadImage(im)
			rl.EndDrawing()
			if !ok {
				t.Fatal("failed Lich preview", name)
			}
		}
		r.ToggleMode("")
	}
}

func TestLichInterruptedDrainRecoilsInsteadOfReleasing(t *testing.T) {
	e := protocol.EnemyState{ID: 1, Kind: protocol.Lich, Aim: protocol.Vec2{Y: 1}}
	k := protocol.LichState{ID: 1, Phase: 2, Action: protocol.LichRecover, LastAction: protocol.LichDrain, Start: 124, End: 160, Contact: 0, Direction: protocol.Vec2{Y: 1}}
	cancelled := buildLichPose(e, protocol.Snapshot{Tick: 124, Lich: &k})
	k.Contact = 124
	released := buildLichPose(e, protocol.Snapshot{Tick: 124, Lich: &k})
	if cancelled.gesture.glow >= released.gesture.glow || cancelled.wrist[1].Z >= released.wrist[1].Z-.15 || cancelled.gesture.lean >= 0 {
		t.Fatal("interrupted soul drain looked like a completed cast", cancelled.gesture, released.gesture)
	}
}

// Use real production durations (including the shortened third phase)
// rather than a fixed 28-tick demonstration. Validate the held staff,
// loaded silhouette, actual impact seam, failed teleport and sub-frame
// continuity even when one tick is rendered in almost five frames.
func TestLichFastCastTimingAndRecovery(t *testing.T) {
	e := protocol.EnemyState{ID: 1, Kind: protocol.Lich, Position: protocol.Vec2{X: 2, Y: 3}, Aim: protocol.Vec2{X: 2, Y: 4}}
	cases := []struct {
		action       protocol.LichAction
		cue, recover uint64
	}{
		{protocol.LichVolley, config.LichVolleyTicks, config.LichVolleyRecover},
		{protocol.LichCurse, config.LichCurseTicks, config.LichCurseRecover},
		{protocol.LichTeleport, config.LichTeleportTicks, config.LichTeleportRecover},
		{protocol.LichCrystals, config.LichCrystalTicks, config.LichCrystalRecover},
		{protocol.LichSummon, config.LichSummonTicks, config.LichSummonRecover},
		{protocol.LichDrain, config.LichDrainTicks, config.LichDrainRecover},
		{protocol.LichPrisonCast, config.LichPrisonTicks, config.LichPrisonRecover},
		{protocol.LichRaise, config.LichRaiseTicks, config.LichRaiseRecover},
		{protocol.LichReap, config.LichReapTicks, config.LichReapRecover},
		{protocol.LichCollapse, config.LichCollapseTicks, config.LichCollapseRecover},
	}
	const start uint64 = 100
	for _, tc := range cases {
		for phase := 1; phase <= 3; phase++ {
			cue, recover := config.LichTempo(phase, tc.cue), config.LichTempo(phase, tc.recover)
			if tc.action == protocol.LichCurse {
				cue = config.LichCurseTicks
			}
			k := protocol.LichState{ID: 1, Phase: phase, Action: tc.action, Start: start, End: start + cue, Direction: protocol.Vec2{Y: 1}}
			pose := func(tick float64) lichRigPose {
				return buildLichPose(e, protocol.Snapshot{Tick: k.End + 1, SwarmTick: tick, Lich: &k})
			}
			loaded, release := lichCastTiming(tc.action)
			wind := pose(float64(start) + float64((loaded+release)*.5)*float64(cue))
			impact := pose(float64(k.End))
			if tc.action != protocol.LichDrain && rl.Vector3Distance(wind.wrist[0], impact.wrist[0])+rl.Vector3Distance(wind.wrist[1], impact.wrist[1]) < .29 {
				t.Fatal("load doesn't give a clear release gesture", tc.action, phase)
			}
			for _, fps := range []float64{30, 60, 120, 144} {
				for tick := float64(start); tick < float64(k.End); tick += protocol.TickRate / fps {
					a, b := pose(tick), pose(tick+.001)
					for j := range a.wrist {
						if rl.Vector3Distance(a.wrist[j], b.wrist[j]) > .004 || math.Abs(float64(rl.Vector3Distance(a.shoulder[j], a.elbow[j])-.42)) > .0001 || math.Abs(float64(rl.Vector3Distance(a.elbow[j], a.wrist[j])-.47)) > .0001 {
							t.Fatal("fast cast discontinuity or changing limb length", tc.action, phase, fps, tick, j)
						}
					}
				}
			}
			k.Action, k.LastAction, k.Contact, k.Start, k.End = protocol.LichRecover, tc.action, k.End, k.End, k.End+recover
			for _, contact := range []uint64{k.Contact, 0} {
				k.Contact = contact
				beg := pose(float64(k.Start))
				for j := range beg.wrist {
					if rl.Vector3Distance(beg.wrist[j], impact.wrist[j]) > .0001 {
						t.Fatal("successful or failed cast changed grip at the seam", tc.action, phase, contact, j)
					}
				}
				end := pose(float64(k.End))
				idleState := k
				idleState.Action = protocol.LichIdle
				idle := buildLichPose(e, protocol.Snapshot{Tick: k.End, Lich: &idleState})
				if rl.Vector3Distance(end.wrist[0], idle.wrist[0]) > .0001 || rl.Vector3Distance(end.wrist[1], idle.wrist[1]) > .0001 {
					t.Fatal("recovery doesn't finish in idle", tc.action, phase)
				}
			}
		}
	}
}

// Model-only timing comparison in the same rendering backends. Each
// sheet freezes the loaded, release and recovery silhouettes, not concept
// art, and uses the exact timings of the current balance revision.
func TestLichFastCastReview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL and export folder")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	const w, h = 1440, 820
	rl.InitWindow(w, h, "DungeonForge / Lich tempo")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	r := New()
	defer r.Close()
	r.InstallMap(0, dungeon.Standard())
	camera := rl.Camera3D{Position: v3(1.7, 4.2, 10), Target: v3(0, 1.58, 0), Up: v3(0, 1, 0), Fovy: 4.7, Projection: rl.CameraOrthographic}
	cases := []struct {
		action       protocol.LichAction
		cue, recover uint64
		phase        int
	}{
		{protocol.LichVolley, config.LichVolleyTicks, config.LichVolleyRecover, 1},
		{protocol.LichTeleport, config.LichTeleportTicks, config.LichTeleportRecover, 3},
		{protocol.LichReap, config.LichReapTicks, config.LichReapRecover, 3},
	}
	for mode := 0; mode < 2; mode++ {
		r.camera = camera // ToggleMode resets the camera projection.
		for _, tc := range cases {
			cue, recover := config.LichTempo(tc.phase, tc.cue), config.LichTempo(tc.phase, tc.recover)
			const start = 100
			s := protocol.Snapshot{Tick: start + cue}
			if r.stylized != nil {
				r.stylized.Update(s, r.camera, r.camera.Target, 0)
				r.stylized.setInt("shadowsEnabled", 0)
			}
			rl.BeginDrawing()
			rl.ClearBackground(rgb(0x26303c))
			rl.DrawRectangleGradientV(0, 0, w, h, rgb(0x343e4a), rgb(0x1c2431))
			rl.BeginMode3D(r.camera)
			for j := 0; j < 3; j++ {
				pos := protocol.Vec2{X: float32(j-1) * 2.68}
				e := protocol.EnemyState{Kind: protocol.Lich, ID: protocol.EntityID(j + 1), Position: pos, Aim: pos.Add(protocol.Vec2{X: .30, Y: .954})}
				k := protocol.LichState{ID: e.ID, Phase: tc.phase, Action: tc.action, Direction: protocol.Vec2{X: .30, Y: .954}, Start: start, End: start + cue}
				loaded, release := lichCastTiming(tc.action)
				s.SwarmTick = float64(k.Start) + float64(cue)*float64((loaded+release)*.5)
				if j == 1 {
					s.SwarmTick = float64(k.End)
				}
				if j == 2 {
					k.Action, k.LastAction, k.Contact, k.Start, k.End = protocol.LichRecover, tc.action, k.End, k.End, k.End+recover
					s.SwarmTick = float64(k.Start) + float64(recover)*.45
				}
				s.Lich = &k
				rl.DrawCylinder(worldPosition(pos, -.044), .83, .83, .07, 32, rgb(0x18212a))
				drawLich(r.geometry, e, s, r.stylized)
			}
			rl.EndMode3D()
			drawText(fmt.Sprintf("DUNGEONFORGE / %s / %d + %d TICKS", tc.action, cue, recover), 38, 26, 27, rgb(0xc3e6e3))
			for j, label := range []string{"ЗАМАХ", "ИМПУЛЬС", "ВОЗВРАТ"} {
				x := int32(95 + j*455)
				rl.DrawRectangle(x, 728, 42, 4, rgb(0xa286ce))
				drawText(label, x, 748, 21, rgb(0xcdd8dc))
			}
			rl.DrawRenderBatchActive()
			im := captureFramebuffer()
			name := filepath.Join(dir, fmt.Sprintf("%s-%s.png", tc.action, r.Mode()))
			ok := rl.ExportImage(*im, name)
			rl.UnloadImage(im)
			rl.EndDrawing()
			if !ok {
				t.Fatal(name)
			}
		}
		r.ToggleMode("")
	}
}

// Progression belongs to the phase entry tick, not to whichever short
// cast happens to be current. Every subsequent cue and packet keeps the
// established aura intensity and phase posture. Compare all rig joints
// through the exact phase boundary at common render frame rates.
func TestLichPhaseRevealAndVolleySeries(t *testing.T) {
	e := protocol.EnemyState{ID: 1, Kind: protocol.Lich, Position: protocol.Vec2{X: 2, Y: 6}, Aim: protocol.Vec2{X: 2, Y: 7}}
	const seam = 100
	for phase := 2; phase <= 3; phase++ {
		old := protocol.LichState{ID: 1, Phase: phase - 1, Action: protocol.LichIdle, PhaseStart: 20, Direction: protocol.Vec2{Y: 1}}
		next := old
		next.Phase, next.PhaseStart = phase, seam
		pose := func(k *protocol.LichState, tick float64) lichRigPose {
			return buildLichPose(e, protocol.Snapshot{Lich: k, Tick: 150, SwarmTick: tick})
		}
		a, b := pose(&old, seam), pose(&next, seam)
		if a.gesture != b.gesture || a.root != b.root {
			t.Fatal("phase reveal snapped before the first frame", phase, a.gesture, b.gesture)
		}
		for _, fps := range []float64{30, 60, 120, 144} {
			for tick := float64(seam); tick <= seam+18; tick += protocol.TickRate / fps {
				a, b := pose(&next, tick), pose(&next, tick+.001)
				if math.Abs(float64(a.gesture.hover-b.gesture.hover)) > .001 || math.Abs(float64(a.gesture.glow-b.gesture.glow)) > .001 || rl.Vector3Distance(a.wrist[0], b.wrist[0]) > .001 || rl.Vector3Distance(a.wrist[1], b.wrist[1]) > .001 {
					t.Fatal("phase reveal discontinuity", phase, tick, fps)
				}
			}
		}
		c := pose(&next, seam+18)
		d := pose(&old, seam+18)
		if c.gesture.hover-d.gesture.hover < .07 || c.gesture.glow-d.gesture.glow < .15 || c.gesture.free.X-d.gesture.free.X < .05 {
			t.Fatal("phase isn't visibly stronger", phase, c.gesture, d.gesture)
		}
		// A brief recovery followed by the timer-stamped next shot.
		// Check real contact, ready and next cue transform seams.
		k := next
		k.Action, k.Start, k.End = protocol.LichVolley, 140, 140+config.LichTempo(phase, config.LichVolleyTicks)
		contact := pose(&k, float64(k.End))
		k.LastAction, k.Action, k.Start, k.Contact, k.End = protocol.LichVolley, protocol.LichRecover, k.End, k.End, k.End+config.LichVolleyBurstRecover(phase)
		atContact := pose(&k, float64(k.Start))
		if atContact.gesture != contact.gesture {
			t.Fatal("series release seam", phase)
		}
		ready := pose(&k, float64(k.End))
		k.Action, k.Start, k.End = protocol.LichVolley, k.End, k.End+config.LichTempo(phase, config.LichVolleyFollowTicks)
		follow := pose(&k, float64(k.Start))
		if ready.gesture != follow.gesture || ready.staff != follow.staff || ready.free != follow.free {
			t.Fatal("second shot jumped from ready", phase, ready.gesture, follow.gesture)
		}
		if ready.gesture.force < .3 || ready.gesture.staffAxis.Z < .5 {
			t.Fatal("staff dropped idle in multi-shot sequence", phase, ready.gesture)
		}
	}
}

// Compare exactly the same mesh kit at each fully established phase, once
// in a useful inspection camera and once from the game's actual distance
// and perspective. The latter is the meaningful brightness/readability
// check: tiny attractive details in the close-up must survive gameplay.
func TestLichPhasePresentationReview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL and export folder")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	const w, h = 1440, 820
	rl.InitWindow(w, h, "DungeonForge / Lich phase aura")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	r := New()
	defer r.Close()
	r.InstallMap(0, dungeon.Standard())
	for mode := 0; mode < 2; mode++ {
		for sheet := 0; sheet < 2; sheet++ {
			camera := rl.Camera3D{Position: v3(0, 4.0, 10), Target: v3(0, 1.58, 0), Up: v3(0, 1, 0), Fovy: 6.1, Projection: rl.CameraOrthographic}
			spacing := float32(3.42)
			if sheet == 1 {
				fov, dist := float32(43), float32(15)
				if r.mode != ModeStylized {
					fov, dist = 48, 19
				}
				camera = rl.Camera3D{Position: r.mode.cameraOffset(dist), Target: v3(0, 0, 0), Up: v3(0, 1, 0), Fovy: fov, Projection: rl.CameraPerspective}
				spacing = 5.1
			}
			r.camera = camera
			s := protocol.Snapshot{Tick: 120}
			if r.stylized != nil {
				r.stylized.Update(s, r.camera, r.camera.Target, 0)
				r.stylized.setInt("shadowsEnabled", 0)
			}
			facing := protocol.Vec2{X: camera.Position.X, Y: camera.Position.Z}.Normalize()
			right := protocol.Vec2{X: facing.Y, Y: -facing.X}
			rl.BeginDrawing()
			rl.ClearBackground(rgb(0x26303c))
			rl.DrawRectangleGradientV(0, 0, w, h, rgb(0x343e4a), rgb(0x1c2431))
			rl.BeginMode3D(r.camera)
			for j := 0; j < 3; j++ {
				pos := right.Mul(float32(j-1) * spacing)
				id := protocol.EntityID(j + 1)
				e := protocol.EnemyState{ID: id, Kind: protocol.Lich, Position: pos, Aim: pos.Add(facing)}
				k := protocol.LichState{ID: id, Phase: j + 1, PhaseStart: 70, Action: protocol.LichIdle, Direction: facing, Start: 96, End: 130}
				s.Lich = &k
				rl.DrawCylinder(worldPosition(pos, -.044), .83, .83, .07, 32, rgb(0x18212a))
				drawLich(r.geometry, e, s, r.stylized)
			}
			rl.EndMode3D()
			drawText("DUNGEONFORGE / ФАЗЫ ЛИЧА", 38, 26, 29, rgb(0xc3e6e3))
			for j, label := range []string{"I  ПРОБУЖДЕНИЕ", "II  ЗАЩИТА", "III  ЯРОСТЬ"} {
				x := int32(95 + j*455)
				rl.DrawRectangle(x, 728, 42, 4, []color.RGBA{rgb(0xa286ce), rgb(0x82e0d1), rgb(0xde83f3)}[j])
				drawText(label, x, 748, 21, rgb(0xcdd8dc))
			}
			rl.DrawRenderBatchActive()
			im := captureFramebuffer()
			name := filepath.Join(dir, fmt.Sprintf("lich-phases-%s-%d.png", r.Mode(), sheet))
			ok := rl.ExportImage(*im, name)
			rl.UnloadImage(im)
			rl.EndDrawing()
			if !ok {
				t.Fatal(name)
			}
		}
		r.ToggleMode("")
	}
}

// Actual signature timing, not a percent of the whole (windup+travel)
// cast. At Release/Active the body has committed, and the later recover
// starts in the same physically held staff/claw pose. Sample subframes
// at the fastest common display rates as well as the server rate.
func TestLichUniquePoseTimeline(t *testing.T) {
	e := protocol.EnemyState{ID: 1, Kind: protocol.Lich, Position: protocol.Vec2{X: 3, Y: 7}, Aim: protocol.Vec2{X: 3, Y: 8}}
	const start = 100
	for phase := 1; phase <= 3; phase++ {
		for _, action := range []protocol.LichAction{protocol.LichGrasp, protocol.LichThread} {
			k := protocol.LichState{ID: 1, Phase: phase, PhaseStart: 50, Start: start, Action: action, Direction: protocol.Vec2{Y: 1}}
			var launch uint64
			if action == protocol.LichGrasp {
				launch = start + config.LichGraspWindupTicks(phase)
				k.End = launch + config.LichGraspTravel
				k.Hand = &protocol.LichHandState{Start: start, Release: launch, Finish: k.End, End: k.End + config.LichGraspFade}
			} else {
				launch = start + config.LichThreadWindupTicks(phase)
				k.End = launch + config.LichThreadTravel
				k.Thread = &protocol.LichThreadState{Anchor: 4, Position: protocol.Vec2{X: 6, Y: 10}, Start: start, Active: launch, End: k.End}
			}
			pose := func(tick float64) lichRigPose {
				return buildLichPose(e, protocol.Snapshot{Tick: k.End + 1, SwarmTick: tick, Lich: &k})
			}
			for _, fps := range []float64{30, 60, 120, 144} {
				for tick := float64(start); tick < float64(k.End); tick += protocol.TickRate / fps {
					a, b := pose(tick), pose(tick+.001)
					for j := range a.wrist {
						if rl.Vector3Distance(a.wrist[j], b.wrist[j]) > .004 || math.Abs(float64(rl.Vector3Distance(a.shoulder[j], a.elbow[j])-.42)) > .0001 || math.Abs(float64(rl.Vector3Distance(a.elbow[j], a.wrist[j])-.47)) > .0001 {
							t.Fatal("signature pose discontinuity or limb stretch", action, phase, tick, fps, j)
						}
					}
				}
			}
			atLaunch, finish := pose(float64(launch)), pose(float64(k.End))
			if action == protocol.LichGrasp && atLaunch.wrist[1].Z-finish.wrist[1].Z < .32 {
				t.Fatal("grasp does not visibly pull the travelling hand", phase, atLaunch.wrist[1], finish.wrist[1])
			}
			if action == protocol.LichThread && atLaunch.gesture.force < .95 || action == protocol.LichThread && finish.gesture.force > .60 {
				t.Fatal("thread not distinct launch versus sustained channel", phase, atLaunch.gesture, finish.gesture)
			}
			k.LastAction, k.Action, k.Start, k.Contact, k.End = action, protocol.LichRecover, k.End, k.End, k.End+20
			k.Thread = nil
			next := pose(float64(k.Start))
			for j := range next.wrist {
				if rl.Vector3Distance(finish.wrist[j], next.wrist[j]) > .0001 {
					t.Fatal("signature recover changed grip", action, phase, j)
				}
			}
		}
	}
}

func TestLichLivingBankTargetAndConfirmedRecoil(t *testing.T) {
	k := protocol.LichState{ID: 1, Phase: 2, Action: protocol.LichGlide, Start: 100, End: 122, Direction: protocol.Vec2{Y: 1}, TargetID: 2}
	e := protocol.EnemyState{ID: 1, Kind: protocol.Lich, Position: protocol.Vec2{X: 3, Y: 7}, Aim: protocol.Vec2{X: 3, Y: 8}}
	s := protocol.Snapshot{Tick: 120, SwarmTick: 111, Lich: &k, Players: []protocol.PlayerState{{ID: 2, Position: protocol.Vec2{X: 6, Y: 8}}}}
	idle := buildLichPose(e, s)
	e.Velocity = protocol.Vec2{X: 4}
	right := buildLichPose(e, s)
	e.Velocity = protocol.Vec2{X: -4}
	left := buildLichPose(e, s)
	if right.gesture.bank < .20 || left.gesture.bank > -.20 || right.gesture.windX < .5 || left.gesture.windX > -.5 {
		t.Fatal("didn't bank with real lateral velocity", right.gesture, left.gesture)
	}
	if jointPoint(right.hood, 0, 0, 0).X <= jointPoint(left.hood, 0, 0, 0).X {
		t.Fatal("physical torso leans opposite to real strafe")
	}
	e.Velocity = protocol.Vec2{Y: 4}
	forward := buildLichPose(e, s)
	e.Velocity = protocol.Vec2{Y: -4}
	back := buildLichPose(e, s)
	if forward.gesture.lean-back.gesture.lean < .35 || forward.gesture.windZ < .5 || back.gesture.windZ > -.5 {
		t.Fatal("forward and retreat don't read differently", forward.gesture, back.gesture)
	}
	for _, p := range []lichRigPose{right, left, forward, back} {
		if p.root.M12 != idle.root.M12 || p.root.M14 != idle.root.M14 {
			t.Fatal("visual lean translated the real ground root", p.root, idle.root)
		}
	}
	if idle.gesture.headYaw < .20 {
		t.Fatal("head ignores actual selected hero", idle.gesture)
	}
	// Future hits cannot initiate recoil, and the response decays to
	// the exact same moving pose instead of altering collision or aim.
	e.Velocity = protocol.Vec2{}
	hit := protocol.HitEffect{TargetID: 1, Tick: 112, Damage: 32, Incoming: protocol.Vec2{X: 1}}
	for _, tc := range []struct {
		tick    float64
		recoils bool
	}{{111.9, false}, {112, false}, {113.4, true}, {115, true}, {120, false}} {
		s.SwarmTick = tc.tick
		s.Hits = nil
		a := buildLichPose(e, s)
		s.Hits = []protocol.HitEffect{hit}
		b := buildLichPose(e, s)
		if tc.recoils {
			if b.gesture.bank-a.gesture.bank < .02 {
				t.Fatal("no directional confirmed hit recoil", tc, a.gesture, b.gesture)
			}
		} else if b.gesture != a.gesture {
			t.Fatal("future/expired hit caused recoil", tc)
		}
		if b.root.M12 != a.root.M12 || b.root.M14 != a.root.M14 {
			t.Fatal("hit recoil moved boss root", tc)
		}
	}
}

// Native model review from an oblique game-facing angle. The actual
// locomotion is server-owned (separate real encounter tape); this sheet
// isolates physical banking, grasp release/pull and thread hold in both
// visual backends so we can inspect grips and moving cloth directly.
func TestLichMovementPoseReview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL and export folder")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	const w, h = 1440, 820
	rl.InitWindow(w, h, "DungeonForge / Living Lich")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	r := New()
	defer r.Close()
	r.InstallMap(0, dungeon.Standard())
	camera := rl.Camera3D{Position: v3(2.2, 5.1, 10), Target: v3(0, 1.52, 0), Up: v3(0, 1, 0), Fovy: 5.0, Projection: rl.CameraOrthographic}
	labels := [3][3]string{{"СМЕЩЕНИЕ ВЛЕВО", "ПОКОЙ", "ОТХОД"}, {"ПРИЗЫВ", "КОНТАКТ", "ПРИТЯГИВАНИЕ"}, {"СОЗДАНИЕ НИТИ", "ДВИЖЕНИЕ С НИТЬЮ", "ЗАВЕРШЕНИЕ"}}
	const start = 100
	for mode := 0; mode < 2; mode++ {
		r.camera = camera
		for sheet := 0; sheet < 3; sheet++ {
			s := protocol.Snapshot{Tick: 120}
			if r.stylized != nil {
				r.stylized.Update(s, r.camera, r.camera.Target, 0)
				r.stylized.setInt("shadowsEnabled", 0)
			}
			rl.BeginDrawing()
			rl.ClearBackground(rgb(0x26303c))
			rl.DrawRectangleGradientV(0, 0, w, h, rgb(0x343e4a), rgb(0x1c2431))
			rl.BeginMode3D(r.camera)
			for j := 0; j < 3; j++ {
				pos := protocol.Vec2{X: float32(j-1) * 2.85}
				id := protocol.EntityID(j + 1)
				e := protocol.EnemyState{ID: id, Kind: protocol.Lich, Position: pos, Aim: pos.Add(protocol.Vec2{Y: 1})}
				k := protocol.LichState{ID: id, Phase: 2, PhaseStart: 70, Action: protocol.LichGlide, Start: start, End: start + config.LichGlideDuration(2), Direction: protocol.Vec2{Y: 1}, TargetID: 99}
				s.SwarmTick = 111
				s.Players = []protocol.PlayerState{{ID: 99, Position: pos.Add(protocol.Vec2{X: .8, Y: 3})}}
				switch sheet {
				case 0:
					e.Velocity = []protocol.Vec2{{X: -4.6}, {}, {Y: -4.6}}[j]
				case 1:
					k.Action = protocol.LichGrasp
					launch := uint64(start) + config.LichGraspWindupTicks(2)
					k.End = launch + config.LichGraspTravel
					k.Hand = &protocol.LichHandState{Start: start, Release: launch, Finish: k.End, End: k.End + config.LichGraspFade}
					s.SwarmTick = []float64{float64(start) + 18, float64(launch), float64(k.End) - 1}[j]
				case 2:
					k.Action = protocol.LichThread
					launch := uint64(start) + config.LichThreadWindupTicks(2)
					k.End = launch + config.LichThreadTravel
					k.Thread = &protocol.LichThreadState{Anchor: 77, Position: pos.Add(protocol.Vec2{X: -3, Y: 7}), Start: start, Active: launch, End: k.End}
					s.SwarmTick = []float64{float64(start) + 16, float64(launch) + 22, float64(k.End) - 2}[j]
					e.Velocity = []protocol.Vec2{{}, {X: 4.7, Y: 1.2}, {X: 1.2, Y: -1}}[j]
				}
				s.Lich = &k
				rl.DrawCylinder(worldPosition(pos, -.044), .83, .83, .07, 32, rgb(0x18212a))
				drawLich(r.geometry, e, s, r.stylized)
			}
			rl.EndMode3D()
			drawText("DUNGEONFORGE / ЖИВОЙ ЛИЧ", 38, 26, 29, rgb(0xc3e6e3))
			for j, label := range labels[sheet] {
				x := int32(95 + j*455)
				rl.DrawRectangle(x, 728, 42, 4, rgb(0xa286ce))
				drawText(label, x, 748, 21, rgb(0xcdd8dc))
			}
			rl.DrawRenderBatchActive()
			im := captureFramebuffer()
			name := filepath.Join(dir, fmt.Sprintf("lich-living-%s-%d.png", r.Mode(), sheet))
			ok := rl.ExportImage(*im, name)
			rl.UnloadImage(im)
			rl.EndDrawing()
			if !ok {
				t.Fatal(name)
			}
		}
		r.ToggleMode("")
	}
}

func TestLichPrisonLockGestureAndSingleGate(t *testing.T) {
	e := protocol.EnemyState{ID: 1, Kind: protocol.Lich, Position: protocol.Vec2{X: 3, Y: 7}, Aim: protocol.Vec2{X: 3, Y: 8}}
	const start = 100
	for _, phase := range []int{2, 3} {
		end := uint64(start) + config.LichTempo(phase, config.LichPrisonTicks)
		k := protocol.LichState{ID: 1, Phase: phase, PhaseStart: 70, Action: protocol.LichPrisonCast, Start: start, End: end, PrisonLock: end - config.LichPrisonLockAhead, Direction: protocol.Vec2{Y: 1}, TargetID: 2}
		s := protocol.Snapshot{Tick: end + 1, Lich: &k, Players: []protocol.PlayerState{{ID: 2, Position: protocol.Vec2{X: 7, Y: 9}}}}
		pose := func(tick float64) lichRigPose { s.SwarmTick = tick; return buildLichPose(e, s) }
		for _, fps := range []float64{30, 60, 120, 144} {
			for tick := float64(start); tick < float64(end); tick += protocol.TickRate / fps {
				a, b := pose(tick), pose(tick+.001)
				if rl.Vector3Distance(a.wrist[0], b.wrist[0]) > .004 || rl.Vector3Distance(a.wrist[1], b.wrist[1]) > .004 || abs32(a.gesture.headYaw-b.gesture.headYaw) > .003 {
					t.Fatal("prison tracking/lock made a sudden pose jump", phase, fps, tick)
				}
			}
		}
		atLock, closed := pose(float64(k.PrisonLock)), pose(float64(end))
		if atLock.wrist[1].Y-closed.wrist[1].Y < .12 || rl.Vector3Distance(atLock.wrist[1], closed.wrist[1]) < .28 {
			t.Fatal("prison didn't visibly close after lock", phase, atLock.wrist[1], closed.wrist[1])
		}
		k.Action, k.LastAction, k.Contact, k.Start, k.End = protocol.LichRecover, protocol.LichPrisonCast, end, end, end+24
		after := pose(float64(end))
		if rl.Vector3Distance(closed.wrist[0], after.wrist[0]) > .0001 || rl.Vector3Distance(closed.wrist[1], after.wrist[1]) > .0001 || abs32(closed.gesture.headYaw-after.gesture.headYaw) > .0001 {
			t.Fatal("prison recovery changed pose at impact", phase)
		}
	}
	center := protocol.Vec2{X: 4, Y: 7}
	gate := protocol.EnemyState{ID: 9, Kind: protocol.LichPrison, SwarmPoint: center, Position: center.Add(protocol.Vec2{X: config.LichPrisonSocket}), PhaseTick: 120}
	for _, tc := range []struct {
		tick float64
		want int
	}{{119.9, 0}, {120, 10}, {123, 10}, {126, 10}, {135, 10}} {
		count, solid, runes, ribs := 0, 0, 0, 0
		drawLichPrison(gate, tc.tick, false, func(part int, m rl.Matrix, _, _ float32, tint color.RGBA) {
			count++
			at := protocol.Vec2{X: m.M12, Y: m.M14}
			switch part {
			case lichPrisonRib:
				solid++
				if at != gate.Position {
					t.Fatal("attackable gate moved", at, gate.Position)
				}
			case lichPrisonRune:
				runes++
				if at != gate.Position {
					t.Fatal("matrix of the real lock differs", at)
				}
			case lichPrisonCageRib:
				ribs++
				if abs32(at.Distance(center)-config.LichPrisonSocket) > .0001 || tint.A < 220 {
					t.Fatal("phantom or moved rib", at, tint)
				}
			}
		})
		if count != tc.want || tc.want > 0 && (solid != 1 || runes != 1 || ribs != 8) {
			t.Fatal("multiple real gate meshes or invisible pre-impact prison", tc, count, solid, runes, ribs)
		}
	}
}
