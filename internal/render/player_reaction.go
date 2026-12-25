package render

import (
	"dungeonforge/internal/protocol"
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

var absorbTint = color.RGBA{R: 111, G: 222, B: 255, A: 255}

func fullyAbsorbed(hit protocol.HitEffect) bool {
	return hit.Damage == 0 && hit.Absorbed > 0
}

func impactStrength(h protocol.HitEffect) float32 {
	switch {
	case fullyAbsorbed(h):
		return .32
	case h.Heavy:
		return 1
	default:
		return .52
	}
}

// Reconstruct the pose from the confirmed ticks, including on the shadow pass.
// Crossfade instead of adding successive bites or restarting the last recoil.
func (f *skillFrame) playerReaction(p protocol.PlayerState) bodyReaction {
	if f == nil || p.Dead || motion.reduced {
		return bodyReaction{}
	}
	const durationMS = 220
	const duration = durationMS / 1000.0
	const rise = .055
	var hits [(durationMS*protocol.TickRate + 999) / 1000]*protocol.HitEffect
	s := f.snapshot
	for i := range s.Hits {
		h := &s.Hits[i]
		age := combatHitAge(s, *h)
		if h.TargetID != p.ID || h.Incoming == (protocol.Vec2{}) || age < 0 || age >= duration {
			continue
		}
		slot := &hits[min(len(hits)-1, int(age*protocol.TickRate))]
		prev := *slot
		if prev == nil || impactStrength(*h) > impactStrength(*prev) || impactStrength(*h) == impactStrength(*prev) && h.ID > prev.ID {
			*slot = h
		}
	}
	var shift point3
	for i := len(hits) - 1; i >= 0; i-- {
		if h := hits[i]; h != nil {
			age := combatHitAge(s, *h)
			out := swingEase((duration - age) / (duration - rise))
			target := worldPosition(h.Incoming.Mul(.17*impactStrength(*h)*out), 0)
			shift = rl.Vector3Lerp(shift, target, swingEase(age/rise))
		}
	}
	return bodyReaction{shoulders: shift, head: rl.Vector3Scale(shift, 1.18), weapon: rl.Vector3Scale(shift, .8)}
}

// Keep a single readable cue. A light hit cannot cover a fresh heavy blow.
// The spectator's HUD may follow an ally, but the cue always belongs to local.
func incomingCue(s protocol.Snapshot, local protocol.PlayerState) (best protocol.HitEffect, opacity float32) {
	if local.ID == 0 || local.Dead || s.Defeat || s.Victory {
		return
	}
	for _, h := range s.Hits {
		if h.TargetID != local.ID || h.Incoming == (protocol.Vec2{}) {
			continue
		}
		age := combatHitAge(s, h)
		if age < 0 || age >= .42 {
			continue
		}
		alpha := (.5 + .5*impactStrength(h)) * swingEase(age/.05) * swingEase((.42-age)/.37)
		if alpha > opacity || alpha == opacity && h.ID > best.ID {
			best, opacity = h, alpha
		}
	}
	return
}

// Project the source (opposite the impulse) onto the screen axes. Pitch
// foreshortens the ground in the vertical direction in both camera modes.
func hitEdge(camera rl.Camera3D, incoming protocol.Vec2, width, height float32) (center, inward rl.Vector2) {
	offset := rl.Vector3Subtract(camera.Position, camera.Target)
	back := protocol.Vec2{X: offset.X, Y: offset.Z}.Normalize()
	x := incoming.Dot(back.Perp())
	y := -incoming.Dot(back) * rl.Vector3Normalize(offset).Y
	if x == 0 && y == 0 {
		return rl.Vector2{}, rl.Vector2{}
	}
	w, h := width/2, height/2
	if math.Abs(float64(x*h)) > math.Abs(float64(y*w)) {
		sign := float32(math.Copysign(1, float64(x)))
		return rl.Vector2{X: w + sign*w, Y: h + sign*w*y/x}, rl.Vector2{X: -sign}
	}
	sign := float32(math.Copysign(1, float64(y)))
	return rl.Vector2{X: w + sign*h*x/y, Y: h + sign*h}, rl.Vector2{Y: -sign}
}

func (r *Renderer) drawHitOverlay(s protocol.Snapshot, local protocol.PlayerState) {
	hit, alpha := incomingCue(s, local)
	if alpha <= 0 {
		return
	}
	width, height := float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight())
	center, inward := hitEdge(r.camera, hit.Incoming, width, height)
	if inward == (rl.Vector2{}) {
		return
	}
	scale := max(1, height/720)
	at := func(depth, side float32) rl.Vector2 {
		return rl.Vector2{X: center.X + scale*(depth*inward.X-side*inward.Y), Y: center.Y + scale*(depth*inward.Y+side*inward.X)}
	}
	tint := rgb(0xff6047)
	if fullyAbsorbed(hit) {
		tint = absorbTint
	}
	// A feathered strip at the edge, with a small outward-pointing notch.
	for i := 0; i < 22; i++ {
		u := 1 - float32(i)/22
		span := (52 + 36*impactStrength(hit)) * u
		rl.DrawLineEx(at(float32(i), -span), at(float32(i), span), 1.1*scale, rl.Fade(tint, .52*alpha*u*u))
	}
	for _, side := range []float32{-1, 1} {
		rl.DrawLineEx(at(5, 0), at(15, side*23), 3*scale, rl.Fade(tint, alpha))
	}
}

func drawPlayerSparks(hit protocol.HitEffect, age float32) {
	if age >= .2 || hit.Incoming == (protocol.Vec2{}) {
		return
	}
	tint := rgb(0xffad74)
	if fullyAbsorbed(hit) {
		tint = absorbTint
	}
	u := age / .2
	origin := hit.Position.Sub(hit.Incoming.Mul(.36))
	for i := -1; i <= 1; i++ {
		at := origin.Add(hit.Incoming.Perp().Mul(float32(i) * (.16 + .48*u)))
		y := float32(1.1) + u*(.7-.28*float32(i*i))
		size := .045 + .035*impactStrength(hit)
		rl.DrawCubeV(worldPosition(at, y), v3(size, size*1.6, size), rl.Fade(tint, 1-u))
	}
}

func drawAbsorbShield(x, y float32, tint color.RGBA) {
	path := []rl.Vector2{{X: x - 7, Y: y - 7}, {X: x + 7, Y: y - 7}, {X: x + 6, Y: y + 2}, {X: x, Y: y + 8}, {X: x - 6, Y: y + 2}}
	for i, v := range path {
		rl.DrawLineEx(v, path[(i+1)%len(path)], 2, tint)
	}
}
