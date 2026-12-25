package simulation

import (
	"math"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Glides are real navigable steps with a locked endpoint. A short forward
// drift closes a distant target, a sideways float changes the firing angle,
// and only an occasional retreat responds to a nearby melee hero. There is
// deliberately no damage or immunity attached to this movement.
func (w *World) lichBeginGlide(h *Player) bool {
	l := w.lich
	if h == nil || !w.lichTargetAlive(h) || l.Hand != nil && w.Tick <= l.Hand.Finish || l.Thread != nil {
		return false
	}
	o := l.boss.Position
	delta := h.Position.Sub(o)
	gap := delta.Length()
	forward := delta.Normalize()
	if forward == (p.Vec2{}) {
		forward = l.Direction
		if forward == (p.Vec2{}) {
			forward = p.Vec2{Y: 1}
		}
	}
	side := forward.Perp()
	if (uint64(w.seed)+uint64(l.glideSerial))%2 != 0 {
		side = side.Mul(-1)
	}
	// An approach is never replaced with an escape. The retreat branch
	// cannot trigger twice in a row, even if a melee hero stays nearby.
	approach := gap > config.LichGlideApproachGap
	retreat := gap < config.LichGlideRetreatGap && !l.glideRetreated
	desired := side.Add(forward.Mul(.12)).Normalize()
	if approach {
		desired = forward.Add(side.Mul(.22)).Normalize()
	} else if retreat {
		desired = forward.Mul(-1).Add(side.Mul(.35)).Normalize()
	}
	distance := float32(config.LichGlideDistance)
	if retreat {
		distance = 2.3
	}
	best := float32(-1e9)
	var goal p.Vec2
	for _, angle := range []float32{0, .35, -.35, .7, -.7, 1.05, -1.05, 1.57, -1.57, math.Pi} {
		dir := combat.Rotate(desired, angle)
		for _, scale := range []float32{1, .8, .6} {
			candidate := o.Add(dir.Mul(distance * scale))
			if !w.lichGlidePath(o, candidate) {
				continue
			}
			newGap := candidate.Distance(h.Position)
			if approach && newGap > gap-.55 || retreat && (newGap < gap+.45 || newGap > 5.8) || (!approach && !retreat && newGap > gap+1.15) {
				continue
			}
			// Prefer the committed intent, full but bounded travel, and a
			// position not pinned right against the arena boundary.
			b := w.Dungeon.Room(l.boss.RoomID).Bounds
			margin := min(candidate.X-b.Min.X, b.Max.X-candidate.X, candidate.Y-b.Min.Y, b.Max.Y-candidate.Y)
			score := 3*dir.Dot(desired) + scale + .10*min(float32(3), margin)
			if score > best {
				best, goal = score, candidate
			}
		}
	}
	if best <= -1e8 {
		// Skip rather than twitch or teleport out of an obstructed corner.
		return false
	}
	l.glideSerial++
	l.glideRetreated = retreat
	l.set(p.LichGlide, w.Tick, config.LichGlideDuration(l.Phase), goal, h)
	l.boss.Aim = h.Position
	return true
}

func (w *World) lichGlidePath(from, goal p.Vec2) bool {
	l := w.lich
	if !w.lichFree(goal, l.boss.Radius, true) || w.lichOnCollapse(goal, l.boss.Radius) {
		return false
	}
	delta := goal.Sub(from)
	length := delta.Length()
	// Use the same expanded body clearance as the real tether arc,
	// including a rotated thin prop and complete arena edge margin.
	floor := w.lichUniqueFloor(l.boss.Radius + .015)
	if length < 1 || !uniqueClearLine(&floor, from, goal) {
		return false
	}
	// Sample the body-sized corridor, not just its centre ray. Starting
	// inside a newly collapsed quadrant may be resolved by leaving it;
	// never intentionally enter another active hazard.
	inside := w.lichOnCollapse(from, l.boss.Radius)
	steps := max(1, int(math.Ceil(float64(length/.12))))
	b := w.Dungeon.Room(l.boss.RoomID).Bounds
	for i := 1; i <= steps; i++ {
		at := from.Add(delta.Mul(float32(i) / float32(steps)))
		if !b.Contains(at) || w.Dungeon.FindRoom(at) != l.boss.RoomID || !w.Dungeon.CanOccupy(at, l.boss.Radius) {
			return false
		}
		hazard := w.lichOnCollapse(at, l.boss.Radius)
		if hazard && !inside {
			return false
		}
		inside = hazard
	}
	return true
}

// Pure prediction of the same movement applied later in this server step.
// Friendly projectiles intersect this motion at the true relative time,
// rather than testing only the boss's previous stationary position.
func (w *World) lichGlideMotionNext() (p.Vec2, bool) {
	l := w.lich
	if l == nil || l.boss.Dead || l.Action != p.LichGlide || w.Tick < l.Start || w.Tick > l.End {
		return p.Vec2{}, false
	}
	elapsed := float64(w.Tick - l.Start)
	wish := l.Origin.Add(l.Target.Sub(l.Origin).Mul(config.LichGlideProgress(elapsed, float64(l.End-l.Start))))
	next := w.Dungeon.Move(l.boss.Position, wish.Sub(l.boss.Position), l.boss.Radius)
	if w.Dungeon.FindRoom(next) != l.boss.RoomID {
		next = l.boss.Position
	}
	return next, true
}

func (w *World) lichMotionNext() (p.Vec2, bool) {
	if next, ok := w.lichGlideMotionNext(); ok {
		return next, true
	}
	return w.lichUniqueMotionNext()
}

func (w *World) lichLookAtTarget() {
	l := w.lich
	h := l.target
	if !w.lichTargetAlive(h) {
		h = w.lichSelect(false)
	}
	if h != nil {
		l.boss.Aim = h.Position
	}
}

func (w *World) lichGlideStep() {
	l := w.lich
	next, ok := w.lichGlideMotionNext()
	if !ok {
		return
	}
	l.boss.Velocity = next.Sub(l.boss.Position).Mul(p.TickRate)
	l.boss.Position = next
	w.lichLookAtTarget()
}
