package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

func kingBar(s protocol.Snapshot) {
	k := s.King
	for _, e := range s.Enemies {
		if e.ID != k.ID {
			continue
		}
		width := min(int32(480), int32(rl.GetScreenWidth())-344)
		x := int32(rl.GetScreenWidth()) - width - 20
		panel(x-6, 9, width+12, 51, uiBronze)
		phase := "I"
		if k.Phase >= 2 {
			phase = "II"
		}
		centerText(fmt.Sprintf("%s   %s   %.0f / %.0f", Text("Morgrave, Death Knight"), phase, e.HP, e.MaxHP), x+width/2, 15, 16, gold)
		tint := rgb(0x9b344d)
		if k.Action == protocol.Exposed {
			tint = rgb(0x82c4e6)
		}
		bar(x, 37, width, 16, e.HP, e.MaxHP, tint)
		rl.DrawRectangle(x+2+int32(float32(width-4)*config.KingSecond), 35, 3, 20, white)
	}
}

func kingProgress(s protocol.Snapshot) float32 {
	k := s.King
	if s.Tick < k.Start || k.End <= k.Start {
		return 0
	}
	return min(1, (float32(s.Tick-k.Start)+s.FrameOffset*protocol.TickRate)/float32(k.End-k.Start))
}

// Reconstruct the short, physical blade ribbon during the actual strike,
// never while raising/reversing the sword or returning it to the shoulder.
// This analytical history also works on the first frame after reconnect
// or a graphics-mode switch. The server holds position and heading during
// this interval, so past sockets all use the same world transform.
func kingBladeRibbon(s protocol.Snapshot, e protocol.EnemyState) (trail fireHistory) {
	if s.King == nil || e.Dead {
		return
	}
	s = morgraveClock(s)
	k := s.King
	strike := *k
	var begin, end, contact float64
	now := float64(s.Tick) + float64(s.FrameOffset)*protocol.TickRate
	switch k.Action {
	case protocol.Sweep, protocol.KingHew:
		contact = float64(k.End)
	case protocol.Recover:
		if k.LastAction != protocol.Sweep && k.LastAction != protocol.KingHew || k.Contact == 0 {
			return
		}
		strike.Action = k.LastAction
		duration := uint64(config.KingHewTicks)
		if strike.Action == protocol.Sweep {
			duration = config.KingSweepTicks
		}
		strike.Start = k.Contact - min(k.Contact, duration)
		strike.End = k.Contact
		contact = float64(k.Contact)
	default:
		return
	}
	if strike.End <= strike.Start {
		return
	}
	duration := float64(strike.End - strike.Start)
	end = contact
	if strike.Action == protocol.Sweep {
		begin = float64(strike.Start) + duration*kingCutLoad
		end += kingCutFollowTicks
	} else {
		begin = float64(strike.Start) + duration*kingHewLoad
	}
	// Same 65ms lifetime as the Guardian's unenchanted basic attack.
	style := coldBladeRibbon()
	first, last := max(begin, now-float64(style.life)*protocol.TickRate), min(end, now)
	if first >= last {
		return
	}
	yaw := float32(math.Atan2(float64(k.Direction.X), float64(k.Direction.Y)))
	root := modelTransform(worldPosition(e.Position, 0), v3(morgraveScale, morgraveScale, morgraveScale), yaw)
	// Sub-tick samples trace the same pose as drawKing, with tessellation
	// independent of network packet frequency and display refresh rate.
	const segments = 8
	for i := 0; i <= segments; i++ {
		at := first + (last-first)*float64(i)/segments
		sample := s
		whole, fraction := math.Modf(at)
		sample.Tick = uint64(whole)
		sample.FrameOffset = float32(fraction) / protocol.TickRate
		sample.King = &strike
		// For a sweep, the last five ticks of the cut continue onto the
		// far side during Recover. Use that exact continuation, not a
		// held contact pose (nor the backwards recovery of an overhead cut).
		if at >= contact && strike.Action == protocol.Sweep {
			follow := strike
			follow.Action = protocol.Recover
			follow.LastAction = protocol.Sweep
			follow.Start, follow.End = strike.End, strike.End+config.KingRecovery
			follow.Contact = strike.End
			sample.King = &follow
		}
		pose := kingPose(sample)
		trail.points[i] = fireSample{rl.Vector3Transform(pose.along(kingBladeRoot), root), rl.Vector3Transform(pose.along(kingBlade), root), float32(at-now) / protocol.TickRate}
	}
	trail.owner, trail.count = e.ID, segments+1
	return
}

// Morgrave is read from his body, not painted ranges. The only ground
// effect is displaced masonry after an authoritative fracture contact.
func (r *Renderer) drawKingEffects(s protocol.Snapshot) {
	if s.King == nil {
		r.kingWake.drawBash(r, s, protocol.EnemyState{})
		return
	}
	s = morgraveClock(s)
	k := s.King
	if k.Fracture != nil {
		r.fracture.draw(r, s)
	}
	if k.LeapImpact != nil {
		r.landing.draw(r, s)
	}
	var boss protocol.EnemyState
	for _, e := range s.Enemies {
		if e.ID == k.ID && !e.Dead {
			boss = e
			r.kingWake.draw(r, s, e)
			trail := kingBladeRibbon(s, e)
			drawBladeRibbon(trail.points[:trail.count], 0, coldBladeRibbon())
			break
		}
	}
	r.kingWake.drawRoar(r, s, boss)
	r.kingWake.drawBash(r, s, boss)
}
