package render

import (
	p "dungeonforge/internal/protocol"
	"math"
)

// The party has one Guardian. Rebuild all sockets from each rendered pose.
type armorFire struct {
	owner          p.EntityID
	start          uint64
	roots          [8]point3 // shoulders, forearms, breastplate/back, thighs
	ready          bool
	wind, position p.Vec2
}

func armorHeat(h p.PlayerState, t float32) float32 {
	return heatLevel(h, t) * swingEase((h.AvatarUntil-t)/.26)
}

// Return true when the sword must drop its previous attack samples.
func (a *armorFire) update(prev, s p.Snapshot) bool {
	a.ready = false
	for _, h := range s.Players {
		if h.Class != p.Guardian || h.Dead || h.AvatarUntil <= frameTime(s) {
			continue
		}
		dt := frameTime(s) - frameTime(prev)
		delta := h.Position.Sub(a.position)
		reset := a.owner != h.ID || a.start != uint64(h.AvatarStart) || s.RunID != prev.RunID || s.Training.Epoch != prev.Training.Epoch || dt < 0 || dt > .3 || delta.Length() > 4.5
		dashing := false
		for _, d := range s.Dashes {
			if d.EntityID != h.ID || d.StartTick > s.Tick {
				continue
			}
			// A teleport on the previous snapshot boundary can first appear
			// in this snapshot. Reset once, even for a short displacement.
			if d.Teleport && (d.StartTick > prev.Tick || d.StartTick == prev.Tick && !hadTeleport(prev, h.ID)) {
				reset = true
			}
			if !d.Teleport && s.Tick-d.StartTick < 12 {
				dashing = true
			}
		}
		if !dashing && delta.Length() > 1.5 {
			reset = true
		}
		if reset {
			*a = armorFire{owner: h.ID, start: uint64(h.AvatarStart), position: h.Position}
			return true
		}
		a.position = h.Position
		if dt > 0 {
			v := h.Velocity
			// Follow actual interpolated travel, including a stop at a wall.
			if dashing {
				v = delta.Mul(1 / dt)
			}
			if v.Length() > 8 {
				v = v.Normalize().Mul(8)
			}
			a.wind = a.wind.Add(v.Sub(a.wind).Mul(1 - float32(math.Exp(-float64(dt)*18))))
		}
		return dashing
	}
	*a = armorFire{}
	return true
}

func hadTeleport(s p.Snapshot, id p.EntityID) bool {
	for _, d := range s.Dashes {
		if d.Teleport && d.EntityID == id && d.StartTick == s.Tick {
			return true
		}
	}
	return false
}

func (a *armorFire) draw(h p.PlayerState, t float32, voxel bool, b *flameBatch, opacity float32) {
	power := armorHeat(h, t)
	if !a.ready || a.owner != h.ID || power <= 0 {
		return
	}
	for i, root := range a.roots {
		phase := float64(t)*(10.7+float64(i)*.83) + float64(i)*3.79
		width, height := float32(.79), float32(1.05)
		switch i / 2 {
		case 1:
			width, height = .54, .68
		case 2:
			width, height = 1.04, 1.22
		case 3:
			width, height = .62, .85
		}
		if voxel {
			width *= 1.08
		}
		height *= power * (1 + .11*float32(math.Sin(phase)) + .08*float32(math.Cos(phase*1.67)))
		drift := worldPosition(a.wind.Mul(-.036*height), 0)
		b.add(flame{root, drift, width, height, float32(i) * 3.79, power * opacity, ember})
	}
}
