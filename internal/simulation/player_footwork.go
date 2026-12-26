package simulation

import (
	"math"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Contact stays at the third fifth of the original animation. Footwork moves the
// authoritative hero during the preceding swing, not its hitbox at impact.
func (w *World) swordFootwork(h *Player, dt float32) {
	if h.swordStep == 0 || h.swordStep > 3 || h.AttackDuration <= 0 || dt <= 0 ||
		h.RootedUntil > w.Time || w.incapacitated(h) {
		return
	}
	t := h.AttackDuration - h.AttackStateLeft
	overlap := func(a, b float32) float32 {
		return max(0, min(t+dt, b*h.AttackDuration)-max(t, a*h.AttackDuration))
	}
	// Only small corrections on fresh input during the first fifth of the windup.
	// No spin on the contact frame and no automatically turning towards a target.
	if early := overlap(0, .2); early > 0 && h.Input.Sequence > 0 && h.InputAge <= config.InputTimeout {
		dot := h.AttackAim.Dot(h.Input.Aim)
		if dot > .8 {
			angle := float32(math.Atan2(float64(h.AttackAim.Perp().Dot(h.Input.Aim)), float64(dot)))
			h.AttackAim = combat.Rotate(h.AttackAim, max(-2*early, min(2*early, angle)))
		}
	}
	span := overlap(.2, .55)
	if span <= 0 || (h.Input.Move != (p.Vec2{}) && h.Input.Move.Dot(h.AttackAim) < .3) ||
		(h.Input.Sequence > 0 && h.InputAge > config.InputTimeout) {
		return
	}
	room := w.Dungeon.Room(h.RoomID)
	if room == nil || room.State != dungeon.RoomActive {
		return
	}
	budget := config.SwordAdvance[h.swordStep-1]
	var target *Enemy
	var nearest float32
	for _, e := range w.Enemies {
		if !e.targetable() || e.RoomID != h.RoomID {
			continue
		}
		offset := e.Position.Sub(h.Position)
		dist := offset.Length()
		if dist > h.AttackRange+e.Radius+budget || offset.Normalize().Dot(h.AttackAim) < .82 ||
			!w.Dungeon.LineClear(h.Position, e.Position) {
			continue
		}
		if target == nil || dist < nearest || (dist == nearest && e.ID < target.ID) {
			target, nearest = e, dist
		}
	}
	if target == nil {
		return
	}
	travel := min(nearest-(h.AttackRange+target.Radius-.45), budget*span/(.35*h.AttackDuration))
	if h.SlowUntil > w.Time {
		travel *= .45
	}
	for travel > .0001 {
		length := min(travel, float32(.1))
		delta := h.AttackAim.Mul(length)
		next := w.moveHero(h.Position, delta)
		if next.Distance(h.Position.Add(delta)) > .0001 || w.Dungeon.FindRoom(next) != h.RoomID {
			break
		}
		for _, e := range w.Enemies {
			if e.RoomID == h.RoomID && e.targetable() && next.Distance(e.Position) < config.PlayerRadius+e.Radius &&
				next.Distance(e.Position) < h.Position.Distance(e.Position) {
				return
			}
		}
		h.Position = next
		travel -= length
	}
}

// A direction is a withdrawal only when it leaves a nearby visible enemy
// behind. Strafe, approach and hallway traversal retain the normal dash.
func (w *World) retreatThreat(h *Player, dir p.Vec2) *Enemy {
	r := w.Dungeon.Room(h.RoomID)
	if h.Class != p.Ranger || r == nil || r.State != dungeon.RoomActive {
		return nil
	}
	var nearest *Enemy
	var distance float32
	for _, e := range w.Enemies {
		if !e.targetable() || e.RoomID != h.RoomID || !isFootworkThreat(e) {
			continue
		}
		away := h.Position.Sub(e.Position)
		d := away.Length()
		if d > config.RangerWithdrawThreat || away.Normalize().Dot(dir) < .65 || !w.Dungeon.LineClear(e.Position, h.Position) {
			continue
		}
		if nearest == nil || d < distance || (d == distance && e.ID < nearest.ID) {
			nearest, distance = e, d
		}
	}
	return nearest
}

func isFootworkThreat(e *Enemy) bool {
	return e.Kind != "" && (!e.anchored() || e.Kind == p.Lich || e.Kind == p.Morgrave)
}

// A solo Guardian can rally against a fresh wound by immediately getting back
// into melee. Debt is a single most-recent loss, not an accumulating life bank.
// The encounter's usual passiveCombat resets also clear this state on death,
// reward/room clear, and training reset.
type countercutWound struct {
	amount, ceiling float32
	end, ready      uint64
}

func (w *World) soloSwordFighter(h *Player) bool {
	return w.practice == nil && w.Dungeon.IsMaze() && h.Class == p.Guardian && h.Owner == 0 && !h.Dead && w.participants[h] && len(w.participants) == 1 && w.expeditionSize() == 1
}
func (w *World) rememberCountercutWound(h *Player, before float32) {
	loss := before - h.Resources.HP
	if loss <= 0 || !w.soloSwordFighter(h) {
		return
	}
	v := &h.passive.wound
	v.amount, v.ceiling, v.end = min(config.CountercutMaxHP, loss*config.CountercutFraction), before, w.Tick+config.CountercutWindow
}
func (w *World) redeemCountercut(h *Player) {
	v := &h.passive.wound
	if v.amount <= 0 || w.Tick > v.end || w.Tick < v.ready || !w.soloSwordFighter(h) {
		return
	}
	restore := min(v.amount, v.ceiling-h.Resources.HP)
	v.amount = 0
	if restore <= 0 {
		return
	}
	v.ready = w.Tick + config.CountercutCooldown
	w.basicHeal(h, restore)
}
