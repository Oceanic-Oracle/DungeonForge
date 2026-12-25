package view

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"math"
)

// Sample casts and their independent zones on the same buffered clock as
// the rendered actors. In particular teleport is a seam, not a long slide
// through the arena. All copies are render-only and never mutate a packet.
func sampleLich(before, after protocol.Snapshot, out *protocol.Snapshot, alpha float32) {
	a, b := before.Lich, after.Lich
	if a == nil && b == nil {
		return
	}
	t := out.SwarmTick
	if t == 0 {
		t = float64(before.Tick) + float64(alpha)*float64(after.Tick-before.Tick)
	}
	if b == nil {
		// Death or reset: show the old cast only until the recorded death,
		// rather than issuing a new attack from a stale network packet.
		if a != nil {
			for i := range out.Enemies {
				e := &out.Enemies[i]
				if e.ID == a.ID && e.Dead && e.PhaseTick > 0 && t < float64(e.PhaseTick) {
					state := *a
					normalizeLichIntro(&state, t)
					state.Zones = sampleLichZones(a, nil, t, after.Tick)
					out.Lich = &state
					for _, old := range before.Enemies {
						if old.ID == a.ID {
							latest := *e
							*e = old
							if state.Action != protocol.LichIntro && e.State == protocol.Emerging && state.IntroEnd > state.IntroStart && t >= float64(state.IntroEnd) {
								e.State = ""
							}
							if _, _, moving := lichMotionWindow(a); moving {
								stop := protocol.LichState{Start: latest.PhaseTick, Action: protocol.LichRecover}
								e.Position, e.Velocity = sampleLichMovement(a, &stop, old, latest, t, before.Tick, after.Tick)
								e.Aim = e.Position.Add(old.Aim.Sub(old.Position).Normalize())
							}
							break
						}
					}
				}
			}
		}
		if out.Lich != nil {
			state := *out.Lich
			state.Hand, state.Thread = sampleLichBindings(a, nil, before, after, t)
			copyLichHandGroup(&state, a, nil)
			out.Lich = &state
		}
		sampleLichAnchors(before, after, out, t)
		return
	}
	if a == nil || a.ID != b.ID {
		if t < float64(b.Start) {
			out.Lich = nil
		} else {
			state := *b
			state.Zones = sampleLichZones(nil, b, t, after.Tick)
			state.Hand, state.Thread = sampleLichBindings(nil, b, before, after, t)
			copyLichHandGroup(&state, nil, b)
			out.Lich = &state
		}
		sampleLichAnchors(before, after, out, t)
		return
	}
	state := *b
	if t < float64(b.Start) {
		state = *a
	} else if t < float64(after.Tick) && a.Action == b.Action && a.Start == b.Start {
		// Crystal protection and summon membership without a stamped cue
		// are known no earlier than the packet that reports the change.
		state.Immune = a.Immune
		state.Summons = a.Summons
	}
	normalizeLichIntro(&state, t)
	state.Zones = sampleLichZones(a, b, t, after.Tick)
	state.Hand, state.Thread = sampleLichBindings(a, b, before, after, t)
	copyLichHandGroup(&state, a, b)
	samplePrisonCue(&state, a, b, t, before.Tick, after.Tick)
	out.Lich = &state
	sampleLichAnchors(before, after, out, t)

	// Only a stamped teleport is a seam. Continuous glides and the
	// guided thread use their actual packet positions and kinematics.
	for i := range out.Enemies {
		e := &out.Enemies[i]
		if e.ID != b.ID || e.Dead {
			continue
		}
		if state.IntroEnd > state.IntroStart {
			if t < float64(state.IntroEnd) {
				e.State = protocol.Emerging
			} else if e.State == protocol.Emerging {
				e.State = ""
			}
		}
		var old, latest protocol.EnemyState
		foundOld, foundLatest := false, false
		for _, x := range before.Enemies {
			if x.ID == b.ID {
				old, foundOld = x, true
				break
			}
		}
		for _, x := range after.Enemies {
			if x.ID == b.ID {
				latest, foundLatest = x, true
				break
			}
		}
		if !foundOld || !foundLatest {
			break
		}
		e.Position, e.Velocity = sampleLichMovement(a, b, old, latest, t, before.Tick, after.Tick)
		// Body facing is presentation only, not the locked spell's aim.
		// During movement the actor watches the hero rather than facing
		// its travel direction. At cast transitions use a short arc; an
		// ongoing moving action tracks throughout the whole packet.
		from, to := lichFacingSample(a, old), lichFacingSample(b, latest)
		if from.Length() < .001 {
			from = to
		}
		if to.Length() < .001 {
			to = from
		}
		if to.Length() > .001 {
			begin, end := float64(before.Tick), float64(after.Tick)
			if a.Action != b.Action || a.Start != b.Start {
				begin = max(begin, float64(b.Start)-2)
				end = min(end, begin+4)
			} else if b.Action == protocol.LichPrisonCast && b.PrisonLock > before.Tick {
				end = min(end, float64(b.PrisonLock))
			}
			f := float64(alpha)
			if end > begin {
				f = min(1, max(0, (t-begin)/(end-begin)))
			}
			angle := math.Atan2(float64(from.X), float64(from.Y))
			turn := math.Remainder(math.Atan2(float64(to.X), float64(to.Y))-angle, 2*math.Pi)
			angle += f * turn
			e.Aim = e.Position.Add(protocol.Vec2{X: float32(math.Sin(angle)), Y: float32(math.Cos(angle))})
		}

		break
	}
}

// If a packet skipped the entire reveal/idle boundary, the one-time
// appearance must nevertheless finish on IntroEnd. Until the next
// actually reported spell we show neutral guard, never a repeated
// entrance or an invented attack.
func normalizeLichIntro(k *protocol.LichState, t float64) {
	if k.Action == protocol.LichIntro && k.IntroEnd > k.IntroStart && t >= float64(k.IntroEnd) {
		k.Action, k.Start, k.End, k.Contact = protocol.LichIdle, k.IntroEnd, k.IntroEnd+config.LichRevealPause, 0
	}
}

// A movement window is independent of the spell cue. Thread may have
// a visible and attackable anchor while the Lich is still stationary.
func lichMotionWindow(k *protocol.LichState) (start, end uint64, ok bool) {
	if k == nil {
		return
	}
	if k.Action == protocol.LichGlide && k.End > k.Start {
		return k.Start, k.End, true
	}
	if k.Action == protocol.LichThread && k.Thread != nil && k.Thread.End > k.Thread.Active {
		return k.Thread.Active, k.Thread.End, true
	}
	return
}

func lichFacingSample(k *protocol.LichState, e protocol.EnemyState) protocol.Vec2 {
	aim := e.Aim.Sub(e.Position).Normalize()
	if k != nil {
		_, _, moving := lichMotionWindow(k)
		if (moving || k.Action == protocol.LichRecover || k.Action == protocol.LichIdle) && aim.Length() > .001 {
			return aim
		}
		if k.Direction.Length() > .001 {
			return k.Direction.Normalize()
		}
	}
	return aim
}

// Analytic motion is used only when both *actual* packet positions agree
// with the locked glide path. If a body/prop blocked the planned path,
// interpolate confirmed positions instead of predicting through it.
func lichGlideAt(k *protocol.LichState, t float64) (pos, vel protocol.Vec2) {
	d := float64(k.End - k.Start)
	if d <= 0 {
		return k.Origin, protocol.Vec2{}
	}
	u := float32(max(0, min(1, (t-float64(k.Start))/d)))
	delta := k.Target.Sub(k.Origin)
	return k.Origin.Add(delta.Mul(config.LichGlideProgress(t-float64(k.Start), d))), delta.Mul(6 * u * (1 - u) * float32(protocol.TickRate/d))
}

func sampleLichMovement(a, b *protocol.LichState, old, latest protocol.EnemyState, t float64, fromTick, toTick uint64) (position, velocity protocol.Vec2) {
	from, to := float64(fromTick), float64(toTick)
	left, right := old.Position, latest.Position
	v0, v1 := old.Velocity, latest.Velocity
	if left == right {
		return left, protocol.Vec2{}
	}
	// Never interpolate the displacement caused by teleport, even
	// when its exact contact packet was skipped. A new motion origin
	// can also confirm the old destination, before a following glide.
	teleAt := uint64(0)
	teleTarget := right
	if (b.Action == protocol.LichTeleport || b.LastAction == protocol.LichTeleport) && b.Contact >= fromTick && b.Contact <= toTick && b.Contact != 0 {
		teleAt = b.Contact
		if b.Target.Distance(right) < .05 {
			teleTarget = b.Target
		}
	} else if a.Action == protocol.LichTeleport && a.End >= fromTick && a.End <= toTick && (right.Distance(a.Target) < .05 || b.Origin.Distance(a.Target) < .05 && b.Start >= a.End) {
		teleAt, teleTarget = a.End, a.Target
	}
	if teleAt != 0 {
		if t < float64(teleAt) {
			return left, protocol.Vec2{}
		}
		if _, _, moving := lichMotionWindow(b); !moving {
			return right, protocol.Vec2{}
		}
		left, from, v0 = teleTarget, float64(teleAt), protocol.Vec2{}
	}
	a0, a1, am := lichMotionWindow(a)
	b0, b1, bm := lichMotionWindow(b)
	if teleAt == 0 && !am && bm && b.Start >= fromTick && left.Distance(b.Origin) > .05 {
		// With the entire relocation packet missing, the subsequent
		// cast's origin is the first confirmed new anchor. Do not lerp
		// that unknown displacement into a real short glide.
		if t < float64(b.Start) {
			return left, protocol.Vec2{}
		}
		left, from, v0 = b.Origin, float64(b.Start), protocol.Vec2{}
	}
	if !am && !bm {
		// No known moving action. The next packet may have missed an
		// entire teleport cue: retain the last confirmed stationary
		// anchor until the next confirmed pose, not a fictional glide.
		if t < to {
			return left, protocol.Vec2{}
		}
		return right, protocol.Vec2{}
	}
	var g *protocol.LichState
	if a.Action == protocol.LichGlide && (!bm || a.Start == b.Start) {
		g = a
	}
	if b.Action == protocol.LichGlide && (!am || a.Start == b.Start || teleAt != 0) {
		g = b
	}
	if g != nil {
		p0, _ := lichGlideAt(g, from)
		p1, _ := lichGlideAt(g, to)
		if p0.Distance(left) < .002 && p1.Distance(right) < .002 {
			return lichGlideAt(g, t)
		}
	}
	if !am && bm {
		from = max(from, float64(b0))
		v0 = protocol.Vec2{}
	}
	if am && !bm {
		stop := a1
		if b.Start >= fromTick {
			stop = min(stop, b.Start)
		}
		to = min(to, float64(stop))
		v1 = protocol.Vec2{}
	}
	if am && bm && a.Start == b.Start {
		if uint64(from) < a0 {
			from = float64(a0)
			v0 = protocol.Vec2{}
		}
		if uint64(to) > b1 {
			to = float64(b1)
			v1 = protocol.Vec2{}
		}
	}
	if t <= from {
		return left, v0
	}
	if t >= to || to <= from {
		return right, v1
	}
	f := float32((t - from) / (to - from))
	return lerp(left, right, f), lerp(v0, v1, f)
}

func sampleLichBindings(a, b *protocol.LichState, before, after protocol.Snapshot, t float64) (hand *protocol.LichHandState, thread *protocol.LichThreadState) {
	// A phase threshold or an explicit recovery cancels old bindings
	// on its own tick, not on the earlier packet reception time.
	cut := float64(after.Tick)
	if a != nil && b != nil && b.Phase != a.Phase && b.PhaseStart > 0 {
		cut = min(cut, float64(b.PhaseStart))
	}
	if b != nil && b.Hand != nil && t >= float64(b.Hand.Start) && t < float64(b.Hand.End) {
		x := *b.Hand
		hand = &x
	} else if a != nil && a.Hand != nil && t >= float64(a.Hand.Start) && t < float64(a.Hand.End) && t < cut {
		stop := cut
		if b != nil && b.Start > a.Hand.Start && b.Start < a.Hand.Release && b.Action != protocol.LichGrasp {
			stop = min(stop, float64(b.Start))
		}
		if t < stop {
			x := *a.Hand
			hand = &x
		}
	}
	if b != nil && b.Thread != nil && t >= float64(b.Thread.Start) && t < float64(b.Thread.End) {
		x := *b.Thread
		thread = &x
	} else if a != nil && a.Thread != nil && t >= float64(a.Thread.Start) && t < float64(a.Thread.End) && t < cut {
		stop := cut
		if b != nil && b.Start > a.Thread.Start && b.Action != protocol.LichThread {
			stop = min(stop, float64(b.Start))
		}
		foundLatest := false
		for _, e := range after.Enemies {
			if e.ID == a.Thread.Anchor {
				foundLatest = true
			}
			if e.ID == a.Thread.Anchor && e.Dead && e.PhaseTick > 0 {
				stop = min(stop, float64(e.PhaseTick))
			}
		}
		if !foundLatest {
			// The simulation removes a shattered anchor immediately.
			// When its lethal hit is in this packet, retain the original
			// living mesh until that actual fractional contact. A mere
			// nonlethal hit before natural expiry cannot hide it early.
			var hp, damage float32
			var last float64
			for _, e := range before.Enemies {
				if e.ID == a.Thread.Anchor && !e.Dead {
					hp = e.HP
					break
				}
			}
			for _, h := range after.Hits {
				when := float64(h.Tick) - float64(max(0, min(1, h.BossLead)))
				if h.TargetID == a.Thread.Anchor && when > float64(before.Tick) {
					damage += h.Damage
					last = max(last, when)
				}
			}
			if hp > 0 && damage >= hp-.0001 {
				stop = min(stop, last)
			}
		}
		if t < stop {
			x := *a.Thread
			thread = &x
		}
	}
	if thread != nil {
		for _, e := range after.Enemies {
			if e.ID == thread.Anchor && e.Dead && e.PhaseTick > 0 && t >= float64(e.PhaseTick) {
				thread = nil
				break
			}
		}
	}
	return
}

// The anchor is an actual attackable entity from the warning's Start,
// not just from the dangerous beam's Active tick. Restore a real old
// anchor for the buffered frames before its stamped destruction, and
// hide newly spawned/current anchor meshes before their creation tick.
func sampleLichAnchors(before, after protocol.Snapshot, out *protocol.Snapshot, t float64) {
	id := protocol.EntityID(0)
	if out.Lich != nil && out.Lich.Thread != nil {
		id = out.Lich.Thread.Anchor
	}
	if id == 0 {
		hasAnchor := false
		for _, e := range out.Enemies {
			if e.Kind == protocol.LichAnchor {
				hasAnchor = true
				break
			}
		}
		if !hasAnchor {
			return
		}
	}
	var enemies []protocol.EnemyState
	found := false
	for _, e := range out.Enemies {
		if e.Kind != protocol.LichAnchor {
			enemies = append(enemies, e)
			continue
		}
		if e.ID != id || id == 0 {
			continue
		}
		if !e.Dead {
			enemies = append(enemies, e)
			found = true
			continue
		}
		// When the later packet already marks death, the old live
		// entity remains visible until its actual server death tick.
		if e.PhaseTick > 0 && t >= float64(e.PhaseTick) {
			found = true
		}
	}
	if id != 0 && !found {
		for _, e := range before.Enemies {
			if e.Kind == protocol.LichAnchor && e.ID == id && !e.Dead {
				enemies = append(enemies, e)
				break
			}
		}
	}
	out.Enemies = enemies
}

// A zone can outlive a cast or even several casts; don't lose its last
// frames at a packet boundary, and don't show a newly announced zone early.
func sampleLichZones(before, after *protocol.LichState, t float64, packetTick uint64) []protocol.LichZone {
	var zones []protocol.LichZone
	appendZone := func(z protocol.LichZone, previous bool) {
		if t < float64(z.Start) || z.End > 0 && t >= float64(z.End) {
			return
		}
		for _, other := range zones {
			if other.Kind == z.Kind && other.Start == z.Start && (other.Position == z.Position || z.Kind == protocol.LichPrisonCast) {
				return
			}
		}
		// A removed zone is authoritative at the next packet (or sooner
		// if the new cast starts before its old expiry). A finite zone
		// naturally expiring between frames still reaches its own End.
		if previous && after != nil {
			remove := packetTick
			if (z.End == 0 || z.End > packetTick) && before != nil && after.Start > before.Start {
				remove = min(remove, after.Start)
			}
			if t >= float64(remove) {
				return
			}
		}
		zones = append(zones, z)
	}
	if after != nil {
		for _, z := range after.Zones {
			appendZone(z, false)
		}
	}
	if before != nil {
		for _, z := range before.Zones {
			appendZone(z, true)
		}
	}
	return zones
}
