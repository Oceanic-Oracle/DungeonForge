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

	"testing"
)

// Seeded maze miniboss entry (not the training shortcut): capture both live phases,
// simultaneous party visibility, and the post-clear animation. Discovery is
// event-driven, so changing a provisional windup does not relabel old frames.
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
	defer SetLanguage("en")
	for _, size := range [][2]int{{1280, 720}, {800, 540}} {
		rl.SetWindowSize(size[0], size[1])
		rl.PollInputEvents()
		if size[0] == 1280 {
			SetLanguage("ru")
		} else {
			SetLanguage("en")
		}
		r := New()
		tex := r.stylized.materials[materialRoyal]
		if m := tex.GetMap(rl.MapDiffuse).Texture; m.Width != 512 || m.Height != 256 {
			t.Fatal("missing king/patina.png")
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
		d, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r.InstallMap(1, d)
		r.Run.Mode, r.Run.Seed = "maze", 15
		var final *dungeon.Room
		for _, room := range w.Dungeon.Rooms {
			if room.Role == dungeon.RoleMiniboss {
				final = room
				break
			}
		}
		if final == nil {
			t.Fatal("no Morgrave side arena")
		}
		// The campaign gate only opens after clearing the preceding room.
		for _, edge := range w.Dungeon.Neighbors(final.ID) {
			approach := w.Dungeon.Room(edge.To)
			if approach.Role != dungeon.RoleAltar {
				approach.Visited, approach.State = true, dungeon.RoomCleared
				w.Dungeon.SetRoomDoors(approach, false)
				break
			}
		}
		w.Dungeon.SetCampaignBossLocks()
		if !w.Dungeon.CampaignBossReady(final) {
			t.Fatal("Morgrave arena is locked")
		}
		h := w.Players[1]
		h.Position = final.Bounds.Center().Add(protocol.Vec2{Y: 6})
		out := map[string]bool{}
		frame := func(name string, s protocol.Snapshot) {
			s.RunID = 1
			for range 2 {
				r.UpdateCamera(s, 1, 1)
				r.Draw(s, 1, h.Position, nil, func() { captureMenuSize(t, fmt.Sprintf("maze-%d-%s-%s", size[0], name, r.Mode()), size[0], size[1]) }, "")
				r.ToggleMode("")
			}
			out[name] = true
		}
		for i := 0; i < 1000; i++ {
			w.Step(config.FixedDelta)
			s := w.Snapshot()
			k := s.King
			if k == nil {
				t.Fatal("fight ended early", out)
			}
			age := s.Tick - k.Start
			switch {
			case !out["entry"] && k.Action == protocol.Approach:
				frame("entry", s)
			case !out["steel"] && (k.Action == protocol.Sweep || k.Action == protocol.KingHew) && k.End-s.Tick == 3:
				frame("steel", s)
			case !out["fracture"] && k.Fracture != nil && s.Tick >= k.Fracture.Contact+7:
				frame("fracture", s)
				w.Enemies[k.ID].HP = .49 * w.Enemies[k.ID].MaxHP
			case !out["cry"] && k.Action == protocol.Roar && k.End-s.Tick == 4:
				frame("cry", s)
			case !out["run"] && k.Action == protocol.Pounce && k.Pass == 1 && age == 2:
				frame("run", s)
			case !out["reversal"] && k.Action == protocol.Pounce && k.Pass == 2 && age == 1:
				frame("reversal", s)
			case !out["return"] && k.Action == protocol.Pounce && k.Pass >= 4 && k.Pass%config.KingPounceCount == 0:
				frame("return", s)
			}
			if len(out) == 7 {
				w.Enemies[k.ID].HP = 0
				w.Enemies[k.ID].Dead = true
				w.Step(config.FixedDelta)
				if w.Victory || final.State != dungeon.RoomCleared {
					t.Fatal("miniboss must clear side room without finale victory")
				}
				for j := 0; j < 20; j++ {
					w.Step(config.FixedDelta)
				}
				frame("cleared", w.Snapshot())
				break
			}
		}
		if !out["cleared"] {
			t.Fatal("missing maze stages", out)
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

// Compare the idle, transformation, and low hunt poses without HUD labels.
// Each column is drawn from one camera, with the same world-space light.
func TestKingArmour(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1650, 720, "Morgrave armour")
	defer rl.CloseWindow()
	r := New()
	defer r.Close()
	r.InstallMap(0, dungeon.Standard())
	r.camera = rl.Camera3D{Position: v3(0, 3.1, 11), Target: v3(0, 1.28, 0), Up: v3(0, 1, 0), Fovy: 4.4, Projection: rl.CameraOrthographic}
	for range 2 {
		for i, dir := range []protocol.Vec2{{Y: 1}, {X: 1}, {Y: -1}, {X: .6, Y: .8}} {
			clear(r.geometry.poses)
			s := protocol.Snapshot{Tick: 120}
			if r.stylized != nil {
				r.stylized.Update(s, r.camera, r.camera.Target, 0)
				r.stylized.setInt("shadowsEnabled", 0)
			}
			rl.BeginDrawing()
			rl.ClearBackground(rgb(0x161a28))
			rl.BeginMode3D(r.camera)
			for column := 0; column < 3; column++ {
				e := protocol.EnemyState{ID: protocol.EntityID(column + 1), Kind: protocol.Morgrave, Position: protocol.Vec2{X: float32(column-1) * 3.1}}
				facing := dir
				if dir.X != 0 && dir.Y != 0 {
					// Three-quarter views with the blade facing the camera.
					facing.X *= float32(1 - column)
					facing = facing.Normalize()
				}
				k := &protocol.KingState{ID: e.ID, Direction: facing, Action: protocol.Approach, Start: 110, End: 134, Phase: 1}
				switch column {
				case 1:
					k.Phase = 2
					k.Action = protocol.Roar
					k.Start = 76
					k.End = 124
				case 2:
					k.Phase = 2
				}
				s.King = k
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
