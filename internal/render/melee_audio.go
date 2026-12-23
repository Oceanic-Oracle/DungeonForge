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
		case p.BoneRat:
			return fleshSound
		}
		break
	}
	return boneSound
}

// The first packet after joining or reinstalling the map is history.
func (m *meleeTimeline) join(s p.Snapshot) {
	*m = meleeTimeline{ready: true, tick: s.Tick}
	for _, hit := range s.Hits {
		m.lastHit = max(m.lastHit, hit.ID)
	}
}

// Sample the authoritative attack clock before the visual contact pause.
// One snapshot can contain several swings and 18 ticks of retained hits.
func (m *meleeTimeline) observe(s p.Snapshot, listener, right p.Vec2, play func(meleeCue)) {
	if !m.ready || s.Tick <= m.tick {
		return
	}
	emit := func(kind meleeSound, id uint64, pos p.Vec2, gain float32) {
		dir := pos.Sub(listener)
		falloff := 1 - dir.Length()/meleeRange
		if falloff <= 0 {
			return
		}
		// Mix adjacent event IDs as well as IDs spaced by a regular combo.
		seed := (id ^ (id >> 16)) * 0x9e3779b97f4a7c15
		gain *= falloff * (.88 + .12*float32(seed>>56)/255)
		play(meleeCue{kind, int(seed>>55) & 1, gain, ratPan(right, dir)})
	}
	for _, h := range s.Players {
		if h.Class != p.Guardian || h.Dead || !h.AttackPending || h.SwordStep == 0 || h.AttackDuration <= 0 {
			continue
		}
		// A miss has no hit ID. Owner and attack start identify the swing.
		elapsed := int64(math.Round(float64((h.AttackDuration - h.AttackStateLeft) * p.TickRate)))
		start := int64(s.Tick) - elapsed
		impact := start + int64(math.Ceil(float64(h.AttackDuration*.6*p.TickRate)-.0001))
		cue := max(start, impact-4)
		if int64(m.tick) < cue && int64(s.Tick) >= cue && int64(s.Tick) < impact {
			emit(swingSound, uint64(start)^uint64(h.ID), h.Position, .35)
		}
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
		gain := float32(.48)
		if c.Kill {
			gain = .56
		}
		if mask != 0 {
			gain *= .6
		} else if c.Step == 3 {
			emit(thirdSound, uint64(hit.ID), hit.Position, .44)
		}
		emit(kind, uint64(hit.ID), hit.Position, gain)
	}
	m.tick = s.Tick
}
