package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type hotbarLayout struct {
	bounds rl.Rectangle
	slots  [6]rl.Rectangle
}

func hotbar(w, h int) hotbarLayout {
	const width = 642
	x, y := float32((w-width)/2), float32(h-110)
	l := hotbarLayout{bounds: rl.NewRectangle(x, y, width, 98)}
	x += 10
	for i := range l.slots {
		if i == 2 || i == 5 {
			x += 14
		}
		l.slots[i] = rl.NewRectangle(x, y+8, 94, 82)
		x += 100
	}
	return l
}
func screenHotbar() hotbarLayout { return hotbar(rl.GetScreenWidth(), rl.GetScreenHeight()) }
func abilityPanel() rl.Rectangle { return screenHotbar().bounds }

func altarRects(p protocol.Vec2, c rl.Camera3D) (rl.Rectangle, rl.Rectangle) {
	core := rl.GetWorldToScreen(worldPosition(p, .94), c)
	top := rl.GetWorldToScreen(worldPosition(p, 1.66), c)
	return rl.NewRectangle(core.X-22, core.Y-19, 44, 55), rl.NewRectangle(top.X-58, top.Y-36, 116, 43)
}
func altarVisible(body, clock rl.Rectangle) bool {
	for _, r := range []rl.Rectangle{body, clock} {
		if r.X < 0 || r.X+r.Width > float32(rl.GetScreenWidth()) || r.Y < 85 || r.Y+r.Height > float32(rl.GetScreenHeight()) || rl.CheckCollisionRecs(r, abilityPanel()) || rl.CheckCollisionRecs(r, rl.NewRectangle(12, 12, 306, 96)) || rl.CheckCollisionRecs(r, rl.NewRectangle(14, 108, 246, 170)) {
			return false
		}
	}
	return true
}
func activeAltar(s protocol.Snapshot) (protocol.Vec2, bool) {
	if k := s.King; k != nil && k.Action == protocol.Ritual && len(k.Spawns) > 0 {
		return k.Spawns[0], true
	}
	return protocol.Vec2{}, false
}

// Shift both ends of the camera along the floor. The cursor ray, zoom
// and camera-relative movement all keep the same projection.
func (r *Renderer) frameAltar(s protocol.Snapshot, local protocol.PlayerState, amount float32) {
	var shift point3
	if pos, ok := activeAltar(s); ok && pos.Distance(local.Position) < 8 {
		body, clock := altarRects(pos, r.camera)
		if !altarVisible(body, clock) {
			anchor := worldPosition(pos, .94)
			pixel := rl.GetWorldToScreen(anchor, r.camera)
			pixel.Y = min(abilityPanel().Y-72, max(165, pixel.Y))
			pixel.X = max(68, min(float32(rl.GetScreenWidth())-68, pixel.X))
			if pixel.X < 325 && pixel.Y < 355 {
				pixel.X = 325
			}
			ray := rl.GetMouseRay(pixel, r.camera)
			if ray.Direction.Y < -.01 {
				shift = rl.Vector3Subtract(anchor, rl.Vector3Add(ray.Position, rl.Vector3Scale(ray.Direction, (anchor.Y-ray.Position.Y)/ray.Direction.Y)))
			}
		}
	}
	r.altarShift = rl.Vector3Lerp(r.altarShift, shift, amount)
	r.camera.Position = rl.Vector3Add(r.camera.Position, r.altarShift)
	r.camera.Target = rl.Vector3Add(r.camera.Target, r.altarShift)
}
func ritualClock(s protocol.Snapshot, c rl.Camera3D, body, clock rl.Rectangle) rl.Rectangle {
	for _, dx := range []float32{0, 95, -95} {
		candidate := clock
		candidate.X += dx
		if !altarVisible(body, candidate) {
			continue
		}
		free := true
		for _, h := range s.Players {
			pt := rl.GetWorldToScreen(worldPosition(h.Position, 1), c)
			if rl.CheckCollisionRecs(candidate, rl.NewRectangle(pt.X-25, pt.Y-32, 50, 59)) {
				free = false
				break
			}
		}
		if free {
			return candidate
		}
	}
	return clock
}
func (r *Renderer) ritualHUD(s protocol.Snapshot, local protocol.PlayerState) {
	p, ok := activeAltar(s)
	if !ok {
		return
	}
	body, clock := altarRects(p, r.camera)
	if !altarVisible(body, clock) {
		from := rl.GetWorldToScreen(worldPosition(local.Position, 1), r.camera)
		dir := rl.Vector2Normalize(rl.Vector2Subtract(rl.GetWorldToScreen(worldPosition(p, 1), r.camera), from))
		end := rl.Vector2Add(from, rl.Vector2Scale(dir, 66))
		wing := rl.Vector2Scale(rl.NewVector2(-dir.Y, dir.X), 8)
		tip := rl.Vector2Add(end, rl.Vector2Scale(dir, 15))
		for _, side := range []float32{-1, 1} {
			rl.DrawLineEx(rl.Vector2Add(end, rl.Vector2Scale(wing, side)), tip, 5, rl.Violet)
		}
		// The training shortcut can start a ritual before the camera has
		// caught up with the hero. Keep the countdown below the boss bar.
		if s.Training.Epoch != 0 {
			drawRitualClock(s, int32(rl.GetScreenWidth()/2)-58, 70)
		}
		return
	}
	adjusted := ritualClock(s, r.camera, body, clock)
	if adjusted.X != clock.X {
		rl.DrawLineEx(rl.NewVector2(body.X+22, body.Y), rl.NewVector2(adjusted.X+58, adjusted.Y+25), 2, rl.Violet)
	}
	drawRitualClock(s, int32(adjusted.X), int32(adjusted.Y))
}

func drawRitualClock(s protocol.Snapshot, x, y int32) {
	panel(x, y, 116, 34, rl.Violet)
	left := max(s.King.End, s.Tick) - s.Tick
	centerText(fmt.Sprintf("%s  %.1f", Text("Summoning altar"), float64(left)/protocol.TickRate), x+58, y+3, 12, white)
	bar(x+4, y+21, 108, 9, float32(left), config.KingRitual, rl.Violet)
}
