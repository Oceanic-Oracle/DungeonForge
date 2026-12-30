package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (r *Renderer) Interaction(s p.Snapshot, h p.PlayerState) p.ActionKind {
	kind := interactionCandidate(s, h)
	if kind == p.ActionFountain && h.SpringExhausted {
		// Still show the explanation, but pressing Interact must not freeze
		// movement while waiting for an offer that cannot exist.
		return ""
	}
	return kind
}

func interactionCandidate(s p.Snapshot, h p.PlayerState) p.ActionKind {
	if s.Defeat || s.Victory || s.WaitingHost != 0 || h.Dead || h.StunnedUntil > frameTime(s) || h.Conditions.Until(p.Fear) > frameTime(s) || h.Offer.Token != 0 || h.Relics != nil && h.Relics.Locked {
		return ""
	}
	if h.Relics != nil && h.Relics.OfferToken != 0 {
		return p.ActionClaim
	}
	if s.Lure != nil && h.RoomID == s.Lure.Room && h.Position.Distance(s.Lure.Position) <= config.InteractionRange {
		return p.ActionInspect
	}
	if NearCurse(s, h) {
		if h.Deal.Token != 0 {
			return p.ActionDeal
		}
		return ""
	}
	for _, room := range s.Rooms {
		if room.State == dungeon.RoomActive {
			return ""
		}
	}
	if h.Awakening != nil && h.Awakening.Offer.Room != "" {
		return p.ActionAwaken
	}
	if h.CanOpenCrypt {
		return p.ActionOpenCrypt
	}
	if h.Portal > 0 {
		return p.ActionPortal
	}
	for _, f := range s.Fountains {
		if h.Position.Distance(f.Position) <= config.InteractionRange && !h.Used[f.ID] && f.Active {
			return p.ActionFountain
		}
	}
	return ""
}
func (r *Renderer) interactionHint(s p.Snapshot, h p.PlayerState) {
	kind := interactionCandidate(s, h)
	if kind == "" {
		return
	}
	if kind == p.ActionFountain && h.SpringExhausted {
		x, y := int32(rl.GetScreenWidth()/2), effectsTop(s, h)-49
		panel(x-186, y, 372, 38, uiBronze)
		caption(altarText("Win a battle to awaken this fountain", "Выиграйте бой, чтобы пробудить фонтан"), x, y+9, 352, 17, white)
		return
	}
	a := motion.control("interaction."+string(kind), true, false, false).hover
	hudFade(a, func() { drawInteractionHint(kind, effectsTop(s, h)) })
}

func drawInteractionHint(kind p.ActionKind, top int32) {
	x, y := int32(rl.GetScreenWidth()/2), top-49
	label, accent := "Choose reward", rgb(0x7edbff)
	if kind == p.ActionPortal {
		label, accent = altarText("Choose destination", "Выбрать портал"), rgb(0x9fe5ff)
	} else if kind == p.ActionOpenCrypt {
		label, accent = altarText("Open crypt", "Открыть крипту"), gold
	} else if kind == p.ActionAwaken {
		label, accent = altarText("Awaken", "Пробуждение"), gold
	} else if kind == p.ActionClaim || kind == p.ActionInspect {
		label, accent = "Open chest", gold
	} else if kind == p.ActionDeal {
		label, accent = "Inspect deal", rgb(0xdcacf9)
	}
	panel(x-143, y, 286, 38, accent)
	key := bindPrimary(config.BindInteract)
	keyW := max(int32(29), min(int32(105), textWidth(key, 16)+12))
	panel(x-134, y+5, keyW, 28, accent)
	caption(key, x-134+keyW/2, y+8, keyW-3, 17, accent)
	labelLeft, labelRight := x-134+keyW+8, x+96
	caption(Text(label), (labelLeft+labelRight)/2, y+8, labelRight-labelLeft, 19, white)
	x += 119
	y += 19
	switch kind {
	case p.ActionOpenCrypt:
		cryptKeyIcon(x, y, gold)
	case p.ActionPortal:
		rl.DrawCircleLines(x, y, 10, accent)
		rl.DrawCircleLines(x, y, 6, accent)
	case p.ActionClaim, p.ActionInspect:
		rl.DrawRectangle(x-10, y-7, 20, 15, accent)
		rl.DrawRectangle(x-10, y-2, 20, 2, ink)
		rl.DrawRectangle(x-2, y-2, 4, 6, ink)
	case p.ActionDeal:
		rl.DrawPoly(rl.NewVector2(float32(x), float32(y)), 4, 10, 0, accent)
		rl.DrawCircle(x, y, 4, ink)
	default:
		rl.DrawRectangle(x-9, y-3, 18, 6, accent)
		rl.DrawRectangle(x-3, y-9, 6, 18, accent)
	}
}
