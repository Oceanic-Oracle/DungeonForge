package render

import (
	"image/color"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (r *Renderer) drawSwordWave(a p.Area, now float32) {
	rl.DrawRenderBatchActive()
	rl.DisableDepthMask()
	rl.DisableBackfaceCulling()
	swordWaveMesh(r.dungeon, a, now, r.effects.swordTip, surfaceQuad)
	rl.DrawRenderBatchActive()
	rl.EnableBackfaceCulling()
	rl.EnableDepthMask()
}

// The server resolves the entire lane at contact. Everything here, including
// the sparks, is sampled from the same clock, without spawning impact events.
func swordWaveMesh(d *dungeon.Dungeon, a p.Area, now float32, tip point3, quad func(point3, point3, point3, point3, color.RGBA)) {
	age := now - (a.Until - config.BasicBeamSeconds)
	if a.Skill != p.BasicAttack || len(a.Path) != 2 || a.Radius <= 0 || age < -.0001 || now >= a.Until {
		return
	}
	from := a.Path[0]
	delta := a.Path[1].Sub(from)
	length := delta.Length()
	if length < .01 {
		return
	}
	dir := delta.Normalize()
	side := dir.Perp()
	// Hold at the blade for the first snapshot. Project the socket onto
	// the locked axis, then detach before the wrist turns into recovery.
	travel := max(0, min(1, (age-1.0/p.TickRate)/.235))
	launch := float32(2.12)
	height := float32(1.27)
	if tip != (point3{}) && age < .09 {
		lock := min(1, (.09-age)/(.09-1.0/p.TickRate))
		reach := (p.Vec2{X: tip.X, Y: tip.Z}).Sub(from).Dot(dir)
		launch += (reach - launch) * lock
		height += (tip.Y - height) * lock
	}
	launch = min(length, max(0, launch))
	// A nearby wall stops the crest without slowing it down.
	front := min(length, launch+(config.SwordWaveLength-launch)*travel)
	height -= .63 * swingEase(travel)
	fade := swingEase((a.Until - now) / .1)
	// The axis is clipped by the server. At a door jamb or an oblique
	// wall the wings can still lie outside line of sight.
	point := func(x, y, h float32) point3 {
		return worldPosition(from.Add(dir.Mul(max(0, x))).Add(side.Mul(y)), h)
	}
	clear := func(v point3) bool {
		return d.LineClear(from, p.Vec2{X: v.X, Y: v.Z})
	}

	// Taper both the cutting edge and its wake to swept-back points.
	colors := [...]color.RGBA{rgb(0x61dfff), rgb(0xf1ffff), rgb(0x61dfff), rgb(0x299fff), rgb(0x227bef), rgb(0x235edc)}
	opacity := [...]float32{.72, 1, .85, .53, .26, .09}
	var prev [7]point3
	var visible [7]bool
	for i := -10; i <= 10; i++ {
		u := float32(i) / 10
		span := 1 - u*u
		x := front - .52*u*u
		y := u * a.Radius
		h := height - .35*u*u
		wake := (.38 + 1.24*travel) * span
		row := [...]point3{
			point(x, y, h-.05*span),
			point(x-.045*span, y, h),
			point(x-.15*span, y, h+.068*span),
			point(x-.24*span, y, h+.086*span),
			point(x-.26*span-.25*wake, y, h+.1*span),
			point(x-.26*span-.6*wake, y, h+.14*span),
			point(x-.26*span-wake, y, h+.18*span),
		}
		var ok [7]bool
		for j, v := range row {
			ok[j] = clear(v)
			if i > -10 && j > 0 && ok[j-1] && ok[j] && visible[j-1] && visible[j] {
				quad(prev[j-1], row[j-1], v, prev[j], rl.Fade(colors[j-1], fade*opacity[j-1]))
			}
		}
		prev, visible = row, ok
	}

	// Short ballistic flecks skim the floor behind the leading edge.
	for i := range 14 {
		phase := float32(i*11%14) / 14
		t := age*5 + phase
		t -= float32(int(t))
		y := (float32(i%7-3)*.255 + .12*t*(phase-.5)) * a.Radius
		x := front - .28 - t*(.45+phase)
		h := .045 + (.32+.54*phase)*t*(1-t)
		head := point(x, y, h)
		tail := point(x-.08-.21*phase, y*.93, h-.04)
		if clear(head) && clear(tail) {
			quad(head, rl.Vector3Add(head, v3(0, .045, 0)), tail, tail, rl.Fade(rgb(0xb7f6ff), fade*(1-t*t)))
		}
	}
}
