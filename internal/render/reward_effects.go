package render

import (
	"image/color"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Tokens are derived from the seed. Keep the ledger for the current run
// across map installations, but never carry it into a replay of that seed.
type rewardKey struct {
	name  string // the simulation restores by name and assigns a new EntityID
	class p.ClassID
	token uint64
	deal  bool
}

type rewardEffects struct {
	run, epoch uint64
	seen       map[rewardKey]bool
	active     rewardKey
	start      time.Time
	reveal     rewardReveal

	player  p.EntityID
	offer   p.Offer
	history int
	deal    p.Deal
	flight  rewardFlight
}

func (f *rewardEffects) resetWindow() {
	*f = rewardEffects{run: f.run, epoch: f.epoch, seen: f.seen}
}

func (f *rewardEffects) observe(s p.Snapshot, h p.PlayerState, cards, deal bool, m *uiMotion) {
	if f.run != s.RunID || f.epoch != s.Training.Epoch {
		*f = rewardEffects{run: s.RunID, epoch: s.Training.Epoch}
	}
	if f.player != h.ID {
		f.resetWindow()
		f.player = h.ID
	}
	if m.instant() {
		f.flight = rewardFlight{}
	} else {
		f.confirm(h, m.now)
	}
	f.offer, f.history = h.Offer, len(h.RewardHistory)
	f.deal = h.Deal

	key := rewardKey{name: h.Name, class: h.Class}
	switch {
	case cards:
		key.token = h.Offer.Token
	case deal && epicAvailable(h):
		key.deal, key.token = true, h.Deal.Token
	}
	if key != f.active || m.instant() {
		f.active, f.start = key, m.now.Add(-time.Duration(legendReveal*1000)*time.Millisecond)
		if key.token != 0 && !f.seen[key] {
			if f.seen == nil {
				f.seen = make(map[rewardKey]bool)
			}
			f.seen[key] = true
			if !m.instant() {
				f.start = m.now
				if key.deal {
					f.start = f.start.Add(dealDelay)
				}
			}
		}
	}
	f.reveal = rewardReveal{}
	if key.token != 0 && !m.instant() {
		f.reveal.live = true
		f.reveal.age = max(0, float32(m.now.Sub(f.start).Seconds()))
	}
}

// Use the personal snapshot, never the click or the public level-up event.
// A refused action keeps the offer open. An expired offer grants nothing.
func (f *rewardEffects) confirm(h p.PlayerState, now time.Time) {
	if f.deal.Token != 0 && h.Deal.Accepted && h.Deal.Upgrade == f.deal.Upgrade {
		f.launch(h, p.Reward{Upgrade: h.Deal.Upgrade}, -1, now)
	}
	if f.offer.Fountain == p.StartingLoadout && f.offer.Token != 0 && h.Offer.Token == 0 {
		for i, o := range f.offer.Choices {
			for _, equipped := range h.Skills {
				if o.Skill != "" && o.Skill == equipped {
					f.launch(h, o, i, now)
					return
				}
			}
		}
	}
	if f.offer.Token == 0 || h.Offer.Token == f.offer.Token || !h.Used[f.offer.Fountain] || len(h.RewardHistory) != f.history+1 {
		return
	}
	chosen := h.RewardHistory[f.history]
	for i, o := range f.offer.Choices {
		if o == chosen {
			f.launch(h, o, i, now)
			return
		}
	}
}

type rewardFlight struct {
	start      time.Time
	card, slot int // -1 is the epic deal, slots follow hotbar order
	tint       color.RGBA
}

func (f *rewardEffects) launch(h p.PlayerState, o p.Reward, card int, now time.Time) {
	id, rarity := o.Skill, config.Classes[h.Class].Abilities[o.Skill].Rarity
	if id == "" {
		if !h.Upgrades[o.Upgrade] {
			return // resource and health rewards have no ability target
		}
		id, rarity = o.Upgrade.Ability, o.Upgrade.Rarity
	}
	slot := -1
	switch id {
	case p.Dash:
		slot = 0
	case p.BasicAttack:
		slot = 1
	default:
		for i, key := range skillSlots {
			if h.Skills[key] == id {
				slot = i + 2
				break
			}
		}
	}
	if slot >= 0 {
		f.flight = rewardFlight{now, card, slot, rewardEdge(rarity)}
	}
}

func (f rewardFlight) draw(now time.Time) {
	if f.start.IsZero() {
		return
	}
	t := float32(now.Sub(f.start).Seconds())
	if t < 0 || t >= .68 {
		return
	}
	x, y, _ := currentRewardLayout().card(f.card)
	y += 54
	if f.card < 0 {
		l := layoutDeal(int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight()))
		x, y = l.margin+l.card/2, l.top+65
	}
	from := rl.NewVector2(float32(x), float32(y))
	b := screenHotbar().slots[f.slot]
	to := rl.NewVector2(b.X+b.Width/2, b.Y+32)
	for i := range 12 {
		u := (t - float32(i)*.014) / .50
		if u < 0 || u >= 1 {
			continue
		}
		path := func(v float32) rl.Vector2 {
			q := rl.Vector2Lerp(from, to, v*v*(3-2*v))
			arc := 4 * v * (1 - v)
			q.X += arc * (float32(i%5) - 2) * 18
			q.Y -= arc * (32 + float32(i%3)*15)
			return q
		}
		head := path(u)
		a := min(1, (1-u)*7)
		rl.DrawLineEx(path(max(0, u-.05)), head, 2, rl.Fade(f.tint, .68*a))
		rl.DrawCircleV(head, 4, rl.Fade(f.tint, .48*a))
		rl.DrawPoly(head, 4, 2.4, 0, rl.Fade(white, a))
	}
}
