package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Optional in-engine design review, with the same scale and shader as the live game.
func TestMorgraveShoulderReview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL and output folder")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	const w, h = 1440, 820
	rl.InitWindow(w, h, "DungeonForge - pose review")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	r := New()
	defer r.Close()
	r.InstallMap(0, dungeon.Standard())
	r.camera = rl.Camera3D{Position: v3(0, 2.52, 10), Target: v3(0, 1.35, 0), Up: v3(0, 1, 0), Fovy: 3.85, Projection: rl.CameraOrthographic}
	for i, rows := range [][]struct {
		label  string
		dir    protocol.Vec2
		action protocol.KingAction
		phase  int
		tick   uint64
	}{
		{{"СТРАЖ / 1.90 м", protocol.Vec2{Y: 1}, protocol.Approach, 0, 120}, {"МОРГРЕЙВ / СПЕРЕДИ", protocol.Vec2{Y: 1}, protocol.Approach, 1, 120}, {"МОРГРЕЙВ / СБОКУ", protocol.Vec2{X: 1}, protocol.Approach, 1, 120}},
		{{"ЗАМАХ", protocol.Vec2{X: -.15, Y: .989}, protocol.Sweep, 1, 116}, {"УДАР", protocol.Vec2{X: .36, Y: .933}, protocol.Sweep, 1, 130}, {"ОХОТА", protocol.Vec2{X: -1}, protocol.Approach, 2, 120}},
		{{"ПРОБЕЖКА", protocol.Vec2{X: -1}, protocol.Pounce, 2, 114}, {"ПЕРЕДЫШКА", protocol.Vec2{X: -.90, Y: .436}, protocol.Exposed, 2, 112}, {"ПЕРЕД РЫВКОМ", protocol.Vec2{X: -.80, Y: .60}, protocol.Exposed, 2, 127}},
		{{"ПОДГОТОВКА", protocol.Vec2{X: -.80, Y: .60}, protocol.KingLeap, 2, 111}, {"ПРЫЖОК", protocol.Vec2{X: -.80, Y: .60}, protocol.KingLeap, 2, 121}, {"ПРИЗЕМЛЕНИЕ", protocol.Vec2{X: -.80, Y: .60}, protocol.KingLeap, 2, 128}},
		{{"ЗАМАХ РУКОЙ", protocol.Vec2{X: -.80, Y: .60}, protocol.KingBash, 1, 108}, {"УДАР КУЛАКОМ", protocol.Vec2{X: -.80, Y: .60}, protocol.KingBash, 1, 112}, {"ПОСЛЕ УДАРА", protocol.Vec2{X: -.80, Y: .60}, protocol.Recover, 1, 115}},
		{{"НАЧАЛО КРИКА", protocol.Vec2{Y: 1}, protocol.Roar, 2, 144}, {"КРИК / 2.5 С", protocol.Vec2{X: -.45, Y: .893}, protocol.Recover, 2, 166}, {"ПОДЪЁМ МЕЧА", protocol.Vec2{X: -.65, Y: .76}, protocol.Recover, 2, 231}},
	} {
		clear(r.geometry.poses)
		// Side swings need extra horizontal room for the blade.
		if i == 1 {
			r.camera.Fovy = 5.2
		} else if i == 2 {
			r.camera.Fovy = 4.65
		} else if i == 3 {
			r.camera.Fovy = 4.8
			r.camera.Target.Y = 1.60
			r.camera.Position.Y = 2.77
		}
		s := protocol.Snapshot{Tick: 120}
		r.stylized.Update(s, r.camera, r.camera.Target, 0)
		r.stylized.setInt("shadowsEnabled", 0)
		rl.BeginDrawing()
		rl.ClearBackground(rgb(0x293443))
		rl.DrawRectangleGradientV(0, 0, w, h, rgb(0x374555), rgb(0x202732))
		rl.BeginMode3D(r.camera)
		for j, row := range rows {
			spacing := float32(2.12)
			if i != 0 {
				spacing = 2.57
			}
			x := float32(j-1) * spacing
			if i == 1 && j == 1 {
				x -= .62
			}
			id := protocol.EntityID(1 + j)
			e := protocol.EnemyState{ID: id, Kind: protocol.Morgrave, Position: protocol.Vec2{X: x}}
			rl.DrawCylinder(v3(x, -.045, 0), .67, .67, .076, 48, rgb(0x17222e))
			rl.DrawCylinder(v3(x, -.016, 0), .662, .662, .023, 48, rgb(0x4a5564))
			if row.phase == 0 {
				h := protocol.PlayerState{ID: 99, Class: protocol.Guardian, Position: e.Position, Aim: row.dir}
				r.stylized.DrawPlayer(h, 120)
				continue
			}
			s.Tick = row.tick
			s.King = &protocol.KingState{ID: id, Direction: row.dir, Action: row.action, Start: 96, End: 130, Phase: row.phase}
			if row.action == protocol.Pounce {
				s.King.Pass = 2
				e.Velocity = row.dir.Mul(30)
			}
			if row.action == protocol.KingLeap {
				s.King.End = 128
				s.King.Pass = config.KingPounceCount + 2
			}
			if row.action == protocol.KingBash {
				s.King.End = 112
			}
			if i == 5 {
				if row.action == protocol.Roar {
					s.King.End = 144
				} else {
					s.King.Action = protocol.Recover
					s.King.LastAction = protocol.Roar
					s.King.Start = 144
					s.King.Contact = 144
					s.King.End = 144 + 99
				}
			}
			if i == 4 && row.action == protocol.Recover {
				s.King.LastAction = protocol.KingBash
				s.King.Contact = 112
				s.King.Start = 112
				s.King.End = 112 + 24
			}
			if row.action == protocol.Exposed {
				s.King.Pass = config.KingPounceCount
				s.King.LastAction = protocol.Pounce
			}
			drawKing(r.geometry, e, s, r.stylized)
		}
		rl.EndMode3D()
		drawText("DUNGEONFORGE / МОРГРЕЙВ", 31, 23, 29, rgb(0xbbdae5))
		for j, row := range rows {
			x := int32(90 + j*451)
			if i == 1 && j == 1 {
				x -= 85
			}
			rl.DrawRectangle(x, 726, 40, 4, rgb(0x83c7df))
			drawText(row.label, x, 746, 21, rgb(0xcfd8df))
		}
		rl.DrawRenderBatchActive()
		im := captureFramebuffer()
		ok := rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("morgrave-stance-%d.png", i)))
		rl.UnloadImage(im)
		rl.EndDrawing()
		if !ok {
			t.Fatal("capture", i)
		}
	}
}
