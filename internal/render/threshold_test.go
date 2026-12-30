package render

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func TestApproach(t *testing.T) {
	for _, n := range []protocol.Vec2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
		g := dungeon.Door{Position: protocol.Vec2{X: -20, Y: -30}, Inward: n, Width: 4}
		for _, length := range []float32{2, 4, 6, 10} {
			center := g.Position.Sub(n.Mul(length / 2))
			half := protocol.Vec2{X: 2, Y: 2}
			if n.X != 0 {
				half.X = length / 2
			} else {
				half.Y = length / 2
			}
			c := dungeon.Rect{Min: center.Sub(half), Max: center.Add(half)}
			mouth := g.Position.Sub(n.Mul(length))
			center = mouth.Sub(n.Mul(7))
			half = protocol.Vec2{X: 7, Y: 7}
			neighbor := dungeon.Rect{Min: center.Sub(half), Max: center.Add(half)}
			gain := func(p protocol.Vec2) float32 { return approach(g, c, neighbor, p) }
			if gain(g.Position) != .25 || gain(mouth.Sub(n.Mul(3))) < .12 {
				t.Fatal("unexpected near or far gain", g, length)
			}
			if gain(mouth.Sub(n).Add(n.Perp().Mul(4))) == 0 || gain(c.Center().Add(n.Perp().Mul(3))) != 0 {
				t.Fatal("wrong side of corridor wall", g, length)
			}
			prev := gain(g.Position)
			for d := float32(.125); d <= length+13; d += .125 {
				now := gain(g.Position.Sub(n.Mul(d)))
				if now > prev+.00001 || prev-now > .01 || (d >= max(12, length+6) && now != 0) {
					t.Fatal("unexpected attenuation", g, length, d, prev, now)
				}
				prev = now
			}
		}
	}
	var muted ratChorus
	muted[0].update(1, .5)
	muted.close()
	right := protocol.Vec2{X: 1}
	if muted[0].playing || ratPan(right, right) >= .5 || ratPan(right, right.Mul(-1)) <= .5 {
		t.Fatal("muted or reversed")
	}
}

func TestHordeAttack(t *testing.T) {
	if hordePeakGain > .25 || hordeAttack(1)*hordePeakGain > .06 {
		t.Fatal("loud threshold or abrupt onset after a stalled frame")
	}
	for _, fps := range []int{30, 60, 144} {
		var gain float32
		for range fps / 2 {
			gain += (hordePeakGain - gain) * hordeAttack(1/float32(fps))
		}
		if gain < .82*hordePeakGain || gain > .85*hordePeakGain {
			t.Fatalf("unexpected gain after half a second at %d FPS: %.3f", fps, gain)
		}
	}
}

func TestHordeLoops(t *testing.T) {
	bank := readRoomSamples()
	var combinedPeak float32
	for lane := range 3 {
		pcm := hordeLoop(bank, lane)
		if len(pcm) < 10*sampleRate || len(pcm)%blockSize != 0 {
			t.Fatalf("lane %d cannot stream a full loop: %d samples", lane, len(pcm))
		}
		var peak, energy, high float32
		prev := pcm[len(pcm)-1]
		for _, x := range pcm {
			peak = max(peak, abs32(x))
			energy += x * x
			high += (x - prev) * (x - prev)
			prev = x
		}
		rms := math.Sqrt(float64(energy) / float64(len(pcm)))
		t.Logf("lane %d: peak %.3f, RMS %.4f, difference energy %.4f, seam %.4f", lane, peak, rms, high/energy, abs32(pcm[0]-prev))
		if !(rms > .004 && rms < .06) || high > .12*energy || abs32(pcm[0]-prev) > .025 {
			t.Fatalf("lane %d: unexpected level, excessive treble or abrupt seam", lane)
		}
		combinedPeak += peak
	}
	if combinedPeak >= 1 {
		t.Fatalf("loops can clip when their peaks align: %.3f", combinedPeak)
	}
}
func TestBattlePlan(t *testing.T) {
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	world, err := g.Layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	public, err := world.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	sides := map[protocol.Vec2]bool{}
	for _, room := range world.Rooms {
		h := protocol.Threshold{Room: room.ID, Bones: 2, Blood: true}
		a := planBattle(world, 15, h)
		if !reflect.DeepEqual(a, planBattle(public, 15, h)) {
			t.Fatal("public reconstruction", room.ID)
		}
		for _, e := range world.Neighbors(room.ID) {
			gate := world.Opening(e)
			sides[gate.Inward] = true
			visible := false
			for _, part := range a.parts {
				delta := part.at.Sub(gate.Position)
				if delta.Dot(gate.Inward) < 1.5 && abs32(delta.Dot(gate.Inward.Perp())) < gate.Width/2 {
					visible = true
				}
			}
			if !visible {
				t.Fatal("empty threshold", room.ID, gate)
			}
		}
		h.Blood = false
		off := planBattle(world, 15, h)
		if len(off.stains) != 0 || len(a.stains) == 0 || !reflect.DeepEqual(a.parts, off.parts) {
			t.Fatal("curse changed bones")
		}
	}
	if len(sides) != 4 {
		t.Fatal(sides)
	}
}
func TestThresholdFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Thresholds")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	r := New()
	defer r.Close()
	r.EnableAudio(100)
	t.Log("audio ready", r.rats[0].samples != nil)
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"m01", "m03", "horde", "generated-on", "generated-off", "maze-on", "maze-deal", "maze-off", "m06", "m11", "m19"} {
		g, err := dungeon.GenerateMaze(1)
		maze := len(name) > 4 && name[:4] == "maze"
		if maze || name == "m06" || name == "m11" || name == "m19" {
			g, err = dungeon.GenerateMaze(15)
		}
		if name[0] == 'g' {
			g, err = dungeon.Generate(42)
		}
		if err != nil {
			t.Fatal(err)
		}
		w, err := simulation.NewWorldWithLayout(g.Seed, g.Layout)
		if err != nil {
			t.Fatal(err)
		}
		if err = w.AddPlayer(1, "Scout", protocol.Ranger); err != nil {
			t.Fatal(err)
		}
		d := w.Dungeon
		installed, err := d.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r.InstallMap(1, installed)
		r.Run.Seed = g.Seed
		room := d.Room(protocol.RoomID(name))
		if name == "horde" {
			for _, q := range d.Rooms {
				if len(q.Waves) > 0 {
					room = q
					break
				}
			}
		}
		if name[0] == 'g' {
			if name == "generated-on" {
				w.EnableCurse(true)
			}
			count := 0
			for _, v := range d.Route() {
				if v.Combat() {
					count++
					if count == 2 {
						room = v
						break
					}
				}
			}
		}
		if maze {
			room = d.MazeCurse(g.Seed)
			if name != "maze-off" {
				w.EnableCurse(name == "maze-on")
			}
		}
		e := d.Neighbors(room.ID)[0]
		d.Room(e.To).Visited = true
		gate := d.Opening(e)
		p := w.Players[1]
		p.RoomID = ""
		p.Position = gate.Position.Sub(gate.Inward.Mul(2.6))
		var original *battleScene
		frame := func(stage string) {
			s := w.Snapshot()
			s.RunID = 1
			found := false
			for _, h := range s.Scenery {
				if h.Room == room.ID {
					found = true
					scene := planBattle(installed, g.Seed, h)
					if original == nil {
						original = &scene
					} else if !reflect.DeepEqual(*original, scene) {
						t.Fatal("moved", name, stage)
					}
				}
			}
			if !found {
				t.Fatal("missing scenery", name, stage)
			}
			for range 2 {
				r.UpdateCamera(s, 1, 1)
				r.Draw(s, 1, gate.Position, nil, func() {
					if dir == "" {
						return
					}
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					path := filepath.Join(dir, fmt.Sprintf("%s-%s-%s.png", name, stage, r.Mode()))
					if !rl.ExportImage(*im, path) {
						t.Error(path)
					}
				}, "")
				r.ToggleMode("")
			}
		}
		if name == "horde" {
			// Listen from the previous room, a metre beyond the side of the opening.
			before := p.Position
			mouth := d.Corridors[e.Corridor].Center().Mul(2).Sub(gate.Position)
			p.Position = mouth.Sub(gate.Inward.Mul(2)).Add(gate.Inward.Perp().Mul(gate.Width/2 + 1))
			if !d.Room(e.To).Bounds.Contains(p.Position) {
				t.Fatal("listener outside previous room", p.Position)
			}
			frame("nearby")
			for i, v := range r.rats[:3] {
				if v.samples != nil && !v.playing {
					t.Fatalf("horde source %d silent in previous room", i)
				}
			}
			p.Position = before
		}
		frame("before")
		for i, v := range r.rats[:3] {
			if name == "horde" && v.samples != nil && !v.playing {
				t.Fatalf("silent horde source %d", i)
			}
		}
		p.Position = gate.Position.Add(gate.Inward.Mul(2))
		w.Step(1.0 / 30)
		if room.State != dungeon.RoomActive || !room.Visited {
			t.Fatal("failed activation", name)
		}
		if maze {
			w.Projectiles[1000] = &simulation.Projectile{ID: 1000, Hostile: true, Position: p.Position, Life: 1, Damage: 1, Radius: .1}
			w.Step(1.0 / 30)
			if (w.Snapshot().Players[0].Rune.Due > 0) != (name == "maze-on") {
				t.Fatal("rune", name)
			}
		}
		frame("entry")
		for range 5 {
			w.Step(1.0 / 30)
		}
		frame("fight")
		for i, v := range r.rats[:3] {
			if v.playing {
				t.Fatalf("horde source %d still playing during combat", i)
			}
		}
		for i := 0; i < 500 && room.State == dungeon.RoomActive; i++ {
			for _, enemy := range w.Enemies {
				enemy.Dead = true
				enemy.HP = 0
			}
			w.Step(1.0 / 30)
		}
		if room.State != dungeon.RoomCleared {
			t.Fatal("failed clear", name)
		}
		if !maze {
			p.Position = gate.Position.Sub(gate.Inward.Mul(2.6))
		}
		if maze && w.Snapshot().Curse.Open != (name != "maze-off") {
			t.Fatal(name)
		}
		for range 60 {
			w.Step(1.0 / 30)
		}
		frame("clear")
		p.Position = room.Bounds.Center()
		frame("hall")
		if name == "maze-on" {
			for range 2 {
				start := time.Now()
				for range 20 {
					r.Draw(w.Snapshot(), 1, gate.Position, nil, nil, "")
				}
				t.Log(r.Mode(), time.Since(start)/20)
				r.ToggleMode("")
			}
		}
		if name == "maze-on" {
			next := d.Room("m01")
			p.Position = next.Bounds.Center()
			w.Step(1.0 / 30)
			if next.State != dungeon.RoomActive || w.Snapshot().Curse.Open {
				t.Fatal("next fight")
			}
			for i := 0; i < 500 && next.State == dungeon.RoomActive; i++ {
				for _, enemy := range w.Enemies {
					enemy.Dead = true
					enemy.HP = 0
				}
				w.Step(1.0 / 30)
			}
			if next.State != dungeon.RoomCleared {
				t.Fatal("second clear")
			}
			frame("next")
			p.Position = room.Bounds.Center()
			w.Step(1.0 / 30)
			r.InstallMap(1, installed)
			frame("return")
		}
		if r.rats[0].playing {
			t.Fatal("chorus after clear")
		}
	}
}
