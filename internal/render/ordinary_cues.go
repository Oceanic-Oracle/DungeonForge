package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

// Deterministic specks rise at different heights over a broken patch of
// soil. Unlike a UI marker this never traces a circle or a targeting line.
func groundWake(at p.Vec2, spread, height float32, tick float64, id p.EntityID, tint uint32) {
	for i := range 11 {
		seed := float64(i)*2.399963 + float64(uint64(id)%29)*.31
		t := float32(math.Mod(tick*.057+float64((i*7)%11)/11, 1))
		d := spread * (.12 + .83*float32((i*5)%11)/10) * (.86 + .14*t)
		q := rl.Vector3Add(worldPosition(at, .055+height*t*(1-t)*2.8), rl.Vector3Scale(radial(seed), d))
		rl.DrawSphereEx(q, .022+.050*(1-t), 3, 4, rl.Fade(rgb(tint), .74*(1-t)))
	}
}
func drawPriestChannel(e p.EnemyState, tick float64) {
	// Motes visibly leave the healer's hands and spiral *into* the patient.
	age := max(0, tick-float64(e.PhaseTick))
	for i := range 9 {
		u := float32(math.Mod(age*.052+float64(i)/9, 1))
		v := e.Position.Add(e.Aim.Sub(e.Position).Mul(u))
		wave := float64(u) * math.Pi
		off := float32(math.Sin(wave)) * .23
		a := float64(i)*2.39 + float64(u)*7
		q := worldPosition(v, .95+float32(math.Sin(wave))*.53)
		q.X += off * float32(math.Cos(a))
		q.Z += off * float32(math.Sin(a))
		rl.DrawSphereEx(q, .045+.034*float32(math.Sin(wave)), 4, 6, rgb(0x9df6ba))
	}
}
func (r *Renderer) drawSnareToss(e p.EnemyState, tick float64) {
	t := min(float32(1), max(0, float32(tick-float64(e.PhaseTick))/(config.ArcherTrapWindup*p.TickRate)))
	// Hold the little iron seal first, then throw it on a readable arc.
	f := min(float32(1), max(0, (t-.24)/.76))
	hand := e.Position.Add(e.Aim.Sub(e.Position).Normalize().Mul(.4))
	q := hand.Add(e.Aim.Sub(hand).Mul(f))
	base := worldPosition(q, .035+(1-f)*1.02+4.8*f*(1-f))
	spin := t*4 + .4
	mat := r.geometry.material
	mat.GetMap(rl.MapDiffuse).Color = rl.White
	rl.DrawMesh(r.traps[1], mat, modelTransform(base, v3(.54, .54, .54), spin))
}
