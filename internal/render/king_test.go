package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"encoding/json"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestKingFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Morgrave")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for pass, size := range [][2]int{{1280, 720}, {800, 540}, {1280, 720}} {
		waveRun := pass == 2
		rl.SetWindowSize(size[0], size[1])
		SetLanguage("ru")
		if size[0] == 800 {
			SetLanguage("en")
		}
		r := New()
		tex := r.stylized.materials[materialRoyal]
		if m := tex.GetMap(rl.MapDiffuse).Texture; m.Width != 512 || m.Height != 256 {
			t.Fatal("missing king/patina.png", r.stylized.root)
		}
		g, err := dungeon.GenerateMaze(15)
		if err != nil {
			t.Fatal(err)
		}
		w, err := simulation.NewWorldWithLayout(15, g.Layout)
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range []protocol.ClassID{protocol.Ranger, protocol.Guardian, protocol.Cleric} {
			if err = w.AddPlayer(protocol.EntityID(i+1), string(c), c); err != nil {
				t.Fatal(err)
			}
		}
		d := w.Dungeon
		m, err := d.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r.InstallMap(1, m)
		r.Run.Mode = "maze"
		r.Run.Seed = 15
		var room *dungeon.Room
		for _, v := range d.Rooms {
			if v.Role == dungeon.RoleFinal {
				room = v
			}
		}
		edge := d.Neighbors(room.ID)[0]
		d.Room(edge.To).Visited = true
		gate := d.Opening(edge)
		p := w.Players[1]
		p.RoomID = ""
		p.Position = gate.Position.Sub(gate.Inward.Mul(2.6))
		var reel []kingShot
		viewer := protocol.EntityID(1)
		angle := float32(0)
		frame := func(stage string) {
			s := w.Snapshot()
			s.RunID = 1
			if strings.HasPrefix(stage, "III-") || stage == "victory" || strings.HasPrefix(stage, "death-t") {
				reel = append(reel, kingShot{s.Tick, stage})
			}
			if stage == "ritual-effects" {
				pos, _ := activeAltar(s)
				s.Areas = []protocol.Area{{Owner: 1, Skill: protocol.Rain, Center: pos, CastTick: s.Tick - 75, VolleyCount: 8, Until: float32(s.Tick+45) / 30, Radius: 3.5, StrongFinal: true}}
				for i, h := range s.Players {
					if h.ID == 2 {
						s.Players[i].AvatarStart = s.Tick - 25
						s.Players[i].AvatarUntil = float32(s.Tick+65) / 30
					}
				}
			}
			if strings.HasPrefix(stage, "turn-") {
				a := float32(s.Tick-16) * .14
				s.King.Direction = protocol.Vec2{X: kingSin(a), Y: kingCos(a)}
				for i, e := range s.Enemies {
					if e.ID == s.King.ID {
						s.Enemies[i].Velocity = s.King.Direction.Mul(config.KingSpeed)
					}
				}
			}
			for range 2 {
				r.UpdateCamera(s, viewer, 1)
				if angle != 0 {
					offset := rl.Vector3Subtract(r.camera.Position, r.camera.Target)
					r.camera.Position = rl.Vector3Add(r.camera.Target, rl.Vector3Transform(offset, rl.MatrixRotateY(angle)))
				}
				if strings.HasPrefix(stage, "wall") {
					v := s.King.Wave
					q := worldPosition(v.Origin.Add(v.Direction.Mul(v.Distance)), 0)
					r.camera.Position = rl.Vector3Add(q, v3(-v.Direction.X*10, 13, -v.Direction.Y*10))
					r.camera.Target = q
				}
				if pos, ok := activeAltar(s); ok {
					body, clock := altarRects(pos, r.camera)
					clock = ritualClock(s, r.camera, body, clock)
					if !altarVisible(body, clock) {
						t.Errorf("%v %v %v viewer %d body %v time %v panel %v", size, r.Mode(), stage, viewer, body, clock, abilityPanel())
					}
					for _, h := range s.Players {
						pt := rl.GetWorldToScreen(worldPosition(h.Position, 1), r.camera)
						if rl.CheckCollisionPointRec(pt, abilityPanel()) {
							t.Errorf("%v %s viewer %d hero %d behind bar %v", size, stage, viewer, h.ID, pt)
						}
					}
				}
				r.Draw(s, viewer, room.Bounds.Center(), nil, func() {
					if dir == "" {
						return
					}
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					path := filepath.Join(dir, fmt.Sprintf("king-%d-%s-%s.png", size[0], stage, r.Mode()))
					if im.Width != int32(size[0]) || im.Height != int32(size[1]) || !rl.ExportImage(*im, path) {
						t.Error(path, im.Width, im.Height)
					}
				}, "")
				r.ToggleMode("")
			}
		}
		frame("before")
		p.Position = room.Bounds.Center().Sub(gate.Inward.Mul(2))
		step := func(n int) {
			for range n {
				w.Step(config.FixedDelta)
			}
		}
		step(1)
		b := w.Enemies[w.Snapshot().King.ID]
		step(14)
		frame("intro")
		if waveRun {
			for i := 0; i < 10; i++ {
				step(3)
				frame(fmt.Sprintf("turn-%03d", w.Tick))
			}
			step(21)
		} else {
			step(51)
		}
		frame("sweep")
		w.Players[2].Upgrades[protocol.Upgrade{Ability: protocol.Dash, Rarity: "Rare"}] = true
		if err := w.ApplyAction(2, protocol.Action{Kind: protocol.ActionDash, Sequence: 1}); err != nil {
			t.Fatal(err)
		}
		frame("party")
		contact := func() {
			k := w.Snapshot().King
			for _, d := range []int{-3, 0, 3} {
				step(int(k.End) + d - int(w.Tick))
				frame(fmt.Sprintf("%s-t%03d", k.Action, w.Tick))
			}
		}
		contact()
		step(154 - int(w.Tick))
		frame("wave")
		if waveRun {
			contact()
			for w.Snapshot().King.Wave != nil {
				v := w.Snapshot().King.Wave
				if w.Tick%5 == 0 {
					frame(fmt.Sprintf("wall-t%d", w.Tick))
				}
				if v.Length-v.Distance <= config.KingWaveSpeed*config.FixedDelta {
					frame("wall")
				}
				step(1)
			}
			r.Close()
			continue
		}
		b.HP = b.MaxHP * .6
		step(63)
		if w.Tick != 217 || w.Snapshot().King.Action != protocol.Ritual {
			t.Fatal("seed 15 ritual drift")
		}
		for _, fps := range []int{30, 60} {
			s := w.Snapshot()
			r.altarShift = point3{}
			for range fps / 2 {
				r.UpdateCamera(s, 1, 1/float32(fps))
			}
			pos, _ := activeAltar(s)
			if !altarVisible(altarRects(pos, r.camera)) {
				t.Errorf("ritual still obscured at %d fps", fps)
			}
		}
		frame("ritual")
		frame("ritual-effects")
		for viewer = 2; viewer <= 3; viewer++ {
			frame(fmt.Sprintf("ritual-p%d", viewer))
		}
		viewer = 1
		original := p.Position
		for i, dir := range []protocol.Vec2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
			p.Position = w.Snapshot().King.Spawns[0].Add(dir.Mul(2.6))
			frame(fmt.Sprintf("ritual-side%d", i))
		}
		p.Position = original
		if size[0] == 800 {
			for _, e := range w.Enemies {
				if e.Kind == protocol.SummonAltar {
					e.Dead = true
					e.HP = 0
				}
			}
			step(1)
			frame("broken")
		} else {
			step(int(w.Snapshot().King.End-w.Tick) + 6)
			frame("rising")
			step(12)
			frame("summoned")
			angle = 1.57
			frame("side")
			angle = 3.14
			frame("reverse")
			angle = 0
		}
		b.HP = b.MaxHP * .3
		for i := 0; i < 200 && w.Snapshot().King.Action != protocol.Exposed; i++ {
			step(1)
			k := w.Snapshot().King
			if size[0] == 1280 && (w.Tick%2 == 0 || w.Tick == k.Start || w.Tick+3 == k.End || w.Tick == k.Start+3) {
				frame(fmt.Sprintf("III-%03d-%s", w.Tick, k.Action))
			}
		}
		if w.Snapshot().King.Action != protocol.Exposed {
			t.Fatal("no stagger")
		}
		for i := 0; i < 6; i++ {
			step(4)
			if size[0] == 1280 {
				frame(fmt.Sprintf("III-%03d-exposed", w.Tick))
			}
		}
		frame("exposed")
		for i := 0; i < 50; i += 5 {
			step(5)
			if size[0] == 1280 {
				frame(fmt.Sprintf("III-%03d-exposed", w.Tick))
			}
		}
		b.Dead = true
		b.HP = 0
		step(1)
		if !w.Victory {
			t.Fatal("no victory")
		}
		frame("victory")
		for _, n := range []int{9, 9, 12, 16} {
			step(n)
			frame(fmt.Sprintf("death-t%03d", w.Tick))
		}
		if dir != "" && size[0] == 1280 {
			writeKingReplay(t, dir, "phase-III", reel)
		}
		r.Close()
	}
}

type kingShot struct {
	Tick uint64
	Name string
}

func writeKingReplay(t *testing.T, dir, name string, reel []kingShot) {
	t.Helper()
	data, err := json.Marshal(reel)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, name+".html"), []byte(fmt.Sprintf(kingReplay, data)), 0644); err != nil {
		t.Fatal(err)
	}
}

const kingReplay = `<!doctype html><meta charset="utf-8"><title>Моргрейв · Рыцарь смерти</title>
<style>body{background:#10141c;color:wheat;font:18px system-ui;text-align:center}img{display:block;width:min(100%%,1280px);margin:1em auto}button,select{font:inherit}input{width:45vw}</style>
<img id="view" alt="Моргрейв"><button id="pause">Пауза</button>
<select id="mode"><option>3d</option><option>voxel</option></select>
<select id="speed"><option value="1">1×</option><option value=".25">¼×</option></select>
<input type="range" min="0" value="0" id="seek"><span id="label"></span>
<script>
const frames=%s, el=id=>document.getElementById(id)
let tick=frames[0].Tick, last=performance.now(), running=true
el('seek').max=frames.length-1
el('pause').onclick=()=>{running=!running;el('pause').textContent=running?'Пауза':'Пуск'}
el('seek').oninput=()=>{tick=frames[el('seek').value].Tick;if(running)el('pause').click()}
function play(now){
 if(running)tick+=Math.min(100,now-last)*.03*Number(el('speed').value)
 last=now
 if(tick>frames.at(-1).Tick+15)tick=frames[0].Tick
 const i=frames.findLastIndex(f=>f.Tick<=tick), f=frames[i]
 el('seek').value=i;el('label').textContent=' Тик '+f.Tick
 const path='king-1280-'+f.Name+'-'+el('mode').value+'.png'
 if(el('view').getAttribute('src')!==path)el('view').src=path
 requestAnimationFrame(play)
}
requestAnimationFrame(play)
</script>`

// Compare the three armour states in the same stance without HUD labels.
// Each column is drawn from one camera, with the same world-space light.
func TestKingArmour(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1100, 480, "Morgrave armour")
	defer rl.CloseWindow()
	r := New()
	defer r.Close()
	r.InstallMap(0, dungeon.Standard())
	r.camera = rl.Camera3D{Position: v3(0, 4.35, 11), Target: v3(0, 2.05, 0), Up: v3(0, 1, 0), Fovy: 34}
	for range 2 {
		for i, dir := range []protocol.Vec2{{Y: 1}, {X: 1}, {Y: -1}} {
			clear(r.geometry.poses)
			s := protocol.Snapshot{Tick: 120}
			if r.stylized != nil {
				r.stylized.Update(s, r.camera, r.camera.Target, 0)
				r.stylized.setInt("shadowsEnabled", 0)
			}
			rl.BeginDrawing()
			rl.ClearBackground(rgb(0x161a28))
			rl.BeginMode3D(r.camera)
			for phase := 1; phase <= 3; phase++ {
				e := protocol.EnemyState{ID: protocol.EntityID(phase), Kind: protocol.Morgrave, Position: protocol.Vec2{X: float32(phase-2) * 3.65}}
				s.King = &protocol.KingState{ID: e.ID, Direction: dir, Action: protocol.Approach, Start: 110, End: 134, Phase: phase}
				drawKing(r.geometry, e, s, r.stylized)
			}
			rl.EndMode3D()
			if dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				rl.DrawRenderBatchActive()
				img := captureFramebuffer()
				path := filepath.Join(dir, fmt.Sprintf("armour-%d-%s.png", i, r.Mode()))
				ok := rl.ExportImage(*img, path)
				rl.UnloadImage(img)
				if !ok {
					t.Fatal(path)
				}
			}
			rl.EndDrawing()
		}
		r.ToggleMode("")
	}
}
