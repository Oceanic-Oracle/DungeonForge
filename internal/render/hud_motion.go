package render

import (
	"image/color"
	"time"

	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	healTime  = 180 * time.Millisecond
	lossDelay = 85 * time.Millisecond
	lossTime  = 260 * time.Millisecond
	readyTime = 350 * time.Millisecond
	rankTime  = 520 * time.Millisecond
	relicTime = 3 * time.Second
)

type healthMotion struct {
	fill, loss transition
	maximum    float32
}

func (b *healthMotion) update(hp, maximum float32, now time.Time, instant bool) {
	hp = max(0, min(hp, maximum))
	if instant || b.maximum != maximum {
		*b = healthMotion{maximum: maximum, fill: transition{to: hp}}
		return
	}
	// A snapshot can include both damage and healing. Only the net change
	// affects the bar. Never count floating damage numbers a second time.
	prev := b.fill.to
	if hp == prev {
		return
	}
	current := b.fill.at(now)
	if hp < prev {
		b.loss = transition{max(prev, b.loss.at(now)), hp, now.Add(lossDelay), lossTime}
		current = min(current, hp)
	}
	b.fill = transition{current, hp, now, healTime}
}

type hudIdentity struct {
	run, epoch      uint64
	local, watching p.EntityID
	class           p.ClassID
	dead            bool
}

type hudMotion struct {
	hero      hudIdentity
	hp        healthMotion
	slots     [5]readyMotion
	passive   p.Passive
	rankStart time.Time
	history   int
	drop      p.RelicDrop
	received  time.Time
}

func (f *hudMotion) observe(s p.Snapshot, local p.PlayerState, m *uiMotion) {
	target := spectator(s, local)
	key := hudIdentity{s.RunID, s.Training.Epoch, local.ID, target.ID, target.Class, local.Dead}
	first := key != f.hero || local.ID == 0
	if first {
		*f = hudMotion{hero: key}
	}
	instant := first || m.instant()
	f.hp.update(target.Resources.HP, target.Resources.MaxHP, m.now, instant)
	var v p.Passive
	if local.Awakening != nil {
		v = local.Awakening.Current
	}
	if instant || v.ID != f.passive.ID || v.Level < f.passive.Level {
		f.rankStart = time.Time{}
	} else if v.ID != "" && v.Level > f.passive.Level {
		f.rankStart = m.now
	}
	f.passive = v
	if instant || local.Dead || s.WaitingHost != 0 || s.Defeat || s.Victory {
		f.slots = [5]readyMotion{}
	}
	// The server appends to History on claim or upgrade. Nearby, revisions
	// and LastTick alone do not prove a new acquisition on this connection.
	n := 0
	if v := local.Relics; v != nil {
		n = len(v.History)
		if !first && !m.unfocused && n > f.history {
			f.drop, f.received = v.History[n-1], m.now
		}
	}
	if n < f.history || m.unfocused {
		f.received = time.Time{}
	}
	f.history = n
}

func (f *hudMotion) healthBar(h p.PlayerState, x, y, w, height int32, tint color.RGBA) {
	hp, maximum := h.Resources.HP, h.Resources.MaxHP
	if h.ID != f.hero.watching || maximum <= 0 || f.hp.maximum != maximum {
		bar(x, y, w, height, hp, maximum, tint)
		return
	}
	fill := f.hp.fill.at(motion.now)
	bar(x, y, w, height, fill, maximum, tint)
	if loss := f.hp.loss.at(motion.now); loss > fill {
		left := int32(float32(w-4) * (fill / maximum))
		right := int32(float32(w-4) * (loss / maximum))
		if right > left {
			// Keep white HP digits legible when the loss extends under them.
			rl.DrawRectangle(x+2+left, y+2, right-left, height-4, rgb(0x995329))
			rl.DrawRectangle(x+2+left, y+2, right-left, 1, rgb(0xefad66))
		}
	}
}

type readyMotion struct {
	skill   p.SkillID
	cooling bool
	start   time.Time
}

func (r *readyMotion) update(id p.SkillID, item hotbarItem, m *uiMotion) float32 {
	if m.instant() || id != r.skill || item.icon < 0 || item.cooldown > 0 {
		*r = readyMotion{skill: id, cooling: !m.instant() && item.icon >= 0 && item.cooldown > 0}
	} else if item.blocked != "" {
		r.start = time.Time{}
	} else if r.cooling {
		r.cooling, r.start = false, m.now
	}
	return hudProgress(r.start, readyTime, m.now)
}

func hudProgress(start time.Time, duration time.Duration, now time.Time) float32 {
	if start.IsZero() {
		return 1
	}
	return min(1, max(0, float32(now.Sub(start))/float32(duration)))
}

func (m *uiMotion) hotbarHintAlpha(id string) float32 {
	if !m.hint(id) {
		return 0
	}
	if m.instant() {
		return 1
	}
	return hudProgress(m.since.Add(tooltipDelay), hoverIn, m.now)
}

func drawReady(mid, y int32, u float32) {
	if u >= 1 {
		return
	}
	// Sweep across the emblem only, clear of the key, title and cost.
	x := mid - 24 + int32(48*u)
	for i := int32(-6); i <= 6; i++ {
		a := (1 - float32(max(i, -i))/7) * u * (1 - u) * 2
		rl.DrawLine(x+i-5, y+47, x+i+5, y+18, rl.Fade(rl.White, a))
	}
}

func (f *hudMotion) relicAlpha(m *uiMotion) float32 {
	age := m.now.Sub(f.received)
	if f.received.IsZero() || age < 0 || age >= relicTime {
		return 0
	}
	if m.instant() {
		return 1
	}
	return min(1, float32(age)/float32(hoverIn), float32(relicTime-age)/float32(windowIn))
}
