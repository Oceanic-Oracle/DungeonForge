package simulation

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func (h *Player) conditionSnapshot() *p.Conditions {
	if h.conditions == (p.Conditions{}) {
		return nil
	}
	c := h.conditions
	return &c
}

// Keep the original seconds fields for movement forecasts and protocol 37 peers.
// Only the tick timers drive expiry and immunity.
func (h *Player) setCondition(k p.Condition, t p.ConditionTimer) {
	h.conditions[k] = t
	if k == p.Infection {
		h.infectionDuration = t.End - t.Start
	}
	end := float32(t.End) / p.TickRate
	switch k {
	case p.Slow:
		h.SlowUntil = end
	case p.Root:
		h.RootedUntil = end
	case p.Stun:
		h.StunnedUntil = end
	case p.ControlImmunity:
		h.ControlImmuneUntil = end
	}
}

func (h *Player) resetConditions() {
	h.conditions = p.Conditions{}
	h.infectionDuration = 0
	h.SlowUntil, h.RootedUntil, h.StunnedUntil, h.ControlImmuneUntil = 0, 0, 0, 0
	h.fearOrigin = p.Vec2{}
	h.AvatarUntil, h.TemporaryHP = 0, 0
	h.AttackPending, h.AttackStateLeft, h.swordStep = false, 0, 0
}

func (w *World) incapacitated(h *Player) bool {
	return h.StunnedUntil > w.Time || h.conditions.Active(p.Fear, w.Tick)
}

// Stun wins simultaneous hard controls. On later ticks neither hard control
// can extend or replace the other. Resolve equal deadlines by source ID so
// the result is independent of Go map iteration order.
func (w *World) applyCondition(h *Player, k p.Condition, source p.EntityID, ticks uint64) bool {
	if h.Dead || ticks == 0 || k >= p.ControlImmunity || h.AvatarUntil > w.Time {
		return false
	}
	if k != p.Infection && k != p.Weakness && w.immune(h) {
		return false
	}
	old := h.conditions[k]
	end := w.Tick + ticks
	// Keep the deadline reserved through the last tick, even for a new bite.
	if k == p.Infection && old.End != 0 && (old.Start < w.Tick || old.End != end) {
		return false
	}
	if old.End > w.Tick {
		if old.Start < w.Tick && (k == p.Fear || k == p.Stun) {
			return false
		}
		if end < old.End || end == old.End && source >= old.Source {
			return false
		}
	}
	if k == p.Fear || k == p.Stun {
		if w.incapacitated(h) && old.End <= w.Tick {
			if k != p.Stun || h.conditions[p.Fear].Start != w.Tick {
				return false
			}
			h.setCondition(p.Fear, p.ConditionTimer{})
		}
		h.AttackPending, h.AttackStateLeft, h.swordStep = false, 0, 0
		h.Input.Move, h.Input.Aim = p.Vec2{}, p.Vec2{}
		if k == p.Fear {
			h.fearOrigin = h.Position.Sub(p.Vec2{Y: 2})
			if e := w.Enemies[source]; e != nil {
				h.fearOrigin = e.Position
			}
		}
	}
	h.setCondition(k, p.ConditionTimer{Source: source, Start: w.Tick, End: end})
	if k == p.Root {
		w.protectNet(h)
	}
	return true
}

func (w *World) removeCondition(h *Player, k p.Condition) {
	old := h.conditions[k]
	h.setCondition(k, p.ConditionTimer{})
	if old.End == 0 {
		return
	}
	var duration uint64
	switch k {
	case p.Fear, p.Stun:
		duration = 4 * p.TickRate
	case p.Slow, p.Root:
		if w.incapacitated(h) || h.SlowUntil > w.Time || h.RootedUntil > w.Time {
			return
		}
		duration = 2 * p.TickRate
	default:
		return
	}
	if end := w.Tick + duration; end > h.conditions[p.ControlImmunity].End {
		h.setCondition(p.ControlImmunity, p.ConditionTimer{Source: old.Source, Start: w.Tick, End: end})
	}
}

func (w *World) cleanseMovement(h *Player) {
	w.removeCondition(h, p.Slow)
	w.removeCondition(h, p.Root)
}

// Infection has its own clock and is not ordinary crowd control.
func (w *World) cleanse(h *Player) bool {
	changed := h.SlowUntil > w.Time || h.RootedUntil > w.Time || h.StunnedUntil > w.Time
	for _, k := range [...]p.Condition{p.Slow, p.Root, p.Fear, p.Stun, p.Silence, p.Weakness} {
		changed = changed || h.conditions[k].End != 0
		w.removeCondition(h, k)
	}
	return changed
}

func (w *World) expireConditions(h *Player) {
	for k := p.Condition(0); k < p.ConditionCount; k++ {
		if end := h.conditions[k].End; k != p.Infection && end != 0 && end <= w.Tick {
			w.removeCondition(h, k)
		}
	}
}

// Maximize distance to the closest threat at the end of a legal step.
// Sampling the whole circle allows tangential movement along a wall or
// between equally close enemies. Never cross an open room threshold.
func (w *World) flee(h *Player, step float32) p.Vec2 {
	room := w.Dungeon.Room(h.RoomID)
	if room == nil {
		return h.Position
	}
	var threats []p.Vec2
	for _, e := range w.Enemies {
		if !e.Dead && room.Bounds.Contains(e.Position) {
			threats = append(threats, e.Position)
		}
	}
	if len(threats) == 0 {
		threats = append(threats, h.fearOrigin)
	}
	clearance := func(pos p.Vec2) float32 {
		dist := float32(math.MaxFloat32)
		for _, threat := range threats {
			delta := pos.Sub(threat)
			dist = min(dist, delta.Dot(delta))
		}
		return dist
	}
	// In a corner, stand still if every possible step approaches a threat.
	best, score := h.Position, clearance(h.Position)
	// Keep the full circle on the room side of an open door. If already
	// inside a threshold, allow tangential steps or a return into the room.
	bounds := room.Bounds
	bounds.Min.X = min(h.Position.X, bounds.Min.X+config.PlayerRadius)
	bounds.Min.Y = min(h.Position.Y, bounds.Min.Y+config.PlayerRadius)
	bounds.Max.X = max(h.Position.X, bounds.Max.X-config.PlayerRadius)
	bounds.Max.Y = max(h.Position.Y, bounds.Max.Y-config.PlayerRadius)
	for i := 0; i < 16; i++ {
		y, x := math.Sincos(float64(i) * math.Pi / 8)
		dir := p.Vec2{X: float32(x), Y: float32(y)}
		next := w.moveHero(h.Position, dir.Mul(step))
		if next == h.Position || !bounds.Contains(next) || w.Dungeon.FindRoom(next) != h.RoomID {
			continue
		}
		if dist := clearance(next); dist > score {
			best, score = next, dist
		}
	}
	return best
}
