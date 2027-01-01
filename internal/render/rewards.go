package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
	"strconv"
	"strings"
)

var skillIcon = map[protocol.SkillID]int{
	protocol.Cleave: 4, protocol.Aegis: 0, protocol.Shout: 1, protocol.Avatar: 2,
	protocol.PowerShot: 0, protocol.Snare: 1, protocol.Rain: 2, protocol.Hunters: 4,
	protocol.Heal: 0, protocol.HolyFire: 1, protocol.Wave: 4, protocol.Sanctuary: 2,
}

func skillCost(a config.Ability) string {
	if a.Heavy > 0 {
		return Text("1 heavy cell")
	}
	if a.Ordinary > 0 {
		return Text("1 ordinary cell")
	}
	return fmt.Sprintf(Text("%.0f mana"), a.Mana)
}
func skillDetails(a config.Ability) string {
	// Preserve short fractional cooldowns of the expanded skills without displaying float noise.
	seconds := strconv.FormatFloat(math.Round(float64(a.Cooldown)*100)/100, 'f', -1, 64)
	return fmt.Sprintf(altarText("%s / %s / CD %s s", "%s / %s / КД %s с"), Text(a.Rarity), skillCost(a), seconds)
}

type rewardSelection struct {
	token  uint64
	choice int
	slot   protocol.AbilitySlot
	opened [3]bool
}

var skillSlots = [...]protocol.AbilitySlot{protocol.SlotQ, protocol.SlotE, protocol.SlotR}

type rewardLayout struct{ cx, cy, width int32 }

func currentRewardLayout() rewardLayout {
	cx, cy := int32(rl.GetScreenWidth()/2), int32(rl.GetScreenHeight()/2)
	return rewardLayout{cx, cy, min(900, 2*cx-32)}
}

func (l rewardLayout) card(i int) (x, y, w int32) {
	w = (l.width - 60) / 3
	return l.cx + (int32(i)-1)*(w+14), l.cy - 127, w
}

type rewardCard struct {
	id         string
	x, y, w, h int32
}

func (l rewardLayout) animatedCard(token uint64, slots bool, i int) rewardCard {
	id := fmt.Sprint("reward.", token, ".", slots, ".", i)
	x, y, w := l.card(i)
	lift := motion.lift(id)
	return rewardCard{id, x, y - lift, w, 268 + lift}
}

func (c rewardCard) contains(mx, my float32) bool {
	dx, dy := mx-float32(c.x), my-float32(c.y)
	return dx >= -float32(c.w/2) && dx < float32(c.w-c.w/2) && dy >= 0 && dy < float32(c.h) || dx >= -19 && dx < 19 && dy >= -14 && dy < 18
}

func (c rewardCard) hot() bool {
	mouse := rl.GetMousePosition()
	return !motion.unfocused && c.contains(mouse.X, mouse.Y)
}

func (l rewardLayout) overBack(confirm bool) bool {
	y := l.cy + 147
	if confirm {
		y = l.cy + 65
	}
	return over(l.cx-185, y, 370, 34)
}

func (l rewardLayout) overConfirm() bool {
	return over(l.cx-132, l.cy+11, 264, 42)
}

func (r *Renderer) CancelReward(p protocol.PlayerState) bool {
	if p.Offer.Token == 0 || r.reward.choice == 0 {
		return false
	}
	r.reward = rewardSelection{}
	return true
}

// Input runs before Draw. Use the last displayed frame so even a click
// on the last sealed frame cannot commit an unseen reward.
func (r *Renderer) openSealedCard(p protocol.PlayerState, i int) bool {
	if r.reward.opened[i] || motion.instant() {
		return false
	}
	o := p.Offer.Choices[i]
	rarity := o.Upgrade.Rarity
	if o.Skill != "" {
		rarity = config.Classes[p.Class].Abilities[o.Skill].Rarity
	}
	reveal := r.rewardFX.reveal
	if r.rewardFX.active.token != p.Offer.Token || r.rewardFX.active.deal {
		reveal = rewardReveal{live: true}
	}
	if reveal.faceProgress(rarity) >= 1 {
		return false
	}
	r.reward.opened[i] = true
	return true
}

func (r *Renderer) RewardInput(p protocol.PlayerState) (protocol.AbilitySlot, int) {
	s := &r.reward
	if s.token != p.Offer.Token {
		*s = rewardSelection{token: p.Offer.Token}
	}
	layout := currentRewardLayout()
	click := rl.IsMouseButtonPressed(rl.MouseButtonLeft)
	if rl.IsKeyPressed(rl.KeyBackspace) || rl.IsMouseButtonPressed(rl.MouseButtonRight) || (s.choice != 0 && click && layout.overBack(s.slot != "")) {
		r.CancelReward(p)
		return "", 0
	}
	if s.choice == 0 {
		for i, k := range []int32{rl.KeyOne, rl.KeyTwo, rl.KeyThree} {
			if rl.IsKeyPressed(k) || (click && layout.animatedCard(p.Offer.Token, false, i).hot()) {
				if r.openSealedCard(p, i) {
					return "", 0
				}
				if p.Offer.Choices[i].Skill == "" {
					return "", i + 1
				}
				s.choice = i + 1
				break
			}
		}
	} else if s.slot == "" {
		for i, slot := range skillSlots {
			if BindPressed(skillBind(slot), false) || (click && layout.animatedCard(p.Offer.Token, true, i).hot()) {
				if p.Skills[slot] == "" {
					return slot, s.choice
				}
				s.slot = slot
				break
			}
		}
	} else if uiKeyPressed(rl.KeyEnter) || (click && layout.overConfirm()) {
		return s.slot, s.choice
	}
	return "", 0
}

func rewardEdge(rarity string) color.RGBA {
	switch rarity {
	case "Common":
		return rgb(0xc9d5db)
	case "Rare":
		return rgb(0x55adff)
	case "Epic":
		return rgb(0xc087ff)
	case "Legendary":
		return rgb(0xffad39)
	default:
		return uiBronze
	}
}

func rewardLine(label string, x, y, width, size int32, tint color.RGBA) {
	for size > 10 && textWidth(label, size) > width {
		size--
	}
	centerText(label, x, y, size, tint)
}

func rewardDescription(desc string, x, y, width int32) {
	fitDescription(desc, x, y, width, 18, 100)
}
func fitDescription(desc string, x, y, width, size, height int32) {
	lines, size := fittedLines(desc, width, size, height)
	for i, line := range lines {
		rewardLine(line, x, y+int32(i)*(size+3), width, size, white)
	}
}

// Use the same wrapping to reserve screen space and to paint. In particular,
// a translated description has no fixed "one or two lines" assumption.
func wrapSkillText(s string, width, size int32) []string {
	lines := []string{}
	line := ""
	for _, word := range strings.Fields(s) {
		next := word
		if line != "" {
			next = line + " " + word
		}
		if line != "" && textWidth(next, size) > width {
			lines = append(lines, line)
			line = word
		} else {
			line = next
		}
	}
	return append(lines, line)
}
func fittedLines(desc string, width, preferred, height int32) ([]string, int32) {
	for size := preferred; ; size-- {
		lines := wrapSkillText(desc, width, size)
		if int32(len(lines))*(size+3) <= height || size <= 10 {
			return lines, size
		}
	}
}

func rewardInfo(p protocol.PlayerState, o protocol.Reward, slot bool) (title, desc, rarity, details string) {
	title, desc = Text("+25 maximum HP"), Text("Gain the extra HP immediately.")
	switch {
	case o.Skill != "":
		a := config.SkillStats(o.Skill, config.Classes[p.Class].Abilities[o.Skill], p.Upgrades)
		title, desc, rarity = Text(a.Name), skillCardEffect(o.Skill, a), a.Rarity
		details = skillDetails(a)
	case slot:
		title, desc = Text("Empty"), ""
	case o.Upgrade.Ability == protocol.BasicAttack:
		rarity = o.Upgrade.Rarity
		title, desc, details = Text("Attack upgrade"), basicDescription(p.Class, rarity), Text(rarity)
	case o.Upgrade.Ability == protocol.Dash:
		rarity = o.Upgrade.Rarity
		title, desc, details = Text("Dash upgrade"), dashDescription(p.Class, rarity), Text(rarity)
	case o.Upgrade.Ability != "":
		id := o.Upgrade.Ability
		rarity = o.Upgrade.Rarity
		title, desc, details = Text(config.Classes[p.Class].Abilities[id].Name), Text(skillUpgrades[id][rarity]), Text("Skill upgrade")+" / "+Text(rarity)
	case o.Stat == "resource":
		title, desc = Text("+20 maximum mana"), Text("Refill to the new maximum.")
		if p.Class == protocol.Cleric {
			title = Text("+1 maximum ordinary cell")
		}
	}
	return
}

func drawRewardCard(p protocol.PlayerState, o protocol.Reward, key string, c rewardCard, slot bool, reveal rewardReveal) {
	x, y, w := c.x, c.y, c.w
	title, desc, rarity, details := rewardInfo(p, o, slot)
	edge := rewardEdge(rarity)
	if slot {
		reveal = rewardReveal{}
	}
	progress := reveal.faceProgress(rarity)
	if rarity == "Legendary" {
		edge = uiMix(rgb(0x69646a), edge, revealEase(progress))
	}
	left := x - w/2
	panel(left, y, w, c.h, edge)
	s := buttonStyle(c.id, c.hot(), false)
	if s.hover > 0 {
		rl.DrawRectangle(left+1, y+1, w-2, c.h-2, rl.Fade(edge, .18*s.hover))
		rl.DrawRectangle(left+3, y+c.h-7, w-6, 4, rl.Fade(gold, s.hover))
	}
	if rarity != "" {
		rl.DrawRectangleLinesEx(rl.NewRectangle(float32(left), float32(y), float32(w), float32(c.h)), 3, edge)
		rl.DrawRectangleLines(left+6, y+6, w-12, 256, rl.Fade(edge, .4))
	}
	if progress == 0 {
		reveal.drawOverlay(c, rarity)
		choiceKey(x, y, key, edge)
		return
	}
	iy := y + 54
	rl.DrawCircle(x, iy, 26, ink)
	switch {
	case o.Skill != "":
		spellIcon(x, iy, p.Class, skillIcon[o.Skill], edge)
	case slot:
		centerText("-", x, iy-13, 26, mist)
	case o.Upgrade.Ability == protocol.BasicAttack:
		spellIcon(x, iy, p.Class, 5, edge)
	case o.Upgrade.Ability == protocol.Dash:
		spellIcon(x, iy, p.Class, 3, edge)
	case o.Upgrade.Ability != "":
		spellIcon(x, iy, p.Class, skillIcon[o.Upgrade.Ability], edge)
	case o.Stat == "resource":
		rl.DrawPoly(rl.NewVector2(float32(x), float32(iy)), 4, 15, 0, rgb(0x6ccfff))
	default:
		red := rgb(0xff7770)
		rl.DrawRectangle(x-14, iy-4, 28, 8, red)
		rl.DrawRectangle(x-4, iy-14, 8, 28, red)
	}
	rewardLine(title, x, y+89, w-28, 22, gold)
	// Let long localized cell costs use a second line rather than shrinking
	// a complete slot/cost/cooldown summary down to a tiny 10 px label.
	meta, n := fittedLines(details, w-28, 16, 33)
	top := y + 112 + (33-int32(len(meta))*(n+3))/2
	for i, line := range meta {
		rewardLine(line, x, top+int32(i)*(n+3), w-28, n, mist)
	}
	rl.DrawRectangle(x-w/4, y+146, w/2, 1, edge)
	if comparison := rewardComparison(p, o, slot); comparison != "" {
		fitDescription(desc, x, y+155, w-32, 18, 73)
		rewardLine(comparison, x, y+236, w-24, 15, rgb(0xbdebd8))
	} else {
		rewardDescription(desc, x, y+155, w-32)
	}
	if rarity == "Epic" || rarity == "Legendary" {
		reveal.drawOverlay(c, rarity)
	} else {
		reveal.drawEmblem(c, iy, rarity)
	}
	choiceKey(x, y, key, edge)
}

func (r *Renderer) drawUpgrade(p protocol.PlayerState) {
	id := "rewards"
	if r.reward.token == p.Offer.Token && r.reward.choice != 0 {
		id = "slots"
		if r.reward.slot != "" {
			id = "replace"
		}
	}
	uiWindow(id, func() { r.dimWorld(); r.upgradeContents(p) })
}
func (r *Renderer) upgradeContents(p protocol.PlayerState) {
	layout := currentRewardLayout()
	cx, cy, width := layout.cx, layout.cy, layout.width
	s := r.reward
	slots := s.token == p.Offer.Token && s.choice != 0
	header := Text("Fountain - choose 1 / 2 / 3")
	footer := Text("All rewards grant a level, 50% max HP and full mana and cells.")
	detail := fmt.Sprintf(altarText("Level %d → %d    /    Free personal choice    /    Esc opens menu, choice stays", "Уровень %d → %d    /    Бесплатный личный выбор    /    Esc откроет меню и сохранит выбор"), p.Level, p.Level+1)
	if p.Offer.Fountain == protocol.StartingLoadout {
		header = altarText("Choose your starting skill", "Выберите стартовый навык")
		footer = altarText("Choose a card, then bind it to a skill slot.", "Выберите карту, затем назначьте навык в слот.")
		detail = altarText("Personal choice  /  No level or healing  /  Esc keeps your choice open", "Личный выбор  /  Без уровня и лечения  /  Esc не отменяет выбор")
	}
	footerColor := white
	if slots {
		next := Text(config.Classes[p.Class].Abilities[p.Offer.Choices[s.choice-1].Skill].Name)
		header = next + "  /  " + altarText("Choose an ability slot", "Выберите слот способности")
		footer = Text("Esc / Backspace - back to rewards")
		if layout.overBack(s.slot != "") {
			footerColor = gold
		}
		if s.slot != "" {
			old := Text(view.Assigned(p, s.slot).Name)
			width = min(width, 680)
			rl.DrawRectangle(cx-width/2, cy-124, width, 248, rgb(0x0a101b))
			choicePanel(cx-width/2, cy-124, width, 248, gold)
			rewardLine(fmt.Sprintf(Text("Replace %s with %s on %s?"), old, next, BindLabel(skillBind(s.slot))), cx, cy-107, width-32, 23, gold)
			before := view.Assigned(p, s.slot)
			newID := p.Offer.Choices[s.choice-1].Skill
			after := config.SkillStats(newID, config.Classes[p.Class].Abilities[newID], p.Upgrades)
			// See both actual costs and cooldowns before discarding an active
			// skill; retain existing confirmation and input geometry.
			rewardLine(altarText("Before", "До")+" · "+skillDetails(before), cx-width/4, cy-66, width/2-22, 15, mist)
			rewardLine(altarText("After", "После")+" · "+skillDetails(after), cx+width/4, cy-66, width/2-22, 15, rgb(0xbdebd8))
			rewardLine(fmt.Sprintf(Text("Upgrades stay with %s and will not transfer."), old), cx, cy-39, width-32, 17, white)
			if p.Awakening != nil {
				after := map[protocol.AbilitySlot]protocol.SkillID{}
				for _, slot := range skillSlots {
					after[slot] = p.Skills[slot]
				}
				after[s.slot] = p.Offer.Choices[s.choice-1].Skill
				rewardLine(passiveWarning(p.Awakening.Current, after), cx, cy-14, width-32, 16, rl.Orange)
			}
			choiceButton("reward.confirm", cx-132, cy+11, 264, 42, Text("Enter - confirm"), true, true)
			centerText(footer, cx, cy+73, 18, footerColor)
			return
		}
	}
	choicePanel(cx-width/2, cy-188, width, 406, uiBronze)
	if !slots {
		rewardLine(detail, cx, cy+184, width-28, 16, gold)
	}
	rewardLine(header, cx, cy-179, width-32, 24, gold)
	for i, o := range p.Offer.Choices {
		key := fmt.Sprint(i + 1)
		if slots {
			slot := skillSlots[i]
			key = rewardBindLabel(slot)
			o = protocol.Reward{Skill: p.Skills[slot]}
		}
		reveal := r.rewardFX.reveal
		if s.token == p.Offer.Token && s.opened[i] {
			reveal.age = max(reveal.age, legendReveal)
		}
		drawRewardCard(p, o, key, layout.animatedCard(p.Offer.Token, slots, i), slots, reveal)
	}
	rewardLine(footer, cx, cy+155, width-32, 17, footerColor)
}

func choicePanel(x, y, w, h int32, edge color.RGBA) {
	rl.DrawRectangleGradientV(x, y, w, h, rgb(0x172334), rgb(0x080e18))
	rl.DrawRectangleLines(x, y, w, h, edge)
	rl.DrawRectangleLines(x+5, y+5, w-10, h-10, rl.Fade(edge, .34))
	for _, dx := range []int32{6, w - 7} {
		for _, dy := range []int32{6, h - 7} {
			rl.DrawCircle(x+dx, y+dy, 2, gold)
		}
	}
}

// Reward slot selection accepts mapped keyboard keys and a normal click
// on the card. Do not advertise a mapped mouse-only action here as a
// shortcut: the pointer belongs to the reward UI until it is closed.
func rewardBindLabel(slot protocol.AbilitySlot) string {
	for _, key := range activeBindings[skillBind(slot)] {
		if key != "" && !key.Mouse() {
			return bindKeyLabel(key)
		}
	}
	return altarText("Click", "ЛКМ")
}

func choiceKey(x, y int32, key string, edge color.RGBA) {
	width := min(int32(120), max(int32(38), textWidth(key, 22)+16))
	panel(x-width/2, y-14, width, 32, edge)
	caption(key, x, y-10, width-10, 22, gold)
}
func choiceButton(id string, x, y, w, h int32, label string, primary, enabled bool) bool {
	hot := enabled && over(x, y, w, h)
	s := buttonStyle(id, hot, primary && enabled)
	u := max(s.active, s.hover)
	edge, fg := uiMix(uiBronze, gold, u), uiMix(white, gold, u)
	if !enabled {
		edge = rgb(0x414956)
		fg = rgb(0x818994)
	}
	panel(x, y, w, h, edge)
	s.gleam(x, y, w, h)
	rewardLine(label, x+w/2, y+h/2-10, w-14, 18, fg)
	return hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft)
}
