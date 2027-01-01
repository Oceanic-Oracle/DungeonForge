package render

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func emergence(e p.EnemyState, tick float64) float32 {
	return min(1, max(0, float32(tick-float64(e.PhaseTick))/config.HordeRise))
}

// Applied to the model root in both the visible and shadow passes.
func hordeLift(e p.EnemyState, tick float64) float32 {
	if e.State != p.Emerging {
		return 0
	}
	depth := float32(2.15)
	switch e.Kind {
	case p.BoneRat:
		depth = .68
	case p.ExplodingSkull:
		depth = 1.65
	case p.Spirit:
		depth = 2.65
	case p.BoneGolem:
		depth = 3.34
	case p.Ghoul:
		depth = 1.75
	}
	return -depth * (1 - animStep(emergence(e, tick)*1.2))
}

// Small chips of earth and bone thrown out by the rising body. Stagger
// their flight and derive the pose from the snapshot, including on rejoin.
func drawHordeDebris(e p.EnemyState, tick float64) {
	u := emergence(e, tick)
	for i := 0; i < 15; i++ {
		seed := float64(e.ID)*1.79 + float64(i)*2.39996
		t := u - .04*float32(i%6)
		if t < 0 {
			continue
		}
		speed := 1.4 + .42*float32(i%5)
		y := max(0, t*(speed-4.9*t))
		dist := .12 + min(t, speed/4.9)*(.59+.19*float32(i%4))
		pos := e.Position.Add(p.Vec2{X: float32(math.Cos(seed)), Y: float32(math.Sin(seed))}.Mul(dist))
		size := (.066 + .023*float32(i%4)) * (1 - animStep((u-.61)/.39))
		tint := rgb(0x795b49)
		if i%3 == 0 {
			tint = rgb(0xceba96)
		}
		rl.DrawCube(worldPosition(pos, .04+y), size*1.25, size*.77, size, tint)
	}
}
