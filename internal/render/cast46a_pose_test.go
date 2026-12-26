package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func Test46ACastPoseCoverageAndInterruption(t *testing.T) {
	if len(cast46Tracks) != 18 {
		t.Fatal("missing cast profiles")
	}
	for id, tr := range cast46Tracks {
		h := p.PlayerState{ID: 1, Class: tr.class}
		s := p.Snapshot{Tick: 120, SwarmTick: 120, Areas: []p.Area{{Owner: 1, Skill: id, CastTick: 120, Direction: p.Vec2{X: 1}, Until: 8}}}
		if c := playerCast46(s, h); !instantCast46(id) && id != p.ChainGrasp && id != p.ShieldBash && id != p.IronStep && c.weight != 0 {
			t.Fatal(id, "popped on entry")
		}
		if c := playerCast46(s, h); instantCast46(id) && (c.weight < .85 || c.bow && c.bowTime < .5 || rl.Vector3Distance(c.k.weapon, tr.strike.weapon) > .01) {
			t.Fatal(id, "delayed after server contact", c)
		}
		s.Tick += uint64(tr.span * .48)
		s.FrameOffset = (tr.span*.48 - float32(s.Tick-120)) / p.TickRate
		c := playerCast46(s, h)
		if c.weight < .95 || c.id != id || c.k.weapon.Y < .5 || c.k.free.Y < .5 {
			t.Fatal(id, c)
		}
		if got := rl.Vector3Distance(tr.pickup.weapon, tr.strike.weapon) + rl.Vector3Distance(tr.pickup.free, tr.strike.free); got < .23 {
			t.Fatal(id, "static cast")
		}
		s.FrameOffset += .125 / p.TickRate
		if c.t == playerCast46(s, h).t {
			t.Fatal("stepped instead of interpolating")
		}
		h.Dead = true
		if playerCast46(s, h).weight != 0 {
			t.Fatal("dead cast")
		}
		h.Dead = false
		h.AttackPending = true
		if playerCast46(s, h).weight != 0 {
			t.Fatal("overrode basic attack")
		}
		h.AttackPending = false
		h.StunnedUntil = 6
		if playerCast46(s, h).weight != 0 {
			t.Fatal("overrode stun")
		}
		h.StunnedUntil = 0
		s.Areas[0].Owner = 2
		if playerCast46(s, h).weight != 0 {
			t.Fatal("wrong owner")
		}
		s.Areas[0].Owner = 1
		s.Tick = 120 + uint64(tr.span)
		s.FrameOffset = 0
		if playerCast46(s, h).weight != 0 {
			t.Fatal("cast did not recover")
		}
		// Test mesh-to-grip alignment at arbitrary socket rotations, including
		// near-downward blows (where a naive basis often flips the blade).
		axis := rl.Vector3Normalize(tr.strike.axis)
		hand := tr.strike.weapon
		old := modelTransform(v3(2, .3, -1), v3(1, 1, 1), .87)
		m := cast46Equipment(old, hand, axis, 1)
		if rl.Vector3Distance(rl.Vector3Transform(point3{}, m), hand) > .0001 ||
			rl.Vector3Distance(rl.Vector3Transform(v3(0, 1, 0), m), rl.Vector3Add(hand, axis)) > .001 {
			t.Fatal("detached equipment", id)
		}
	}
	s := p.Snapshot{Tick: 122, Areas: []p.Area{{Owner: 1, Skill: p.QuarryBell, StrongFinal: true, CastTick: 120}, {Owner: 1, Skill: p.FletchingWind, Path: make([]p.Vec2, 3), CastTick: 120}, {Owner: 1, Skill: p.RoyalFalcon, VolleyCount: 2, CastTick: 120}}}
	if playerCast46(s, p.PlayerState{ID: 1, Class: p.Ranger}).weight != 0 {
		t.Fatal("automatic zones restarted a cast")
	}
}
func Test46AQuickAimAndGestureHistory(t *testing.T) {
	var f skillFrame
	h := p.PlayerState{ID: 1, Class: p.Ranger}
	s := p.Snapshot{Tick: 120, Areas: []p.Area{{Owner: 1, Skill: p.RoyalFalcon, CastTick: 117, Direction: p.Vec2{X: 1}, VolleyCount: 1}}}
	f.update(s)
	c := f.actorCast46(h)
	if dir := c.target(v3(0, 0, 1), -1.6, false); rl.Vector3Distance(dir, v3(kingSin(c.direction+1.6), 0, kingCos(c.direction+1.6))) > .002 {
		t.Fatal("hand didn't follow fast turn", dir)
	}
	s.Areas = []p.Area{{Owner: 1, Skill: p.RoyalFalcon, CastTick: 121, Direction: p.Vec2{X: -1}, VolleyCount: 2}}
	s.Tick = 123
	f.update(s)
	c = f.actorCast46(h)
	if c.id != p.RoyalFalcon || c.direction < 0 || c.t != 6/float32(21) {
		t.Fatal("autonomous return replaced gesture", c)
	}
	s.RunID++
	f.update(s)
	if c = f.actorCast46(h); c.id != "" {
		t.Fatal("old run replayed", c)
	}
}
func Test46APlayerCastTrainingFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 520, "46A actor casts")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	dir := os.Getenv("DUNGEONFORGE_CAST_FRAMES")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	r := New()
	defer r.Close()
	var ids []p.SkillID
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		for _, id := range config.UpgradeableSkills[class] {
			if _, ok := cast46Tracks[id]; ok {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) != len(cast46Tracks) {
		t.Fatal("missing training casts", ids)
	}
	for mode := 0; mode < 2; mode++ {
		for i, id := range ids {
			tr := cast46Tracks[id]
			w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
			if err != nil {
				t.Fatal(err)
			}
			w.EnableTraining("off")
			if err = w.AddPlayer(1, "Actor", tr.class); err != nil {
				t.Fatal(err)
			}
			epoch := w.Snapshot().Training.Epoch
			if err = w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Sequence: 1, Epoch: epoch, Command: "bind", Slot: p.SlotQ, Upgrade: p.Upgrade{Ability: id}}); err != nil {
				t.Fatal(err)
			}
			h := w.Players[1]
			h.Aim = p.Vec2{X: .64, Y: 1}.Normalize()
			strafe := h.Aim.Perp()
			at := h.Position.Add(h.Aim.Mul(5))
			w.Enemies[91] = &simulation.Enemy{ID: 91, Kind: p.SkeletonWarrior, RoomID: h.RoomID, Position: at, Aim: h.Position, HP: 900, MaxHP: 900, Radius: .42, State: "stunned", StateLeft: 5}
			w.Tick = 90
			w.Time = 3
			if err = w.ApplyAction(1, p.Action{Kind: p.ActionAbility, Sequence: 2, Epoch: epoch, Slot: p.SlotQ, HasAim: true, AimPoint: at}); err != nil {
				t.Fatal(err)
			}
			m, err := w.Dungeon.Public().Install()
			if err != nil {
				t.Fatal(err)
			}
			r.InstallMap(uint64(i+1), m)
			var witness skillFrame
			for step := 0; step <= int(tr.span); step++ {
				s := w.Snapshot()
				s.SwarmTick = float64(s.Tick)
				witness.update(s)
				c := witness.actorCast46(s.Players[0])
				active := float32(step) > .15*tr.span && float32(step) < .48*tr.span
				if active && c.weight < .95 {
					t.Fatal(id, "training snapshot lost cast", step, c, s.Areas)
				}
				r.UpdateCamera(s, 1, 1)
				r.camera.Target = worldPosition(h.Position.Add(c.offset), 1.12)
				r.camera.Position = rl.Vector3Add(r.camera.Target, v3(2.7, 1.9, 4.0))
				if id == p.IronStep {
					r.camera.Position = rl.Vector3Add(r.camera.Target, v3(4, 2.4, -2.5))
				}
				r.camera.Fovy = 37
				// Include the real mesh + shader path; witnesses at pickup, release,
				// follow-through and rest supply an inspectable frame sequence.
				if step == 0 || step == 2 || step == int(.32*tr.span) || step == int(tr.span*tr.contact) || step == int(tr.span*.70) || step == int(tr.span) {
					r.Draw(s, 1, at, nil, func() {
						if dir != "" {
							rl.DrawRenderBatchActive()
							im := captureFramebuffer()
							defer rl.UnloadImage(im)
							if !rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("%d-%s-%02d.png", mode, id, step))) {
								t.Fatal("capture failed")
							}
						}
					}, "")
					if active {
						j, ok := r.effects.castSockets[h.ID]
						if !ok || j.id != id || j.tick != c.tick || !(rl.Vector3Distance(j.palm, r.camera.Target) < 2 && rl.Vector3Distance(j.tip, r.camera.Target) < 3) {
							t.Fatal("invalid cast attachment", id, mode, step, j)
						}
					}
					if active && r.stylized != nil {
						rig := r.stylized.actorPoses[1]
						if rig == nil || rig.cast.id != id {
							t.Fatal("canonical mesh did not receive cast", id)
						}
					}
				}
				// Turn mid-cast while strafing across the line of fire.
				aim := at.Sub(h.Position).Normalize()
				if step >= int(tr.span*.25) {
					aim = strafe
				}
				if err := w.ApplyInput(h.ID, p.Input{Epoch: epoch, Sequence: uint32(step + 1), Move: strafe, Aim: aim}); err != nil {
					t.Fatal(id, err)
				}
				w.Step(config.FixedDelta)
			}
		}
		if mode == 0 {
			r.ToggleMode("")
		}
	}
}
