package render

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"os"
	"runtime"
	"testing"
)

func TestGargoyleCampaignArchitecture50FNative(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	restoreMotion := motion.reduced
	defer func() { motion.reduced = restoreMotion }()
	motion.reduced = false
	const width, height = 1280, 720
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(width, height, "Stony gallery prototype")
	defer rl.CloseWindow()
	r := New()
	defer r.Close()
	for i, region := range []d.Region{d.Catacombs, d.Chapel} {
		gen, err := d.GenerateMaze(15)
		if err != nil {
			t.Fatal(err)
		}
		w, err := simulation.NewWorldWithLayout(15, gen.Layout)
		if err != nil {
			t.Fatal(err)
		}
		if err = w.AddPlayer(1, "Scout", p.Guardian); err != nil {
			t.Fatal(err)
		}
		var room *d.Room
		for _, candidate := range w.Dungeon.Rooms {
			if candidate.Region == region && len(w.Dungeon.CampaignGargoyleSeats(candidate)) >= 2 {
				room = candidate
				break
			}
		}
		if room == nil {
			t.Fatal("no sample gallery", region)
		}
		p0 := w.Dungeon.CampaignGargoyleSeats(room)[0]
		c := room.Bounds.Center()
		pl := w.Dungeon.CampaignGargoyleColumns(room)[0]
		// Frozen paired snapshots; empty and live scenes differ only by a real
		// simulation actor. This prototype does not modify campaign generation.
		m, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r.InstallMap(uint64(i+1), m)
		h := w.Players[1]
		h.Position = c
		room.Visited = true
		snap := w.Snapshot()
		snap.RunID = uint64(i + 1)
		for j := range snap.Players {
			snap.Players[j].Position = c
			snap.Players[j].RoomID = room.ID
		}
		stone := snap
		stone.Enemies = []p.EnemyState{{Kind: p.Gargoyle, ID: 77, RoomID: room.ID, Position: p0, Aim: p0.Add(p.Vec2{Y: 1}), State: p.GargoyleStone, HP: 88, MaxHP: 88}}
		woke := stone
		woke.Enemies = append([]p.EnemyState(nil), stone.Enemies...)
		woke.Enemies[0].State = p.GargoyleWake
		woke.Enemies[0].PhaseTick = 1
		woke.Enemies[0].ImpactTick = 33
		woke.Tick = 19
		for range 2 {
			for j, s := range []p.Snapshot{snap, stone, woke} {
				r.UpdateCamera(s, 1, 1)
				r.updateRoomLighting(s)
				render := func(closeup bool, name string) {
					r.cameraTarget = worldPosition(c, 0)
					r.camera.Target = worldPosition(c, .4)
					r.camera.Position = rl.Vector3Add(r.camera.Target, v3(8.5, 15, 12))
					r.camera.Fovy = 47
					if closeup {
						mid := pl.Position.Add(p0).Mul(.5)
						r.camera.Target = worldPosition(mid, 1)
						r.camera.Position = rl.Vector3Add(r.camera.Target, v3(-4.4, 2.4, 8.7))
						r.camera.Fovy = 37
					}
					if a := r.stylized; a != nil {
						a.Update(s, r.camera, r.cameraTarget, config.FixedDelta)
						a.RenderShadows(s, r.cameraTarget, r.geometry)
					}
					rl.BeginDrawing()
					rl.ClearBackground(rgb(0x282731))
					rl.BeginMode3D(r.camera)
					r.drawDungeon(s)
					r.drawEntities(s)
					rl.EndMode3D()
					r.drawHealthBars(s, 1)
					captureMenuSize(t, fmt.Sprintf("50f-%d-%d-%s-%s", region, j, name, r.Mode()), width, height)
					rl.EndDrawing()
				}
				render(false, "hall")
				if j == 1 {
					render(true, "detail")
				}
				if j == 2 {
					render(true, "wake")
					motion.reduced = true
					render(true, "wake-reduced")
					motion.reduced = false
				}
			}
			r.ToggleMode("")
		}
		t.Logf("region %v: seed15 room %s: %d paired columns %d geometry-only seats; real generated map with/without actor fixture", region, room.ID, len(w.Dungeon.CampaignGargoyleColumns(room)), len(w.Dungeon.CampaignGargoyleSeats(room)))
	}
}

// Ordinary shafts are drawn at height .65. At that height the new stone cap
// must physically fill the old column's projected blocking disk, except the
// sub-centimetre corner facets of its 16-sided stone circumference. Walking
// rests on the identical circular footprint on the server.
func TestCampaignGargoylePedestalProjectileSilhouette50F(t *testing.T) {
	for _, voxel := range []bool{false, true} {
		b := carveGargoyleActor(voxel)[gargCampaignBase]
		hits := 0
		for i := range 32 {
			angle := float64(i) * math.Pi / 16
			axis := radial(angle)
			side := v3(axis.Z, 0, -axis.X)
			for _, offset := range []float32{-.69, -.60, -.40, 0, .40, .60, .69} {
				origin := rl.Vector3Add(v3(2*axis.X, .65, 2*axis.Z), rl.Vector3Scale(side, offset))
				ray := rl.Ray{Position: origin, Direction: rl.Vector3Scale(axis, -1)}
				hit := false
				for j := 0; j < len(b.vertices); j += 9 {
					v := b.vertices[j : j+9]
					if rl.GetRayCollisionTriangle(ray, v3(v[0], v[1], v[2]), v3(v[3], v[4], v[5]), v3(v[6], v[7], v[8])).Hit {
						hit = true
						break
					}
				}
				if !hit {
					t.Fatalf("open air at arrow height mode=%v direction=%d offset=%.2f", voxel, i, offset)
				}
				hits++
			}
		}
		t.Logf("voxel=%v, %d old blocker center and near-grazing projectile paths intersect actual solid render mesh at y=.65", voxel, hits)
	}
}

func TestCampaignGargoyleActualRoom50FNative(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const width, height = 1280, 720
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(width, height, "Seed 1 · real gargoyle room")
	defer rl.CloseWindow()
	r := New()
	defer r.Close()
	gen, err := d.GenerateMaze(1)
	if err != nil {
		t.Fatal(err)
	}
	w, err := simulation.NewWorldWithLayout(1, gen.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Scout", p.Ranger); err != nil {
		t.Fatal(err)
	}
	room := w.Dungeon.Room("m16")
	var seat p.Vec2
	found := false
	for _, spawn := range room.PartySpawns(1) {
		if spawn.Kind == p.Gargoyle {
			seat = spawn.Position
			found = true
		}
	}
	if !found {
		t.Fatal("seed1 m16 not gargoyle", room.Spawns)
	}
	c := room.Bounds.Center()
	p0 := seat.Add(c.Sub(seat).Normalize().Mul(3.35))
	if !w.Dungeon.CanOccupy(p0, .55) || !w.Dungeon.LineClear(p0, seat) {
		t.Fatal("shooting fixture obstructed")
	}
	h := w.Players[1]
	h.Position = p0
	pub, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, pub)
	snapshots := map[string]p.Snapshot{}
	w.Step(config.FixedDelta)
	s := w.Snapshot()
	s.RunID = 1
	var id p.EntityID
	var hp float32
	for _, e := range s.Enemies {
		if e.Kind == p.Gargoyle && e.State == p.GargoyleStone {
			id = e.ID
			hp = e.HP
		}
	}
	if id == 0 {
		t.Fatal("not authentic sleeping spawn", s.Enemies)
	}
	snapshots["sleep"] = s
	if err = w.ApplyInput(1, p.Input{Sequence: 1, Aim: seat.Sub(p0).Normalize()}); err != nil {
		t.Fatal(err)
	}
	if err = w.ApplyAction(1, p.Action{Kind: p.ActionAttack, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 80; i++ {
		w.Step(config.FixedDelta)
		s = w.Snapshot()
		s.RunID = 1
		for _, e := range s.Enemies {
			if e.ID == id && e.State == p.GargoyleWake && e.HP < hp && s.Tick == e.PhaseTick+15 {
				snapshots["wake"] = s
			}
		}
		if len(snapshots) == 2 {
			break
		}
	}
	if len(snapshots) != 2 {
		t.Fatal("did not get actual arrow/awakening")
	}
	for range 2 {
		for _, name := range []string{"sleep", "wake"} {
			s := snapshots[name]
			r.UpdateCamera(s, 1, 1)
			r.updateRoomLighting(s)
			if a := r.stylized; a != nil {
				a.Update(s, r.camera, r.cameraTarget, config.FixedDelta)
				a.RenderShadows(s, r.cameraTarget, r.geometry)
			}
			rl.BeginDrawing()
			rl.ClearBackground(rgb(0x282731))
			rl.BeginMode3D(r.camera)
			r.drawDungeon(s)
			r.drawTelegraphs(s)
			r.drawViewedEntities(s, 1)
			rl.EndMode3D()
			r.drawHealthBars(s, 1)
			captureMenuSize(t, "seed1-m16-"+name+"-"+string(r.Mode()), width, height)
			rl.EndDrawing()
		}
		r.ToggleMode("")
	}
	t.Logf("seed1 m16 actual geometry and actual initial roster %v, ordinary shot and wake (ID %d)", room.PartySpawns(1), id)
}
