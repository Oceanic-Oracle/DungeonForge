package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

// No painted cone, arrow, strip or warning radius: the lowered shield,
// planted stance and actual pike announce the attack. Keep only a brief
// steel reflection exactly on the committed moving tip.
func spearEffects(a spearAction, tick float64, root rl.Matrix, tip point3) {
	wind, n := config.SpearTiming(a.state)
	age := float32(tick - float64(a.start))
	if n == 0 || age < float32(wind) || age >= float32(wind+n) {
		return
	}
	if a.state == "brace" {
		return
	}
	flash := animStep((age-float32(wind)+1)/2) * animStep((float32(wind+n)-age)/3)
	gleam(rl.Vector3Transform(tip, root), .07*flash, rgb(0xe9ebdd))
}

// Sparks require a real, buffered directional hit, never an empty swing
// or a dodge. Test the same finite blade and hero radius as authority;
// effects come from the closest point on that actual blade at contact.
func (g *PrimitiveGeometry) spearImpact(s p.Snapshot, hit p.HitEffect, age float32) {
	if age < 0 || age > .14 || hit.Incoming == (p.Vec2{}) || fullyAbsorbed(hit) || !hit.Boss || hit.BossAction != "" {
		return
	}
	when := float64(hit.Tick) - float64(max(0, min(1, hit.BossLead)))
	for _, e := range s.Enemies {
		if e.Kind != p.Spearman || when < float64(e.PhaseTick) {
			continue
		}
		state := e.State
		if a, ok := g.spearActions[e.ID]; ok && a.start == e.PhaseTick && state == "recover" {
			state = a.state
		}
		wind, n := config.SpearTiming(state)
		t := float32(when - float64(e.PhaseTick))
		if n == 0 || t < float32(wind)-.001 || t >= float32(wind+n) {
			continue
		}
		dir := e.Aim.Sub(e.Position).Normalize()
		if dir.Length() < .001 {
			continue
		}
		// Estimate the earlier root from the known committed motion.
		// The recorded incoming ray fixes its lateral contact line,
		// even when actual body separation clipped the planned step.
		advance := config.SpearAdvance(state, float32(swarmTime(s)-float64(e.PhaseTick))) - config.SpearAdvance(state, t)
		root := e.Position.Sub(dir.Mul(advance))
		incoming := hit.Incoming.Normalize()
		distance := hit.Position.Sub(root).Dot(incoming)
		if distance < .05 || distance > 3.5 || hit.Position.Sub(root).Normalize().Dot(incoming) < .82 {
			continue
		}
		root = hit.Position.Sub(incoming.Mul(distance))
		tip := config.SpearTip(state, dir, t)
		base := root.Add(config.SpearBladeBase(state, tip))
		end := root.Add(tip)
		axis := end.Sub(base)
		f := min(1, max(0, hit.Position.Sub(base).Dot(axis)/max(.0001, axis.Dot(axis))))
		at := base.Add(axis.Mul(f))
		if at.Distance(hit.Position) > config.SpearWidth+config.PlayerRadius+.12 {
			continue
		}
		pose := poseSpear(e, spearAction{state, e.PhaseTick}, when, rigReaction{})
		shaft := p.Vec2{X: pose.tip.X - pose.hands[0].X, Y: pose.tip.Z - pose.hands[0].Z}.Length()
		y := pose.tip.Y + (pose.hands[0].Y-pose.tip.Y)*min(1, at.Distance(end)/max(.001, shaft))
		origin := worldPosition(at, y)
		fade := 1 - age/.14
		gleam(origin, .16*fade, rgb(0xfff4cb))
		for i := 0; i < 5; i++ {
			m := float64(i) * 2 * math.Pi / 5
			v := v3(float32(math.Cos(m)), .4+animSin(float32(i)*2), float32(math.Sin(m)))
			at := func(t float32) point3 { return rl.Vector3Add(origin, rl.Vector3Scale(v, t*2.6)) }
			rl.DrawCylinderEx(at(age), at(age+.04), .019*fade, 0, 4, rgb(0xffbf67))
		}
		return
	}
}
