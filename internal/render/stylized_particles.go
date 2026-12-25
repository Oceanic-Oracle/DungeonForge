package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type styledParticle struct {
	active        bool
	position      rl.Vector3
	velocity      rl.Vector3
	life, maxLife float32
	size          float32
	tint          color.RGBA
	gravity       float32
}

func particleNoise(sequence uint32, salt uint32) float32 {
	value := float64(sequence*1664525 + salt*1013904223)
	return float32(math.Mod(math.Abs(math.Sin(value)*43758.5453), 1))
}

func (s *StylizedScene) emitParticle(position, velocity rl.Vector3, life, size, gravity float32, tint color.RGBA) {
	index := s.particleCursor % len(s.particles)
	s.particleCursor++
	s.particles[index] = styledParticle{active: true, position: position, velocity: velocity, life: life, maxLife: life, size: size, tint: tint, gravity: gravity}
}

func (s *StylizedScene) updateParticles(dt float32, target rl.Vector3) {
	for index := range s.particles {
		particle := &s.particles[index]
		if !particle.active {
			continue
		}
		particle.life -= dt
		if particle.life <= 0 {
			particle.active = false
			continue
		}
		particle.velocity.Y -= particle.gravity * dt
		particle.position = rl.Vector3Add(particle.position, rl.Vector3Scale(particle.velocity, dt))
	}
	s.emissionAccumulator += dt
	if s.emissionAccumulator < .39 {
		return
	}
	s.emissionAccumulator = 0
	emitted := 0
	for _, torch := range s.torches {
		if !s.dungeon.Lit(torch.position) {
			continue
		}
		position := worldPosition(torch.position, 1.55)
		if rl.Vector3DistanceSqr(position, target) > 15*15 {
			continue
		}
		sequence := uint32(s.particleCursor)
		velocity := rl.Vector3{
			X: (particleNoise(sequence, 1) - .5) * .32,
			Y: .55 + particleNoise(sequence, 2)*.45,
			Z: (particleNoise(sequence, 3) - .5) * .32,
		}
		tint := color.RGBA{R: 255, G: 145, B: 45, A: 210}
		if sequence%3 == 0 {
			tint = color.RGBA{R: 255, G: 215, B: 105, A: 230}
		}
		s.emitParticle(position, velocity, .55+particleNoise(sequence, 4)*.35, .025+particleNoise(sequence, 5)*.025, -.15, tint)
		emitted++
		if emitted == 4 {
			break
		}
	}
}

func (s *StylizedScene) registerHitParticles(snapshot protocol.Snapshot) {
	for _, hit := range snapshot.Hits {
		if hit.Sword != nil || hit.ID <= s.lastHitID {
			continue
		}
		s.lastHitID = hit.ID
		if _, player := LocalPlayer(snapshot, hit.TargetID); player {
			continue // Player sparks are shared between the two renderers.
		}
		tint := color.RGBA{R: 250, G: 220, B: 155, A: 240}
		if hit.Heavy {
			tint = color.RGBA{R: 255, G: 125, B: 45, A: 245}
		}
		for index := 0; index < 8; index++ {
			angle := float64(index) * math.Pi * 2 / 8
			speed := .8 + particleNoise(uint32(hit.ID), uint32(index))*1.2
			velocity := rl.Vector3{X: float32(math.Cos(angle)) * speed, Y: .7 + float32(index%3)*.25, Z: float32(math.Sin(angle)) * speed}
			height := float32(1)
			if hit.Low {
				height = .32
			}
			s.emitParticle(worldPosition(hit.Position, height), velocity, .28+.04*float32(index%3), .045, 3.2, tint)
		}
	}
}

func (s *StylizedScene) DrawParticles() {
	for _, particle := range s.particles {
		if !particle.active || !s.dungeon.Lit(protocol.Vec2{X: particle.position.X, Y: particle.position.Z}) {
			continue
		}
		fade := particle.life / particle.maxLife
		tint := particle.tint
		tint.A = uint8(float32(tint.A) * fade)
		rl.DrawSphereEx(particle.position, particle.size*(.5+.5*fade), 4, 5, tint)
	}
}

func (s *StylizedScene) DrawHitAccents(snapshot protocol.Snapshot) {
	for _, hit := range snapshot.Hits {
		// The bash has a localized chest-height impact of its own. Do not
		// paint an expanding floor ring under the confirmed punch.
		if hit.Sword != nil || hit.Boss && hit.BossAction == protocol.KingBash || lichSuppressHitRing(snapshot, hit) {
			continue
		}
		age := float32(snapshot.Tick-hit.Tick) / 30
		if hit.Boss {
			age = combatHitAge(snapshot, hit)
		}
		if age < 0 || age > .32 {
			continue
		}
		tint := color.RGBA{R: 255, G: 205, B: 125, A: uint8(190 * (1 - age/.32))}
		if hit.Heavy {
			tint = color.RGBA{R: 255, G: 115, B: 45, A: uint8(220 * (1 - age/.32))}
		}
		if fullyAbsorbed(hit) {
			tint = rl.Fade(absorbTint, 1-age/.32)
		}
		rl.DrawCircle3D(worldPosition(hit.Position, .09), .25+age*2.8, rl.Vector3{X: 1}, 90, tint)
	}
}

func (s *StylizedScene) ActiveParticles() int {
	count := 0
	for _, particle := range s.particles {
		if particle.active {
			count++
		}
	}
	return count
}
