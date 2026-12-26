package render

import (
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Every render pass reads the same pose from the buffered body, not the
// input direction (which may already have changed). Never animate a blink,
// a gameplay decoy, or a stale event on a dead actor.
type dashLean struct {
	dir    p.Vec2
	weight float32
}

func dashAge(s p.Snapshot, e p.DashEffect) float32 {
	t := s.SwarmTick
	if t == 0 {
		t = float64(s.Tick) + float64(s.FrameOffset)*p.TickRate
	}
	return max(0, float32((t-float64(e.StartTick))/p.TickRate))
}
func (f *skillFrame) dashLean(h p.PlayerState) dashLean {
	if f == nil || h.Dead || motion.reduced {
		return dashLean{}
	}
	for i := len(f.snapshot.Dashes) - 1; i >= 0; i-- {
		d := f.snapshot.Dashes[i]
		if d.EntityID != h.ID {
			continue
		}
		if d.Teleport {
			return dashLean{}
		}
		age := dashAge(f.snapshot, d)
		if age >= .21 {
			return dashLean{}
		}
		path := view.Route(d)
		travel := path.Travel(h.Position)
		_, dir := path.At(travel)
		w := swingEase(travel/.39) * swingEase((.21-age)/.16) * swingEase(path.Length/.70)
		if h.AttackPending {
			w *= .54
		}
		return dashLean{dir, w}
	}
	return dashLean{}
}
func (d dashLean) apply(r bodyReaction) bodyReaction {
	impulse := worldPosition(d.dir.Mul(.25*d.weight), -.16*d.weight)
	r.shoulders = rl.Vector3Add(r.shoulders, impulse)
	r.head = rl.Vector3Add(r.head, rl.Vector3Scale(impulse, 1.20))
	r.weapon = rl.Vector3Add(r.weapon, rl.Vector3Scale(impulse, .82))
	return r
}
func (d dashLean) foot(w *groundWalk, i int, at p.Vec2, ground float32) (p.Vec2, float32) {
	if d.weight == 0 {
		return w.sole[i], ground + w.height[i]
	}
	sign := float32(2*i - 1)
	side := walkSide(w.heading)
	lead := 0
	if d.dir.Dot(side) >= 0 {
		lead = 1
	}
	along, lift := float32(-.33), float32(.19)
	if i == lead {
		along, lift = .21, .055
	}
	goal := at.Add(side.Mul(sign * .178)).Add(d.dir.Mul(along))
	return w.sole[i].Add(goal.Sub(w.sole[i]).Mul(d.weight)), ground + w.height[i] + (lift-w.height[i])*d.weight
}
