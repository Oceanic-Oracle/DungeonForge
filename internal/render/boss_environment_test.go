package render

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Real campaign map + actual sealed door state, then a legitimate cleared
// approach and actual server room activation. Both renderer modes show
// the same themed physical gate and distinct rim architecture; no fake
// boss metadata is added to the undiscovered room snapshot.
func TestCampaignBossArchitectureFrames47a(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" || os.Getenv("DUNGEONFORGE_BOSS_ARENA") != "1" {
		t.Skip("requires GPU preview flag")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(1280, 720, "DungeonForge Boss Chambers")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []p.EnemyKind{p.Morgrave, p.Lich} {
		w, err := simulation.NewWorldWithLayout(15, g.Layout)
		if err != nil {
			t.Fatal(err)
		}
		if err = w.AddPlayer(1, "Ariadne", p.Guardian); err != nil {
			t.Fatal(err)
		}
		var room, approach *dungeon.Room
		var gate *dungeon.Door
		for _, r := range w.Dungeon.Rooms {
			if dungeon.BossArenaTheme(r) == kind {
				room = r
				break
			}
		}
		for _, e := range w.Dungeon.Neighbors(room.ID) {
			other := w.Dungeon.Room(e.To)
			if other.Role != dungeon.RoleAltar {
				approach = other
				gate = w.Dungeon.Doors[e.Exit]
				break
			}
		}
		if gate == nil || !gate.BossSealed() {
			t.Fatal("expected actual sealed campaign boss threshold", kind)
		}
		r := New()
		d, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r.InstallMap(1, d)
		r.Run.Mode = "maze"
		r.Run.Seed = 15
		h := w.Players[1]
		save := func(name string) {
			s := w.Snapshot()
			s.RunID = 1
			for range 2 {
				r.cameraInitialized = false
				r.UpdateCamera(s, 1, 1)
				r.Draw(s, 1, h.Position, nil, func() { captureMenuSize(t, fmt.Sprintf("arena-%s-%s-%s", kind, name, r.Mode()), 1280, 720) }, "")
				r.ToggleMode("")
			}
		}
		// Stand on the real visible approach corridor before the guard is
		// cleared; the far threshold is solid and room remains unvisited.
		approach.Visited = true
		approach.State = dungeon.RoomIdle
		w.Dungeon.SetCampaignBossLocks()
		h.Position = gate.Position.Sub(gate.Inward.Mul(2.4))
		h.RoomID = w.Dungeon.FindRoom(h.Position)
		if !gate.Blocked() || room.Visited {
			t.Fatal("gate state invalid")
		}
		r.distance = 14
		save("sealed-gate")
		approach.State = dungeon.RoomCleared
		w.Dungeon.SetCampaignBossLocks()
		if kind == p.Lich {
			if !gate.KeySealed() || !gate.Blocked() {
				t.Fatal("cleared approach bypassed missing key")
			}
			// Previous isolated architecture/intro visual fixture assumes
			// an already collected key; separate actual key capture tests
			// exercise the full real drop and pickup.
			w.Dungeon.CollectCryptKey()
		}
		if gate.Blocked() {
			t.Fatal("cleared approach did not open true gate")
		}
		// Position at the actual free entry apron and let a real fixed
		// step discover/activate the room and spawn the encounter.
		h.Position = gate.Position.Add(gate.Inward.Mul(1.8))
		h.RoomID = room.ID
		w.Step(config.FixedDelta)
		if !room.Visited || room.State != dungeon.RoomActive || !gate.Blocked() {
			t.Fatal("actual arena did not activate and seal party")
		}
		// Advance movement normally toward the fighting floor, rather
		// than adding dummy actors to the visual snapshot.
		for i := 0; i < 25; i++ {
			dir := room.Bounds.Center().Sub(h.Position).Normalize()
			if err = w.ApplyInput(1, p.Input{Sequence: uint32(i + 1), Move: dir, Aim: dir}); err != nil {
				t.Fatal(err)
			}
			w.Step(config.FixedDelta)
		}
		r.distance = 20
		save("inside")
		r.Close()
	}
}
