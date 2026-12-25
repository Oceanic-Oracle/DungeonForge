package render

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
)

// Optional actual-frame benchmark. Same seed-independent room, hero, boss,
// camera and tick range with and without the depth pass. Measures the full
// render loop in the available driver, not a prediction of Windows FPS.
func TestShadowPassCost(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_BENCH") != "1" {
		t.Skip("requires GPU timing opt-in")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 540, "DungeonForge shadow cost")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	rl.SetTargetFPS(0)
	for _, disabled := range []bool{false, true} {
		func() {
			r := New(Options{Renderer: "3d", DisableShadows: disabled})
			defer r.Close()
			d := dungeon.Standard()
			r.InstallMap(1, d)
			room := d.Rooms[len(d.Rooms)-1]
			center := room.Bounds.Center()
			s := p.Snapshot{RunID: 1, Tick: 100, King: &p.KingState{ID: 99, Phase: 1, Action: p.Sweep, Start: 96, End: 130, Direction: p.Vec2{Y: 1}}}
			for _, rm := range d.Rooms {
				s.Rooms = append(s.Rooms, p.RoomState{ID: rm.ID, Visited: true})
			}
			h := p.PlayerState{ID: 1, Class: p.Guardian, Position: center.Add(p.Vec2{Y: 2}), Aim: p.Vec2{Y: -1}, Resources: p.Resources{HP: 150, MaxHP: 150}}
			s.Players = []p.PlayerState{h}
			s.Enemies = []p.EnemyState{{ID: 99, Kind: p.Morgrave, Position: center, Aim: h.Position, HP: 900, MaxHP: 1000}}
			if err := r.ActorLoadError(); err != nil {
				t.Fatal(err)
			}
			if r.stylized.shadowsEnabled == disabled {
				t.Fatalf("unexpected shadow state %t", r.stylized.shadowsEnabled)
			}
			r.UpdateCamera(s, h.ID, 1)
			render := func(tick uint64) { s.Tick = tick; r.Draw(s, 1, h.Aim, nil, nil, "") }
			for i := 0; i < 8; i++ {
				render(uint64(100 + i))
			}
			barrier := func() { im := captureFramebuffer(); rl.UnloadImage(im) }
			barrier()
			var samples []float64
			start := time.Now()
			for i := 0; i < 30; i++ {
				t0 := time.Now()
				render(uint64(100 + i%30))
				samples = append(samples, float64(time.Since(t0))/float64(time.Millisecond))
			}
			barrier()
			ms := float64(time.Since(start)) / float64(time.Millisecond) / float64(len(samples))
			slices.Sort(samples)
			t.Logf("no-shadows=%v full-frame mean %.2f ms median %.2f ms p95 %.2f ms; recorded shadow draws %d; %d measured frames, 800x540", disabled, ms, samples[15], samples[28], r.stylized.shadowDraws, len(samples))
			if disabled && (r.stylized.shadowDraws != 0 || r.stylized.shadowTarget.ID != 0) {
				t.Fatal("low-GPU mode allocated or drew a shadow map")
			}
		}()
	}
}
