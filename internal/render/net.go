package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func drawNet(p protocol.ProjectileState) {
	// Distance traveled and remaining lifetime are both replicated by the server.
	distance := p.Position.Distance(p.SpawnPosition)
	progress := distance / max(.001, distance+p.Velocity.Length()*p.Life)
	spread := min(1, progress*1.65)
	spread = spread * spread * (3 - 2*spread)
	angle := math.Atan2(float64(p.Velocity.X), float64(p.Velocity.Y)) + float64(progress)*1.6
	radius := .225 + (.84-.225)*spread
	tilt := (.04 + .96*progress) * (1 - progress)
	drawRopeNet(worldPosition(p.Position, p.Height), angle, radius, .25+.05*spread, tilt)
}

func drawSnare(position protocol.Vec2) {
	drawRopeNet(worldPosition(position, 1.08), .65, .83, .98, 0)
}

// Map a woven square onto a disc. The weighted perimeter hangs below the
// center, and the leading edge rises as the bundle opens.
func drawRopeNet(center rl.Vector3, angle float64, radius, drop, tilt float32) {
	const cells = 6
	var knots [cells + 1][cells + 1]rl.Vector3
	sin, cos := float32(math.Sin(angle)), float32(math.Cos(angle))
	for i := range knots {
		for j := range knots[i] {
			u, v := 2*float32(i)/cells-1, 2*float32(j)/cells-1
			x := u * float32(math.Sqrt(float64(1-v*v*.5)))
			z := v * float32(math.Sqrt(float64(1-u*u*.5)))
			y := tilt*z - drop*(x*x+z*z)
			knots[i][j] = rl.Vector3{X: center.X + radius*(x*cos+z*sin), Y: max(.055, center.Y+y), Z: center.Z + radius*(z*cos-x*sin)}
		}
	}
	rope := color.RGBA{191, 135, 73, 255}
	flax := color.RGBA{237, 193, 124, 255}
	rim := color.RGBA{120, 73, 39, 255}
	cord := func(a, b rl.Vector3, border bool, tint color.RGBA) {
		width := float32(.019)
		if border {
			width = .036
			tint = rim
		}
		rl.DrawCylinderEx(a, b, width, width, 5, tint)
	}
	for i, row := range knots {
		for j, k := range row {
			if i > 0 {
				cord(knots[i-1][j], k, j == 0 || j == cells, rope)
			}
			if j > 0 {
				cord(row[j-1], k, i == 0 || i == cells, flax)
			}
			edge := i == 0 || i == cells || j == 0 || j == cells
			if edge && (i+j)%3 == 0 {
				rl.DrawSphereEx(k, .073, 4, 7, color.RGBA{74, 63, 51, 255})
				k.Y += .042
				rl.DrawSphereEx(k, .05, 3, 6, flax)
			} else {
				rl.DrawSphereEx(k, .033, 3, 5, rim)
			}
		}
	}
}
