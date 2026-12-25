package view

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"math"
)

// The server publishes the entire locked path and its clock. Sample the
// very same curved progress and derivative, rather than approximating
// nonlinear braking with straight two-tick chords or averaged velocities.
func kingAnalyticPath(k *protocol.KingState, t float64) (position, velocity protocol.Vec2, ok bool) {
	if k.End <= k.Start || k.RunLength <= 0 || k.Direction.Length() < .001 {
		return
	}
	age := float32(t - float64(k.Start))
	duration := float32(k.End - k.Start)
	u := max(float32(0), min(float32(1), age/duration))
	var fraction, speed float32
	switch {
	case k.Action == protocol.Pounce && k.Pass > 0 && k.Pass%config.KingPounceCount == 0:
		fraction = config.KingBrakeDistance(u)
		speed = config.KingBrakeSpeed(u) * k.RunLength * protocol.TickRate / duration
	case k.Action == protocol.KingLeap:
		fraction = max(float32(0), min(float32(1), (age-config.KingLeapWindup)/config.KingLeapAir))
		if age >= config.KingLeapWindup && age < config.KingLeapWindup+config.KingLeapAir {
			speed = k.RunLength * protocol.TickRate / config.KingLeapAir
		}
	default:
		return
	}
	return k.RunOrigin.Add(k.Direction.Mul(k.RunLength * fraction)), k.Direction.Mul(speed), true
}

// Sample the actor and action on the same clock as its target. Never blend
// between opposite dash headings or cut a corner across a reversal. The
// server publishes the exact seam (tick AND position) of the new leg.
func sampleMorgrave(old, latest protocol.Snapshot, out *protocol.Snapshot, alpha float32) {
	a, b := old.King, latest.King
	if a == nil || b == nil || a.ID != b.ID || latest.Tick <= old.Tick {
		return
	}
	var prev *protocol.EnemyState
	for i := range old.Enemies {
		if old.Enemies[i].ID == a.ID && old.Enemies[i].Kind == protocol.Morgrave {
			prev = &old.Enemies[i]
			break
		}
	}
	if prev == nil || prev.Dead {
		return
	}
	for i := range out.Enemies {
		e := &out.Enemies[i]
		if e.ID != b.ID || e.Kind != protocol.Morgrave || e.Dead {
			continue
		}
		t := out.SwarmTick
		s0, s1 := float64(old.Tick), float64(latest.Tick)
		seam := float64(b.Start)
		state := *b
		changed := b.Action != a.Action || b.Start != a.Start || b.Pass != a.Pass
		if changed && t < seam {
			state = *a
		}
		orig, dest := prev.Position, e.Position
		if (b.Action == protocol.Pounce || b.Action == protocol.KingLeap) && b.RunLength > 0 && changed && seam > s0 && seam <= s1 {
			if t < seam {
				dest = b.RunOrigin
				s1 = seam
			} else {
				orig = b.RunOrigin
				s0 = seam
			}
		}
		// Exhaustion begins at the exact end of the last harmless leg.
		// Complete that movement by its contact seam and then hold the
		// same endpoint throughout the breathing window.
		if ((a.Action == protocol.Pounce && b.Action == protocol.Exposed) || (a.Action == protocol.KingLeap && b.Action == protocol.Recover && b.LastAction == protocol.KingLeap)) && changed && seam > s0 && seam <= s1 {
			if t < seam {
				s1 = seam
			} else {
				orig = dest
				s0 = seam
			}
		}
		// During the last step of the windup, a packet can straddle the
		// exact strike launch. Finish the step by the lock tick, so the
		// body and its active blade already sit at the server hit origin.
		if (a.Action == protocol.Sweep || a.Action == protocol.KingBash) && !changed {
			steps := uint64(config.KingStepTicks)
			if a.Action == protocol.KingBash {
				steps = config.KingBashStepTicks
			}
			lock := float64(a.Start + steps)
			if lock > s0 && lock < s1 && s1 <= float64(a.End) {
				if t < lock {
					s1 = lock
				} else {
					orig = dest
					s0 = lock
				}
			}
		}
		if position, velocity, ok := kingAnalyticPath(&state, t); ok {
			// A dynamically blocked lane may stop shorter than the
			// original lock. Trust observed packet endpoints in that
			// exceptional case rather than drawing through an obstacle.
			check := func(at float64, actual protocol.Vec2) bool {
				planned, _, valid := kingAnalyticPath(&state, at)
				return valid && planned.Distance(actual) < .025
			}
			match := true
			if !changed || t < seam {
				match = check(float64(old.Tick), prev.Position)
				if changed {
					match = match && check(seam, dest)
				}
			}
			if !changed || t >= seam {
				match = match && check(float64(latest.Tick), e.Position)
			}
			if match {
				e.Position, e.Velocity = position, velocity
				state.Length = max(float32(0), state.RunLength-position.Sub(state.RunOrigin).Dot(state.Direction))
				e.Aim = e.Position.Add(state.Direction)
				out.King = &state
				return
			}
		}
		u := float32(1)
		if s1 > s0 {
			u = float32(min(1, max(0, (t-s0)/(s1-s0))))
		}
		e.Position = lerp(orig, dest, u)
		if state.Action == protocol.Pounce {
			if state.RunLength > 0 {
				state.Length = max(float32(0), state.RunLength-e.Position.Sub(state.RunOrigin).Dot(state.Direction))
			}
			speed := e.Velocity.Length()
			if s1 > s0 {
				speed = orig.Distance(dest) * protocol.TickRate / float32(s1-s0)
			}
			e.Velocity = state.Direction.Mul(speed)
		} else {
			if state.Action == protocol.Exposed || (state.Action == protocol.Recover && state.LastAction == protocol.KingLeap) {
				e.Velocity = protocol.Vec2{}
			} else {
				e.Velocity = lerp(prev.Velocity, e.Velocity, alpha)
			}
			if state.Action == protocol.Sweep && t >= float64(state.Start+config.KingStepTicks) || state.Action == protocol.KingBash && t >= float64(state.Start+config.KingBashStepTicks) {
				e.Velocity = protocol.Vec2{}
			}
			if !changed && state.Action == protocol.Approach && a.Direction.Length() > .001 && b.Direction.Length() > .001 {
				angle := math.Atan2(float64(a.Direction.X), float64(a.Direction.Y))
				next := math.Atan2(float64(b.Direction.X), float64(b.Direction.Y))
				angle += float64(alpha) * math.Remainder(next-angle, 2*math.Pi)
				state.Direction = protocol.Vec2{X: float32(math.Sin(angle)), Y: float32(math.Cos(angle))}
			}
		}
		e.Aim = e.Position.Add(state.Direction)
		out.King = &state
		return
	}
}

// A Bash pushes the player on its exact contact tick, not gradually
// *before* the blow when a network packet happens to include that push.
// Replay the recorded wall-clipped displacement over just one visual
// tick after contact; the authoritative position is never modified.
func sampleBossShoves(old, latest protocol.Snapshot, out *protocol.Snapshot) {
	t := out.SwarmTick
	if t <= 0 || latest.Tick <= old.Tick {
		return
	}
	for _, h := range latest.Hits {
		if !h.Boss || h.BossPush.Length() < .0001 || h.Tick < old.Tick || h.Tick > latest.Tick {
			continue
		}
		teleported := false
		for _, d := range latest.Dashes {
			if d.Teleport && d.EntityID == h.TargetID && d.StartTick >= old.Tick && d.StartTick <= latest.Tick {
				teleported = true
				break
			}
		}
		if teleported {
			continue
		}
		contact := float64(h.Tick)
		pairs := []struct{ before, after, visual []protocol.PlayerState }{{old.Players, latest.Players, out.Players}, {old.Ghosts, latest.Ghosts, out.Ghosts}}
		for _, pair := range pairs {
			for i := range pair.visual {
				player := &pair.visual[i]
				if player.ID != h.TargetID {
					continue
				}
				var a, b *protocol.PlayerState
				for j := range pair.before {
					if pair.before[j].ID == h.TargetID {
						a = &pair.before[j]
						break
					}
				}
				for j := range pair.after {
					if pair.after[j].ID == h.TargetID {
						b = &pair.after[j]
						break
					}
				}
				if a == nil || b == nil {
					continue
				}
				if t < contact {
					if contact > float64(old.Tick) {
						u := float32(max(0, min(1, (t-float64(old.Tick))/(contact-float64(old.Tick)))))
						player.Position = lerp(a.Position, h.Position, u)
					}
					continue
				}
				// Interpolate post-contact player motion from the *actual*
				// displaced point. Fade only the shove for 1 tick to give
				// the heavy hit a short, readable recoil trajectory.
				if contact >= float64(old.Tick) {
					u := float32(0)
					if float64(latest.Tick) > contact {
						u = float32(max(0, min(1, (t-contact)/(float64(latest.Tick)-contact))))
					}
					player.Position = lerp(h.Position.Add(h.BossPush), b.Position, u)
				}
				u := float32(max(0, min(1, t-contact)))
				u = u * u * (3 - 2*u)
				player.Position = player.Position.Sub(h.BossPush.Mul(1 - u))
			}
		}
	}
}

// Feedback is presented on the same buffered clock as Morgrave's blade.
// This is a presentation-only copy: latest HP, hit events and gameplay
// remain authoritative. No other combat source gains a network delay.
func sampleKingHits(out *protocol.Snapshot) {
	hitTick := func(h protocol.HitEffect) float64 { return float64(h.Tick) - float64(max(0, min(1, h.BossLead))) }
	if out.SwarmTick <= 0 {
		return
	}
	var hidden bool
	for _, h := range out.Hits {
		if h.Boss && hitTick(h) > out.SwarmTick {
			hidden = true
			break
		}
	}
	if !hidden {
		return
	}
	visible := make([]protocol.HitEffect, 0, len(out.Hits))
	for _, h := range out.Hits {
		if !h.Boss || hitTick(h) <= out.SwarmTick {
			visible = append(visible, h)
			continue
		}
		for _, party := range [][]protocol.PlayerState{out.Players, out.Ghosts} {
			for i := range party {
				p := &party[i]
				if p.ID != h.TargetID {
					continue
				}
				p.Resources.HP = min(p.Resources.MaxHP, p.Resources.HP+h.Damage)
				p.TemporaryHP += h.Absorbed
				if p.Dead && p.Resources.HP > 0 {
					p.Dead = false
					out.Defeat = false
				}
				break
			}
		}
	}
	out.Hits = visible
}

// KingStunPresentation is called only from Renderer.Draw. Keep the
// authoritative condition timers used by local input and network logic
// untouched, but project boss-sourced stun stars/HUD onto the same
// buffered clock as the roar and fist contact.
func (i *Interpolator) KingStunPresentation(s protocol.Snapshot) protocol.Snapshot {
	if s.SwarmTick <= 0 {
		return s
	}
	var before protocol.Snapshot
	if i != nil && i.ready && i.latest.Tick == s.Tick && i.latest.RunID == s.RunID && i.latest.Training.Epoch == s.Training.Epoch {
		before = i.previous
	}
	var id protocol.EntityID
	if s.King != nil {
		id = s.King.ID
	} else if before.King != nil {
		id = before.King.ID
	}
	if id == 0 {
		return s
	}
	drawNow := float32(s.Tick)/protocol.TickRate + s.FrameOffset
	adjust := func(current, old []protocol.PlayerState) []protocol.PlayerState {
		result := current
		cloned := false
		for j, p := range current {
			timer := protocol.ConditionTimer{}
			if p.Conditions != nil {
				timer = p.Conditions[protocol.Stun]
			}
			if timer.Source != id || timer.End == 0 {
				// A snapshot can clear an expired stun one tick ahead of
				// the rendered body/wave. Recover that prior deadline only
				// while rendering the portion before its clear tick.
				if timer.End != 0 {
					continue
				}
				for _, prev := range old {
					if prev.ID == p.ID && prev.Conditions != nil {
						candidate := prev.Conditions[protocol.Stun]
						if candidate.Source == id && candidate.End > 0 {
							candidate.End = min(candidate.End, s.Tick)
							timer = candidate
						}
						break
					}
				}
			}
			if timer.Source != id || timer.End == 0 {
				continue
			}
			visible := float32(0)
			if float64(timer.Start) <= s.SwarmTick && s.SwarmTick < float64(timer.End) {
				visible = drawNow + float32(float64(timer.End)-s.SwarmTick)/protocol.TickRate
			}
			if visible == p.StunnedUntil {
				continue
			}
			if !cloned {
				result = append([]protocol.PlayerState(nil), current...)
				cloned = true
			}
			result[j].StunnedUntil = visible
		}
		return result
	}
	s.Players = adjust(s.Players, before.Players)
	s.Ghosts = adjust(s.Ghosts, before.Ghosts)
	return s
}
