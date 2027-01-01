package render

import (
	"math"
	"math/bits"

	p "dungeonforge/internal/protocol"
)

type meleeSound uint8

const meleeRange = 16

const (
	swingSound meleeSound = iota
	boneSound
	metalSound
	fleshSound
	thirdSound
	guardianAirSound
	guardianHeavyAirSound
	meleeSounds
)

type meleeCue struct {
	kind      meleeSound
	variant   int
	gain, pan float32
}

type meleeTimeline struct {
	ready   bool
	tick    uint64
	lastHit p.EntityID
	swings  map[p.EntityID]swordAirEvent
}

func contactSound(s p.Snapshot, hit p.HitEffect) meleeSound {
	if hit.Low {
		return fleshSound
	}
	for _, e := range s.Enemies {
		if e.ID != hit.TargetID {
			continue
		}
		switch e.Kind {
		case p.SkeletonWarrior, p.Morgrave:
			return metalSound
		case p.CaveSpider, p.BoneRat:
			return fleshSound
		}
		break
	}
	return boneSound
}

// A swing is identified by its authoritative start tick and combo step.
// This also works for a miss: no impact or damage packet is needed.
type swordAirEvent struct {
	start int64
	step  uint8
}

func guardianAirClock(h p.PlayerState, tick uint64) (event swordAirEvent, cue, contact float64, ok bool) {
	if h.Class != p.Guardian || h.Dead || !h.AttackPending || h.SwordStep < 1 || h.SwordStep > 3 || h.AttackDuration <= 0 {
		return event, 0, 0, false
	}
	elapsed := int64(math.Round(float64((h.AttackDuration - h.AttackStateLeft) * p.TickRate)))
	event = swordAirEvent{int64(tick) - elapsed, h.SwordStep}
	contact = float64(event.start) + math.Ceil(float64(h.AttackDuration*.6*p.TickRate)-.0001)
	// The two ordinary air sounds peak at about 60–70 ms. The broad
	// third cut has a 90 ms swell. Start them early enough for the audible
	// apex to coincide with the rapidly moving blade, not with wind-up.
	lead := 2.0
	if h.SwordStep == 3 {
		lead = 2.7
	}
	cue = max(float64(event.start), contact-lead)
	return event, cue, contact, true
}

func meleeRenderClock(s p.Snapshot) float64 {
	return float64(s.Tick) + float64(s.FrameOffset)*p.TickRate
}

// The first packet after joining or reinstalling the map is history.
func (m *meleeTimeline) join(s p.Snapshot) {
	*m = meleeTimeline{ready: true, tick: s.Tick}
	for _, hit := range s.Hits {
		m.lastHit = max(m.lastHit, hit.ID)
	}
	for _, h := range s.Players {
		e, cue, _, ok := guardianAirClock(h, s.Tick)
		if ok && meleeRenderClock(s)+.0001 >= cue {
			m.rememberAir(h.ID, e)
		}
	}
}

func (m *meleeTimeline) rememberAir(id p.EntityID, event swordAirEvent) {
	if m.swings == nil {
		m.swings = make(map[p.EntityID]swordAirEvent)
	}
	m.swings[id] = event
}

func meleeVariation(id uint64) (variant int, gain float32) {
	// Mix adjacent event IDs as well as IDs spaced by a regular combo.
	seed := (id ^ (id >> 16)) * 0x9e3779b97f4a7c15
	return int(seed>>55) & 1, .88 + .12*float32(seed>>56)/255
}

// Sample the authoritative attack clock before the visual contact pause.
// One snapshot can contain several swings and 18 ticks of retained hits.
func (m *meleeTimeline) observe(s p.Snapshot, listener, right p.Vec2, play func(meleeCue)) {
	if !m.ready || s.Tick < m.tick {
		return
	}
	emit := func(kind meleeSound, variant int, pos p.Vec2, gain float32) {
		dir := pos.Sub(listener)
		falloff := 1 - dir.Length()/meleeRange
		if falloff <= 0 {
			return
		}
		play(meleeCue{kind, variant, gain * falloff, ratPan(right, dir)})
	}
	// Evaluate air on the render clock, even between 15 Hz packets. An
	// event key prevents shadow passes, duplicate snapshots and repeated
	// frames from triggering the same audible swing again.
	for _, h := range s.Players {
		event, cue, contact, ok := guardianAirClock(h, s.Tick)
		prev := m.swings[h.ID]
		if !ok || prev == event || meleeRenderClock(s)+.0001 < cue {
			continue
		}
		m.rememberAir(h.ID, event)
		// If a packet skipped the release window, play the rush on the
		// first sufficiently recent frame rather than silently dropping it.
		// Never play a stale whoosh during a later guard/recovery pose.
		if meleeRenderClock(s) > contact+2+.0001 {
			continue
		}
		kind, gain := guardianAirSound, float32(.52)
		if event.step == 3 {
			kind, gain = guardianHeavyAirSound, .56
		}
		variant, level := meleeVariation(uint64(event.start) ^ uint64(h.ID))
		if event.step == 2 && prev.step == 1 {
			// The return stroke should sound different even at a fixed cadence.
			first, _ := meleeVariation(uint64(prev.start) ^ uint64(h.ID))
			variant = 1 - first
		}
		emit(kind, variant, h.Position, gain*level)
	}
	if s.Tick == m.tick {
		return
	}

	// All targets of one cut are resolved on the same server tick.
	type cut struct {
		owner p.EntityID
		tick  uint64
	}
	heard := make(map[cut]uint8)
	previousID := m.lastHit
	for _, hit := range s.Hits {
		c := hit.Sword
		if c == nil || hit.ID <= previousID || hit.Tick > s.Tick {
			continue
		}
		m.lastHit = max(m.lastHit, hit.ID)
		if hit.Tick <= m.tick || s.Tick-hit.Tick > 2*p.SnapshotEvery || hit.Position.Distance(listener) >= meleeRange {
			continue
		}
		key := cut{c.Owner, hit.Tick}
		mask := heard[key]
		if bits.OnesCount8(mask) >= 2 {
			continue
		}
		kind := contactSound(s, hit)
		if mask&(1<<kind) != 0 {
			continue
		}
		heard[key] |= 1 << kind
		variant, level := meleeVariation(uint64(hit.ID))
		gain := float32(.48)
		if c.Kill {
			gain = .56
		}
		if mask != 0 {
			gain *= .6
		} else if c.Step == 3 {
			emit(thirdSound, variant, hit.Position, .44*level)
		}
		emit(kind, variant, hit.Position, gain*level)
	}
	m.tick = s.Tick
}
