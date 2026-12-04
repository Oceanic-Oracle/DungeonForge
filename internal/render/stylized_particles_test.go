package render

import (
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestStyledParticlePoolIsBounded(t *testing.T) {
	scene := &StylizedScene{}
	for index := 0; index < len(scene.particles)*3; index++ {
		scene.emitParticle(rl.Vector3{}, rl.Vector3{}, 1, .05, 0, white)
	}
	if got := scene.ActiveParticles(); got != len(scene.particles) {
		t.Fatalf("active particles = %d, want %d", got, len(scene.particles))
	}
	scene.updateParticles(2, rl.Vector3{})
	if got := scene.ActiveParticles(); got != 0 {
		t.Fatalf("expired particles = %d, want 0", got)
	}
}
