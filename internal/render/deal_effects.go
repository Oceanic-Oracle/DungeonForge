package render

import (
	"math"

	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type dealPresentation struct {
	mist    rl.Texture2D
	player  p.EntityID
	offer   uint64
	burst   bool
	started float32
}

func (d *dealPresentation) reset() {
	*d = dealPresentation{mist: d.mist}
}
func (d *dealPresentation) close() {
	if d.mist.ID != 0 {
		rl.UnloadTexture(d.mist)
	}
}

// Deal is private. A reconnect into an already resolved deal must stay quiet.
func (d *dealPresentation) observe(s p.Snapshot, h p.PlayerState) {
	t := frameTime(s)
	if !s.Curse.Open || h.ID != d.player || t < d.started || t-d.started >= .95 {
		d.burst = false
	}
	if s.Curse.Open && h.ID == d.player && d.offer != 0 && (h.Deal.Accepted || h.Deal.Chains) {
		d.started = t
		d.burst = true
	}
	d.player = h.ID
	d.offer = h.Deal.Token
}

func (r *Renderer) drawCurseMist(s p.Snapshot, hero p.PlayerState) {
	if !s.Curse.Open {
		return
	}
	d := &r.deal
	if d.mist.ID == 0 {
		im := rl.GenImageGradientRadial(64, 64, 0, rl.White, rl.Fade(rl.White, 0))
		d.mist = rl.LoadTextureFromImage(im)
		rl.UnloadImage(im)
	}
	t := float64(frameTime(s))
	origin := worldPosition(s.Curse.Position, .86)
	rl.DrawRenderBatchActive()
	rl.DisableDepthMask()
	for i := range 23 {
		u := math.Mod(.47*t+.618*float64(i), 1)
		angle := float64(i)*2.4 + u*1.6
		pos := rl.Vector3Add(origin, rl.Vector3Scale(radial(angle), float32(.49+.3*u)))
		pos.Y += float32(u * 1.22)
		tint := rgb(0x9b445b)
		if i%3 == 0 {
			tint = rgb(0x321f3d)
		}
		rl.DrawBillboard(r.camera, d.mist, pos, .46+.68*float32(u), rl.Fade(tint, .42*float32(math.Sin(u*math.Pi))))
	}
	// One short reach every nine seconds, alternating sides.
	if u := math.Mod(t, 9) / 1.9; u < 1 {
		sign := float32(1)
		if math.Mod(t, 18) > 9 {
			sign = -1
		}
		drawSpectralHand(origin, sign, float32(math.Sin(math.Pi*u)))
	}
	if d.burst {
		u := (float32(t) - d.started) / .95
		col := rgb(0xff5972)
		if hero.Deal.Chains {
			col = rgb(0xd7b6ff)
		}
		for i := range 18 {
			f := min(1, max(0, u*1.25-float32(i%6)*.05))
			a := float32(math.Sin(float64(f) * math.Pi))
			pos := rl.Vector3Lerp(origin, worldPosition(hero.Position, 1.15), f)
			pos = rl.Vector3Add(pos, rl.Vector3Scale(radial(float64(i)*2.4+float64(f)*4), .48*a))
			pos.Y += a * (.74 + .08*float32(i%7))
			rl.DrawBillboard(r.camera, d.mist, pos, .45, rl.Fade(col, a))
			rl.DrawSphereEx(pos, .046*a, 4, 5, rl.Fade(white, a))
		}
	}
	rl.DrawRenderBatchActive()
	rl.EnableDepthMask()
}

func drawSpectralHand(origin point3, sign, f float32) {
	at := func(x, y, z float32) point3 {
		return rl.Vector3Add(origin, v3(sign*(.14+x), f*y, z+.12))
	}
	c := rl.Fade(rgb(0xc5c4ff), .66*f)
	rl.DrawCylinderEx(at(-.21, 0, 0), at(0, .61, 0), .145, .083, 7, c)
	rl.DrawCylinderEx(at(0, .61, 0), at(.02, .84, 0), .09, .164, 6, c)
	for j := -2; j <= 1; j++ {
		x := float32(j)*.08 + .05
		tip := at(1.6*x, 1.18-x*x*5, .07)
		rl.DrawCylinderEx(at(x, .82, 0), tip, .044, .032, 5, c)
		rl.DrawCylinderEx(tip, rl.Vector3Add(tip, v3(0, -.045, .12)), .034, .009, 5, c)
	}
	rl.DrawCylinderEx(at(.09, .69, 0), at(.27, .88, .13), .066, .022, 5, c)
}
