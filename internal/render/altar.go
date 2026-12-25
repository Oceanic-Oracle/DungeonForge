package render

import (
	p "dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type altarWindow struct {
	skills   map[p.AbilitySlot]p.SkillID
	state    p.Awakening
	selected int
}

func altarText(en, ru string) string {
	if russian {
		return ru
	}
	return en
}
func passiveTitle(v p.Passive) string {
	if v.ID == "" {
		return altarText("None", "Нет")
	}
	return passiveName(v.ID) + "   " + [...]string{"", "I", "II", "III"}[v.Level]
}

func (r *Renderer) OpenAltar(h p.PlayerState) {
	r.altar = altarWindow{skills: h.Skills, state: *h.Awakening}
}
func (r *Renderer) CloseAltar() { r.altar = altarWindow{} }
func (r *Renderer) AltarOpen(s p.Snapshot, h p.PlayerState) bool {
	if r.altar.state.Offer.Room == "" || r.runID != s.RunID || r.Interaction(s, h) != p.ActionAwaken || *h.Awakening != r.altar.state {
		r.CloseAltar()
		return false
	}
	return true
}
func (r *Renderer) DrawAltar(send func(p.Action)) {
	uiWindow("altar", func() { r.altarContents(send) })
}
func (r *Renderer) altarContents(send func(p.Action)) {
	a := &r.altar
	x, y := int32(rl.GetScreenWidth()/2), int32(rl.GetScreenHeight()/2)-202
	choicePanel(x-374, y, 748, 404, gold)
	centerText(altarText("AWAKENING ALTAR", "АЛТАРЬ ПРОБУЖДЕНИЯ"), x, y+14, 26, gold)
	current := a.state.Current
	centerText(altarText("Current", "Сейчас")+"   /   "+passiveTitle(current), x, y+52, 19, white)
	if current.ID != "" {
		fitDescription(passiveDescription(current), x, y+78, 700, 16, 42)
	} else {
		centerText(altarText("One personal choice per altar", "Один личный выбор у каждого алтаря"), x, y+86, 17, mist)
	}
	for i, v := range a.state.Options {
		left := x - 357 + int32(i)*242
		id := "altar." + string(v.ID)
		lift := motion.lift(id)
		hot := over(left, y+130-lift, 230, 106+lift)
		s := buttonStyle(id, hot, false)
		if uiKeyPressed(rl.KeyOne+int32(i)) || hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			a.selected = i
		}
		tint := uiMix(uiBronze, mist, s.hover)
		if i == a.selected {
			tint = gold
		}
		choicePanel(left, y+130-lift, 230, 106+lift, tint)
		action := altarText("Choose", "Выбрать")
		if current.ID == v.ID {
			action = altarText("Upgrade", "Улучшить")
		} else if current.ID != "" {
			if v.Level > current.Level {
				action = altarText("Replace & upgrade", "Сменить и усилить")
			} else {
				action = altarText("Replace", "Заменить")
			}
		}
		centerText(fmt.Sprintf("%d   /   %s", i+1, action), left+115, y+148-lift, 17, tint)
		rewardLine(passiveTitle(v), left+115, y+189-lift, 216, 20, white)
	}
	selected := a.state.Options[a.selected]
	fitDescription(passiveDescription(selected), x, y+241, 690, 18, 68)
	note := altarText("Free personal choice. Esc saves the offer for later.", "Бесплатный личный выбор. Esc сохранит предложение на потом.")
	if warning := passiveWarning(selected, a.skills); warning != "" {
		note = warning + altarText("   /   Esc to return later", "   /   Esc — вернуться позже")
	}
	rewardLine(note, x, y+314, 690, 17, gold)
	leave := button("altar.close", x-228, y+342, 205, 42, altarText("Esc   Close", "Esc   Закрыть"), false)
	take := button("altar.take", x+23, y+342, 205, 42, altarText("Enter   Confirm", "Enter   Принять"), true)
	if leave {
		r.CloseAltar()
	} else if take || uiKeyPressed(rl.KeyEnter) {
		c := a.state.Offer
		c.ID = selected.ID
		r.CloseAltar()
		send(p.Action{Kind: p.ActionAwaken, Awakening: c})
	}
}
