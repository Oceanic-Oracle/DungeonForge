package render

import (
	"fmt"
	"image/color"

	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type conditionBadge struct {
	kind       p.Condition
	left       float32
	name, hint string
	title      string // a longer tooltip title when the compact badge label differs
	cage, buff bool
	tint       color.RGBA
}

func badges(h p.PlayerState, now float32, context ...p.Snapshot) []conditionBadge {
	var list []conditionBadge
	add := func(k p.Condition, end float32, tint uint32, en, ru, tip, detail string) {
		if end > now {
			list = append(list, conditionBadge{kind: k, left: end - now, name: altarText(en, ru), hint: altarText(tip, detail), tint: rgb(tint)})
		}
	}
	c := h.Conditions
	add(p.Stun, h.StunnedUntil, 0xffc061, "Stun", "Оглушение", "Cannot move or act. Control immunity for 4 s afterwards.", "Движение и действия недоступны. После оглушения 4 с защиты от контроля.")
	add(p.Fear, c.Until(p.Fear), 0xe9a7ff, "Fear", "Страх", "You flee automatically. No attacks, dash or skills. Control immunity for 4 s afterwards.", "Герой убегает сам. Атаки, рывок и навыки недоступны. Затем 4 с защиты от контроля.")
	if len(context) > 0 && lichPrisonRoot(context[0], h) {
		if h.RootedUntil > now {
			list = append(list, conditionBadge{kind: p.Root, left: h.RootedUntil - now, name: altarText("Prison", "Тюрьма"), title: altarText("Bone prison", "Костяная тюрьма"), hint: altarText("Movement blocked. Break the clasp to escape.", "Движение заблокировано. Разбейте замок, чтобы освободиться."), tint: rgb(0xd7b5ee), cage: true})
		}
	} else {
		add(p.Root, h.RootedUntil, 0xffab77, "Root", "Сеть", "Cannot move or dash without a cleanse.", "Нельзя двигаться. Доступен только рывок со снятием сети.")
	}
	add(p.Slow, h.SlowUntil, 0x94d8ff, "Slow", "Замедление", "Move at 45% speed. Only cleansing dashes work.", "Скорость 45%. Доступен только рывок с очищением.")
	add(p.Silence, c.Until(p.Silence), 0xff9696, "Silence", "Немота", "Blocks active abilities. You can still attack and dash.", "Блокирует активные способности. Можно атаковать и делать рывок.")
	add(p.Weakness, c.Until(p.Weakness), 0xffc587, "Weakness", "Ослабление", "You deal 25% less damage.", "Вы наносите на 25% меньше урона.")
	add(p.Infection, c.Until(p.Infection), 0xb8ed86, "Infection", "Заражение", "Clear the room in time or turn into a zombie. Bites do not reset the timer.", "Зачистите зал в срок, иначе станете зомби. Укусы не продлевают срок.")
	add(p.ControlImmunity, h.ControlImmuneUntil, 0x7edbff, "Immunity", "Иммунитет", "Blocks new control effects. Does not stop infection or weakness.", "Защищает от нового контроля. Не мешает заражению и ослаблению.")

	for _, v := range []struct {
		end    float32
		en, ru string
	}{
		{h.ShieldUntil, "Shield", "Щит"}, {h.HasteUntil, "Haste", "Ускорение"}, {h.AvatarUntil, "Avatar", "Аватар"}, {h.InvulnerableUntil, "Invulnerable", "Неуязвимость"},
	} {
		if v.end > now {
			list = append(list, conditionBadge{buff: true, left: v.end - now, name: altarText(v.en, v.ru), tint: rgb(0x7edbff)})
		}
	}
	return list
}

func badgeIcon(k p.Condition, x, y int32, c color.RGBA) {
	line := func(a, b, d, e int32) {
		rl.DrawLineEx(rl.NewVector2(float32(x+a), float32(y+b)), rl.NewVector2(float32(x+d), float32(y+e)), 2, c)
	}
	switch k {
	case p.Fear:
		rl.DrawCircle(x, y, 10, c)
		rl.DrawCircle(x-4, y-3, 2, ink)
		rl.DrawCircle(x+4, y-3, 2, ink)
		rl.DrawEllipse(x, y+4, 3, 4, ink)
	case p.Infection:
		rl.DrawCircle(x, y, 7, c)
		for _, d := range []int32{-1, 1} {
			line(-7, -7*d, 7, 7*d)
			line(0, 0, 10*d, 0)
			line(0, 0, 0, 10*d)
		}
		rl.DrawCircle(x-2, y-2, 2, ink)
		rl.DrawCircle(x+3, y+2, 2, ink)
	case p.Silence:
		rl.DrawEllipseLines(x, y, 9, 4, c)
		line(-7, 0, 7, 0)
		line(-8, 9, 8, -9)
	case p.Weakness, p.Slow:
		for _, dy := range []int32{-6, 1} {
			line(-8, dy, 0, dy+6)
			line(0, dy+6, 8, dy)
		}
		if k == p.Weakness {
			line(0, -10, 0, 7)
		}
	case p.Stun:
		line(3, -10, -6, 1)
		line(-6, 1, 6, -1)
		line(6, -1, -3, 10)
	case p.Root:
		for i := int32(-6); i <= 6; i += 6 {
			line(i, -9, i, 9)
			line(-9, i, 9, i)
		}
	case p.ControlImmunity:
		line(-8, -8, 8, -8)
		for _, d := range []int32{-1, 1} {
			line(8*d, -8, 7*d, 3)
			line(7*d, 3, 0, 9)
		}
	}
}

// A little domed cell with upright ribs and a clasp, rather than the
// crossed horizontal/vertical strands reserved for a real archer net.
func cageBadgeIcon(x, y int32, c color.RGBA) {
	line := func(a, b, d, e int32) {
		rl.DrawLineEx(rl.NewVector2(float32(x+a), float32(y+b)), rl.NewVector2(float32(x+d), float32(y+e)), 2, c)
	}
	for _, side := range []int32{-1, 1} {
		line(side*9, 8, side*9, -3)
		line(side*9, -3, side*5, -9)
		line(side*3, -9, side*3, 8)
	}
	line(-9, 8, 9, 8)
	line(-5, -9, 5, -9)
	// Small physical lock over the two middle bars.
	rl.DrawRectangle(x-3, y-1, 7, 6, ink)
	rl.DrawRectangleLines(x-3, y-1, 7, 6, c)
}

func effectRect(p rl.Rectangle, i int, positive bool) rl.Rectangle {
	const width = 102
	cols := max(1, int((p.Width/2)/106))
	offset := float32(i % cols * 106)
	x := p.X + offset
	if !positive {
		x = p.X + p.Width - width - offset
	}
	return rl.NewRectangle(x, p.Y-82-float32(i/cols)*52, width, 48)
}

func badgeRect(i int) rl.Rectangle { return effectRect(abilityPanel(), i, false) }

func effectsTop(s p.Snapshot, h p.PlayerState) int32 {
	top := abilityPanel().Y - 28
	for _, box := range effectBoxes(badges(h, frameTime(s), s)) {
		top = min(top, box.Y)
	}
	return int32(top)
}

func effectBoxes(list []conditionBadge) []rl.Rectangle {
	boxes := make([]rl.Rectangle, len(list))
	pos, neg := 0, 0
	pnl := abilityPanel()
	for i, b := range list {
		if b.buff || b.kind == p.ControlImmunity {
			boxes[i] = effectRect(pnl, pos, true)
			pos++
		} else {
			boxes[i] = effectRect(pnl, neg, false)
			neg++
		}
	}
	return boxes
}

func OverConditions(h p.PlayerState, s p.Snapshot) bool {
	now := frameTime(s)
	for _, box := range effectBoxes(badges(h, now, s)) {
		if rl.CheckCollisionPointRec(rl.GetMousePosition(), box) {
			return true
		}
	}
	return false
}

func drawBadges(h p.PlayerState, now float32, hover bool, context ...p.Snapshot) {
	list := badges(h, now, context...)
	top := int32(abilityPanel().Y) - 4
	var hot *conditionBadge
	boxes := effectBoxes(list)
	for i, b := range list {
		box := boxes[i]
		x, y := int32(box.X), int32(box.Y)
		top = min(top, y)
		tint := b.tint
		if hover && rl.CheckCollisionPointRec(rl.GetMousePosition(), box) {
			hot = &list[i]
			tint = white
		}
		panel(x, y, 102, 48, tint)
		if b.buff {
			centerText("+", x+19, y+5, 22, b.tint)
		} else if b.cage {
			cageBadgeIcon(x+17, y+16, b.tint)
		} else {
			badgeIcon(b.kind, x+17, y+16, b.tint)
		}
		centerText(fmt.Sprintf("%.1f", max(.1, b.left)), x+63, y+7, 17, white)
		rewardLine(b.name, x+51, y+29, 98, 14, b.tint)
	}
	if hot != nil && !hot.buff {
		drawConditionHint(*hot, top)
	}
}

func drawConditionHint(b conditionBadge, top int32) {
	x := int32(rl.GetScreenWidth()) - 281
	choicePanel(x, top-98, 265, 94, b.tint)
	title := b.title
	if title == "" {
		title = b.name
	}
	centerText(title, x+132, top-90, 17, b.tint)
	fitDescription(b.hint, x+132, top-67, 245, 16, 56)
}
