package render

import (
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
	"time"
)

func (r *Renderer) registerHitFeedback(snapshot protocol.Snapshot, localID protocol.EntityID) {
	for _, hit := range snapshot.Hits {
		if hit.TargetID == localID && hit.ID > r.lastLocalHit {
			r.lastLocalHit = hit.ID
			r.shakeUntil = time.Now().Add(200 * time.Millisecond)
			r.shakeStrength = .14
			if hit.Heavy {
				r.shakeStrength = .24
			}
		}
	}
}
func (r *Renderer) drawHitEffects3D(snapshot protocol.Snapshot) {
	for _, hit := range snapshot.Hits {
		age := float32(snapshot.Tick-hit.Tick) / 30
		if age < 0 || age > .6 {
			continue
		}
		fade := 1 - age/.6
		tint := color.RGBA{R: 245, G: 220, B: 150, A: uint8(230 * fade)}
		if hit.Heavy {
			tint = color.RGBA{R: 255, G: 135, B: 55, A: uint8(245 * fade)}
		}
		for index := 0; index < 7; index++ {
			angle := float64(index)*math.Pi*2/7 + float64(hit.ID)
			distance := age * (1.5 + float32(index%3)*.35)
			position := protocol.Vec2{X: hit.Position.X + float32(math.Cos(angle))*distance, Y: hit.Position.Y + float32(math.Sin(angle))*distance}
			height := float32(1) + float32(index%2)*.25 + age*(1.2-float32(index)*.08)
			if hit.Low {
				height -= .68
			}
			size := float32(.1)
			if hit.Heavy {
				size = .15
			}
			r.geometry.Draw(ShapeCube, worldPosition(position, height), rl.Vector3{X: size, Y: size, Z: size}, angle32(angle), tint)
		}
	}
}
func angle32(value float64) float32 { return float32(value) }
func (r *Renderer) drawDamageNumbers(snapshot protocol.Snapshot, localID protocol.EntityID) {
	for _, hit := range snapshot.Hits {
		age := float32(snapshot.Tick-hit.Tick) / 30
		if age < 0 || age > .6 {
			continue
		}
		base := float32(1.8)
		if hit.Low {
			base = 1.2
		}
		point := rl.GetWorldToScreen(worldPosition(hit.Position, base+age*.9), r.camera)
		tint := color.RGBA{R: 255, G: 230, B: 170, A: uint8(255 * (1 - age/.6))}
		if hit.TargetID == localID {
			tint = color.RGBA{R: 255, G: 105, B: 85, A: uint8(255 * (1 - age/.6))}
		}
		size := int32(22)
		if hit.Heavy {
			size = 28
		}
		text := fmt.Sprintf("-%.0f", hit.Damage)
		rl.DrawText(text, int32(point.X)-rl.MeasureText(text, size)/2, int32(point.Y), size, tint)
	}
}
func (r *Renderer) drawHitOverlay(snapshot protocol.Snapshot, localID protocol.EntityID) {
	for _, hit := range snapshot.Hits {
		if hit.TargetID != localID {
			continue
		}
		age := float32(snapshot.Tick-hit.Tick) / 30
		if age < 0 || age > .25 {
			continue
		}
		tint := color.RGBA{R: 210, G: 35, B: 30, A: uint8(100 * (1 - age/.25))}
		width, height := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
		rl.DrawRectangle(0, 0, width, 7, tint)
		rl.DrawRectangle(0, height-7, width, 7, tint)
		rl.DrawRectangle(0, 0, 7, height, tint)
		rl.DrawRectangle(width-7, 0, 7, height, tint)
	}
}
