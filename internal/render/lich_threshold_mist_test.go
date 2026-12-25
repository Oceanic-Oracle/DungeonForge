package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	"os"
	"runtime"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func lichGateFixture47c(t *testing.T, d *dungeon.Dungeon) (*dungeon.Room, *dungeon.Room, *dungeon.Door, dungeon.Transition) {
	t.Helper()
	for _, r := range d.Rooms {
		if dungeon.BossArenaTheme(r) == p.Lich {
			n := d.Neighbors(r.ID)
			if len(n) != 1 {
				t.Fatal("not a single Lich entrance", r.ID, n)
			}
			return r, d.Room(n[0].To), d.Doors[n[0].Exit], n[0]
		}
	}
	t.Fatal("no Lich gateway")
	return nil, nil, nil, dungeon.Transition{}
}

func TestLichThresholdMistVisibility47c(t *testing.T) {
	layouts := []dungeon.Layout{dungeon.TrainingLayout(15)}
	for _, seed := range []int64{15, 22, 32, 49} {
		m, err := dungeon.GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		layouts = append(layouts, m.Layout)
	}
	for _, layout := range layouts {
		server, err := layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		d, err := server.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		arena, approach, gate, _ := lichGateFixture47c(t, d)
		viewer := gate.Position.Sub(gate.Inward.Mul(2))
		s := p.Snapshot{Tick: 120, Rooms: []p.RoomState{{ID: arena.ID, State: dungeon.RoomIdle}}, Doors: []p.DoorState{{ID: gate.ID, Position: gate.Position, Width: gate.Width, Closed: true}}}
		get := func() []lichThresholdMist { return lichThresholdMists(d, explored(d), s, viewer) }
		if len(get()) != 0 {
			t.Fatal("undisclosed corridor leaked haze")
		}
		approach.Visited = true
		mists := get()
		if len(mists) != 1 {
			t.Fatal("visible themed threshold missing haze", arena.ID, mists)
		}
		m := mists[0]
		if s.Lich != nil || s.Rooms[0].Boss != "" {
			t.Fatal("visual atmosphere invented an encounter")
		}
		cam := rl.Camera3D{Position: worldPosition(viewer, 13), Target: worldPosition(gate.Position, 0), Up: v3(0, 1, 0), Fovy: 43}
		for _, pull := range []float32{0, .3, .8} {
			m.pull, m.opacity = pull, 1-pull
			g := newLichSpellMesh(&kingWakeFX{}, cam, nil, "", gate.Position, false)
			g.lichThresholdCloud(m, 4.1)
			if g.mesh.count == 0 || g.mesh.count > kingWakeVertices {
				t.Fatal("improper geometry budget", g.mesh.count)
			}
			for j := 0; j < g.mesh.count; j++ {
				at := p.Vec2{X: g.mesh.xyz[j*3], Y: g.mesh.xyz[j*3+2]}
				xz := at.Sub(gate.Position)
				if !m.corridor.Contains(at) || xz.Dot(gate.Inward) > .001 || -xz.Dot(gate.Inward) > 3.001 || abs32(xz.Dot(gate.Inward.Perp())) > gate.Width*.5 {
					t.Fatal("smoke crossed solid threshold/wall", at, gate, m)
				}
			}
		}
		// Long campaigns do not accelerate the wave phase when the
		// gathering clock changes. Compare true 144Hz subframe motion.
		m.pull, m.opacity = .4, .6
		a := lichThresholdCurrent(m, 3, 20000, .5)
		m.pull += .009
		m.opacity = 1 - m.pull
		b := lichThresholdCurrent(m, 3, 20000+1./144, .5)
		if abs32(a.opacity-b.opacity) > .03 || rl.Vector3Distance(a.center, b.center) > .08 {
			t.Fatal("long-session haze flickered/jumped", a, b)
		}
		s.Doors[0].Closed = false
		if len(get()) != 1 {
			t.Fatal("mist snapped off merely because gate opened")
		}
		s.Doors = nil
		if len(get()) != 0 {
			t.Fatal("effect drawn without actual gate")
		}
		s.Doors = []p.DoorState{{ID: gate.ID, Position: gate.Position, Width: gate.Width}}
		viewer = gate.Position.Add(p.Vec2{X: 500})
		if len(get()) != 0 {
			t.Fatal("distant hidden threshold drawn")
		}
		viewer = gate.Position
		s.Rooms[0].State = dungeon.RoomActive
		if len(get()) != 0 {
			t.Fatal("active stale mist without intro")
		}
		k := p.LichState{ID: 5, Action: p.LichIntro, IntroStart: 120, IntroEnd: 120 + config.LichIntroTicks}
		s.Lich = &k
		s.Enemies = []p.EnemyState{{Kind: p.Lich, ID: 5, RoomID: arena.ID}}
		arena.Visited = true
		s.SwarmTick = 144
		mists = get()
		if len(mists) != 1 || mists[0].pull <= 0 || mists[0].opacity >= 1 {
			t.Fatal("not withdrawing at real intro", mists)
		}
		// Fresh render/reconnect yields identical position, opacity, time.
		if other := get(); len(other) != 1 || mists[0] != other[0] {
			t.Fatal("not deterministic on reconnect")
		}
		s.SwarmTick = 168
		if len(get()) != 0 {
			t.Fatal("corridor fog remained at gathered sphere")
		}
		s.SwarmTick = 120
		s.Enemies[0].Dead = true
		if len(get()) != 0 {
			t.Fatal("fog leaked after death")
		}
		s.Lich = nil
		s.Rooms[0].State = dungeon.RoomCleared
		if len(get()) != 0 {
			t.Fatal("fog replayed after victory")
		}
	}
}

func TestLichThresholdActual47c(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" || os.Getenv("DUNGEONFORGE_LICH_THRESHOLD") != "1" {
		t.Skip("requires GPU preview flag")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	const width, height = 1280, 720
	rl.InitWindow(width, height, "DungeonForge / crypt threshold smoke")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	var w *simulation.World
	var arena, approach *dungeon.Room
	var gate *dungeon.Door
	var edge dungeon.Transition
	for _, seed := range []int64{15, 22, 32, 49, 71, 91} {
		g, err := dungeon.GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		w, err = simulation.NewWorldWithLayout(seed, g.Layout)
		if err != nil {
			t.Fatal(err)
		}
		arena, approach, gate, edge = lichGateFixture47c(t, w.Dungeon)
		c := w.Dungeon.Corridors[edge.Corridor]
		if (gate.Inward.X < 0 || gate.Inward.Y < 0) && c.Contains(gate.Position.Sub(gate.Inward.Mul(3.2))) {
			break
		}
	}
	if err := w.AddPlayer(1, "Ariadne", p.Guardian); err != nil {
		t.Fatal(err)
	}
	// Prior room is legitimately discovered, but its combat is not yet
	// cleared. Snapshot preserves the actual campaign-sealed entrance;
	// this fixture places the review camera in the real corridor.
	approach.Visited = true
	approach.State = dungeon.RoomActive
	w.Dungeon.SetCampaignBossLocks()
	h := w.Players[1]
	h.Position = gate.Position.Sub(gate.Inward.Mul(3.0))
	h.RoomID = ""
	if !gate.Blocked() || !w.Dungeon.CanOccupy(h.Position, config.PlayerRadius) || arena.Visited {
		t.Fatal("fixture did not use real closed threshold", gate, h.Position)
	}
	r := New()
	defer r.Close()
	d, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, d)
	r.Run.Seed = w.Seed()
	capture := func(name string) {
		s := w.Snapshot()
		s.RunID = 1
		s.SwarmTick = float64(s.Tick)
		for range 2 {
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			r.Draw(s, 1, h.Position, nil, func() { captureMenuSize(t, fmt.Sprintf("lich-threshold-%s-%s", name, r.Mode()), width, height) }, "")
			r.ToggleMode("")
		}
	}
	if w.Snapshot().Lich != nil || !gate.Blocked() {
		t.Fatal("boss materialized or gate opened before entrance")
	}
	capture("closed")
	approach.State = dungeon.RoomCleared
	w.Dungeon.SetCampaignBossLocks()
	if gate.Blocked() {
		t.Fatal("real gateway didn't open after clear")
	}
	// Render the opened state after allowing the normal gate motion to
	// settle; use the actual Open/Closed bit rather than a synthetic leaf.
	for i := 0; i < 60; i++ {
		r.updateGates(w.Snapshot().Doors, 1./60)
	}
	capture("open")
	// Walk the hero through the actual unlocked gate. Materialization
	// starts only after the authoritative room activation.
	var seq uint32
	for w.Snapshot().Lich == nil && seq < 130 {
		seq++
		if err = w.ApplyInput(1, p.Input{Sequence: seq, Move: gate.Inward, Aim: gate.Inward}); err != nil {
			t.Fatal(err)
		}
		w.Step(config.FixedDelta)
	}
	s := w.Snapshot()
	if s.Lich == nil || s.Lich.Action != p.LichIntro {
		t.Fatal("walking entrance never activated", h.Position, arena.ID, seq)
	}
	start := s.Lich.IntroStart
	seq++
	if err = w.ApplyInput(1, p.Input{Sequence: seq, Aim: gate.Inward}); err != nil {
		t.Fatal(err)
	}
	for _, offset := range []uint64{0, 24, 64, 96} {
		for w.Tick < start+offset {
			w.Step(config.FixedDelta)
		}
		capture(fmt.Sprintf("intro-%03d", offset))
	}
}
