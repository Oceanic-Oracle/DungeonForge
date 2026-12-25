package render

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestKingRoarEffects(t *testing.T) {
	const contact = uint64(110)
	e := p.EnemyState{ID: 99, Kind: p.Morgrave, Position: p.Vec2{}, RoomID: "test"}
	room := &dungeon.Room{ID: "test", Bounds: dungeon.Rect{Min: p.Vec2{X: -12, Y: -12}, Max: p.Vec2{X: 12, Y: 12}}}
	d := &dungeon.Dungeon{Rooms: []*dungeon.Room{room}}
	c := rl.NewCamera3D(v3(4, 8, 7), v3(1, 0, 1), v3(0, 1, 0), 45, rl.CameraPerspective)
	k := p.KingState{ID: e.ID, Direction: p.Vec2{Y: 1}, Phase: 2, Action: p.Roar, Start: contact - config.KingRoarTicks, End: contact}
	s := p.Snapshot{King: &k, Tick: contact - 1}
	if _, ok := kingRoarEffectFrame(s, e, d); ok {
		t.Fatal("roar paints a pre-contact indicator")
	}
	k.Action, k.LastAction, k.Contact, k.Start, k.End = p.Recover, p.Roar, contact, contact, contact+config.KingRoarRecover
	if _, ok := kingRoarEffectFrame(s, e, d); ok {
		t.Fatal("early reported contact creates wave before the body")
	}
	s.Tick = contact
	f, ok := kingRoarEffectFrame(s, e, d)
	if !ok {
		t.Fatal("missing impact instant")
	}
	var b kingWakeFX
	b.animateRoar(f, c)
	if b.count == 0 {
		t.Fatal("no initial sound front")
	}
	s.Tick = contact + 8
	f, ok = kingRoarEffectFrame(s, e, d)
	if !ok {
		t.Fatal("no active roar")
	}
	b.animateRoar(f, c)
	var minX, minZ, maxX, maxZ float32
	var bright byte
	for i := 0; i < b.count; i++ {
		x, y, z := b.xyz[3*i], b.xyz[3*i+1], b.xyz[3*i+2]
		minX, minZ, maxX, maxZ = min(minX, x), min(minZ, z), max(maxX, x), max(maxZ, z)
		bright = max(bright, b.rgba[4*i+3])
		if y < .22 {
			t.Fatal("floor-painted roar vertex", y)
		}
	}
	if minX > -4 || minZ > -4 || maxX < 4 || maxZ < 4 || bright < 100 {
		t.Fatal("insufficient radial/visible front", minX, minZ, maxX, maxZ, bright)
	}
	buffered := s
	buffered.Tick += 9
	buffered.SwarmTick = float64(s.Tick)
	if other, _ := kingRoarEffectFrame(buffered, e, d); other != f {
		t.Fatal("roar clock mismatch", other, f)
	}
	if a := testing.AllocsPerRun(30, func() { b.animateRoar(f, c) }); a != 0 {
		t.Fatal("heap allocation per animation frame", a)
	}
	// Verify every instant of the sustained cry and the clipping when
	// the knight is close to the room wall. No direction leaks a vertex
	// outside the actual chamber or beyond the shader/mesh budget.
	room.Bounds.Max.X = 1.18
	room.Bounds.Max.Y = 2.2
	for age := 0; age < config.KingStun; age++ {
		s.Tick = contact + uint64(age)
		f, ok = kingRoarEffectFrame(s, e, d)
		if !ok {
			t.Fatal("wave ended before stun", age)
		}
		b.animateRoar(f, c)
		if b.count == 0 || b.count > kingWakeVertices || b.count%3 != 0 {
			t.Fatal("missing wave or invalid batch size", age, b.count)
		}
		for i := 0; i < b.count; i++ {
			q := p.Vec2{X: b.xyz[3*i], Y: b.xyz[3*i+2]}
			if !room.Bounds.Contains(q) || b.xyz[3*i+1] < .22 {
				t.Fatal("outside chamber or floor mark", age, q)
			}
		}
	}
	var dim byte
	for i := 0; i < b.count; i++ {
		dim = max(dim, b.rgba[i*4+3])
	}
	if dim > bright/4 {
		t.Fatal("roar did not fade into pickup", dim, bright)
	}
	s.Tick = contact + config.KingStun
	if _, ok = kingRoarEffectFrame(s, e, d); ok {
		t.Fatal("waves outlived stun")
	}
	f.age = config.KingStun
	b.animateRoar(f, c)
	if b.count != 0 {
		t.Fatal("old geometry retained")
	}
	k.Action = p.Pounce
	s.Tick = contact + 1
	if _, ok = kingRoarEffectFrame(s, e, d); ok {
		t.Fatal("scream during dash")
	}
}

// Capture the real server roar/stun and pickup cue from a live training
// encounter in both graphical modes. Only the HP threshold is advanced;
// the roar action, its stationary origin, and control are truly simulated.
func TestMorgraveRoarEffectFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(1100, 680, "Morgrave • roar")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	w := morgraveTraining(t)
	hero := w.Players[1]
	hero.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{Y: 3})
	r := New()
	defer r.Close()
	d, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, d)
	r.Run.Mode = "training"
	r.Run.Seed = 15
	forced := false
	seen := map[string]bool{}
	for i := 0; i < 600; i++ {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		k := s.King
		if k == nil {
			continue
		}
		if i > 35 && !forced {
			boss := w.Enemies[k.ID]
			boss.HP = .49 * boss.MaxHP
			forced = true
		}
		var name string
		if k.Action == p.Roar && s.Tick-k.Start == 34 {
			name = "prepare"
		}
		if k.Action == p.Recover && k.LastAction == p.Roar {
			switch s.Tick - k.Contact {
			case 0:
				name = "contact"
			case 8:
				name = "blast"
			case 28:
				name = "sustain"
			case 60:
				name = "late"
			case config.KingStun - 1:
				name = "fade"
			case config.KingStun + 1:
				name = "pickup"
			}
		}
		if name == "" || seen[name] {
			continue
		}
		for range 2 {
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			r.Draw(s, 1, hero.Position, nil, func() { captureMenuSize(t, fmt.Sprintf("roar-%s-%s", name, r.Mode()), 1100, 680) }, "")
			if (name == "prepare" || name == "pickup") && r.kingWake.count != 0 {
				t.Fatal("wave painted outside true scream", name)
			}
			if name != "prepare" && name != "pickup" && r.kingWake.count == 0 {
				t.Fatal("no wave during stun", name)
			}
			r.ToggleMode("")
		}
		seen[name] = true
		if len(seen) == 7 {
			return
		}
	}
	t.Fatal("could not capture complete sustained roar", seen)
}
