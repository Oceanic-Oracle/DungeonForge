package render

import (
	"fmt"
	"math"
	"time"

	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

const dealCardHeight = 390

type dealLayout struct{ width, top, card, margin int32 }

func layoutDeal(w, h int32) dealLayout {
	card := min(int32(358), w/3)
	return dealLayout{w, h/2 - 210, card, max(int32(12), (w-3*card)/2)}
}
func (l dealLayout) button(choice int) (x, y, w, h int32) {
	if choice == 1 || choice == 3 {
		x = l.margin
		if choice == 3 {
			x = l.width - l.margin - l.card
		}
		return x + 15, l.top + dealCardHeight - 57, l.card - 30, 41
	}
	if choice == 2 {
		return l.width/2 - 216, l.top + 406, 242, 40
	}
	return l.width/2 + 38, l.top + 406, 178, 40
}

const dealDelay = 100 * time.Millisecond

func (r *Renderer) OpenDeal() {
	motion.tooltip = ""
	motion.window = "deal"
	motion.opacity = transition{to: 1, start: motion.now.Add(dealDelay), duration: windowIn}
}

func epicAvailable(h p.PlayerState) bool {
	return h.Deal.Upgrade.Ability != "" && h.Resources.MaxHP > p.CurseCost
}
func (r *Renderer) DealInput(h p.PlayerState) int {
	if uiKeyPressed(rl.KeyEscape) {
		return 4
	}
	if motion.unfocused || !motion.instant() && motion.opacity.at(motion.now) == 0 {
		return 0
	}
	l := layoutDeal(int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight()))
	for i, key := range []int32{rl.KeyOne, rl.KeyTwo, rl.KeyThree, rl.KeyEscape} {
		if i == 0 && !epicAvailable(h) {
			continue
		}
		if rl.IsKeyPressed(key) || rl.IsMouseButtonPressed(rl.MouseButtonLeft) && over(l.button(i+1)) {
			return i + 1
		}
	}
	return 0
}

func DrawDeal(h p.PlayerState) {
	drawDeal(h, rewardReveal{})
}

func drawDeal(h p.PlayerState, reveal rewardReveal) {
	if h.Deal.Token == 0 {
		return
	}
	l := layoutDeal(int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight()))
	y, w := l.top, l.card
	cx := l.width / 2
	panel(cx-174, y-50, 348, 42, uiBronze)
	rewardLine(altarText("Cursed fountain", "Проклятый фонтан"), cx, y-42, 326, 25, gold)
	for _, choice := range []int{1, 3} {
		x := l.margin
		edge := rgb(0xd96871)
		if choice == 3 {
			x = l.width - l.margin - w
			edge = rgb(0xb293dc)
		}
		center := x + w/2
		choicePanel(x, y, w, dealCardHeight, edge)
		rl.DrawRectangleGradientV(x+7, y+7, w-14, 126, rl.Fade(edge, .26), rl.Fade(edge, 0))
		dealIllustration(h, center, y+65, choice == 3)
		rl.DrawRectangle(x+17, y+210, w-34, 1, rl.Fade(edge, .62))
		if choice == 1 {
			if epicAvailable(h) {
				reveal.drawEmblem(rewardCard{x: center, y: y, w: w, h: dealCardHeight}, y+65, h.Deal.Upgrade.Rarity)
			}
			drawDealEpic(h, center, y, w-30)
		} else {
			rewardLine(Text("Martyr's Chains"), center, y+119, w-28, 23, white)
			fitDescription(Text("Combat: -15% damage taken, -10% walk speed"), center, y+154, w-32, 18, 53)
			rewardLine(altarText("No HP cost", "Без потери ОЗ"), center, y+226, w-32, 22, rgb(0xe4c6ff))
			rewardLine(altarText("Dash unchanged", "Рывок без изменений"), center, y+261, w-32, 17, white)
			fitDescription(Text("Cannot be removed until the run ends."), center, y+286, w-32, 16, 42)
		}
	}
	panel(cx-112, y+dealCardHeight-84, 224, 70, uiBronze)
	fitDescription(Text("Expires when the next fight starts."), cx, y+dealCardHeight-69, 208, 16, 47)
	for i, label := range []string{"[1] " + Text("Take epic upgrade"), "[2] " + Text("Decline forever"), "[3] " + Text("Take the chains"), "[Esc] " + Text("Leave deal")} {
		x, y, w, hgt := l.button(i + 1)
		choiceButton(fmt.Sprint("deal.", i), x, y, w, hgt, label, i == 0 || i == 2, i != 0 || epicAvailable(h))
	}
}

func drawDealEpic(h p.PlayerState, cx, y, w int32) {
	available := epicAvailable(h)
	title, desc := altarText("Epic upgrade", "Эпическое улучшение"), Text("No eligible epic upgrades")
	if available {
		title, desc, _, _ = rewardInfo(h, p.Reward{Upgrade: h.Deal.Upgrade}, false)
	} else if h.Resources.MaxHP <= p.CurseCost {
		desc = Text("Requires more than 20 max HP")
	}
	rewardLine(title, cx, y+119, w, 23, white)
	fitDescription(desc, cx, y+150, w, 18, 57)
	rewardLine(Text("-20 max HP"), cx, y+224, w, 23, rgb(0xff9a95))
	rewardLine(Text("Cost for this run"), cx, y+251, w, 16, mist)
	if !available {
		return
	}
	hp, limit := h.Resources.AfterDeal()
	for i, label := range []string{"Before", "After"} {
		v, m := h.Resources.HP, h.Resources.MaxHP
		if i == 1 {
			v, m = hp, limit
		}
		yy := y + 277 + int32(i)*25
		x := cx - w/2
		rewardLine(Text(label), x+29, yy, 57, 15, white)
		width := func(n float32) int32 { return int32(float32(w-158) * n / h.Resources.MaxHP) }
		rl.DrawRectangle(x+61, yy+3, w-158, 11, rgb(0x261d2d))
		rl.DrawRectangle(x+61, yy+3, width(m), 11, rgb(0x63424b))
		rl.DrawRectangle(x+61, yy+3, width(v), 11, rgb(0xda5362))
		rewardLine(fmt.Sprintf("%.0f / %.0f", v, m), x+w-45, yy, 90, 16, white)
	}
}

// Both emblems share an engraved halo. The epic bears the offered skill's glyph.
func dealIllustration(h p.PlayerState, x, y int32, chains bool) {
	center := rl.Vector2{X: float32(x), Y: float32(y)}
	col := rgb(0xff7270)
	if chains {
		col = rgb(0xc69afb)
	}
	rl.DrawCircleGradient(x, y, 58, rl.Fade(col, .65), rl.Fade(col, 0))
	rl.DrawPolyLinesEx(center, 48, 44, 0, 1.5, rl.Fade(gold, .8))
	for j := range 24 {
		a := float64(j) * math.Pi / 12
		dir := rl.Vector2{X: float32(math.Cos(a)), Y: float32(math.Sin(a))}
		at := func(r float32) rl.Vector2 { return rl.Vector2Add(center, rl.Vector2Scale(dir, r)) }
		rl.DrawLineEx(at(46), at(49+float32(j%3)*3), 1.6, gold)
	}
	for _, sign := range []float32{-1, 1} {
		at := func(a, b float32) rl.Vector2 { return rl.Vector2{X: center.X + sign*a, Y: center.Y + b} }
		if chains {
			for i := range 6 {
				// Alternating links seen face-on and edge-on.
				link := func(j int) rl.Vector2 {
					a := float64(j) * math.Pi / 8
					u := float32(i) + .75*float32(math.Cos(a))
					v := float32(8-i%2*5) * float32(math.Sin(a))
					return at(28+14*u, 14-1.42*u*u+v)
				}
				for j := range 16 {
					iron := rgb(0x857aa4)
					if j >= 8 {
						iron = rgb(0xede2ff)
					}
					rl.DrawLineEx(link(j), link(j+1), 5, iron)
				}
			}
		} else {
			for j := range 4 {
				v := float32(j)
				tip := at(105-v*10, -39+v*24)
				upper, lower := at(19, -16+v*12), at(22, 4+v*10)
				if sign < 0 {
					upper, lower = lower, upper
				}
				rl.DrawTriangle(upper, lower, tip, rgb(0xb53853))
				rl.DrawLineEx(upper, tip, 2, gold)
			}
		}
	}
	if chains {
		rl.DrawCircle(x, y, 30, rgb(0x241d35))
		relicIcon(chainsIcon, x, y, 1.6)
		return
	}
	rl.DrawPoly(center, 4, 41, 0, gold)
	rl.DrawPoly(center, 4, 38, 0, rgb(0x711933))
	rl.DrawPolyLinesEx(center, 4, 32, 0, 2, col)
	id := h.Deal.Upgrade.Ability
	if !epicAvailable(h) {
		rl.DrawLineEx(rl.Vector2{X: center.X - 12, Y: center.Y + 12}, rl.Vector2{X: center.X + 12, Y: center.Y - 12}, 4, mist)
		return
	}
	icon := skillIcon[id]
	if id == p.BasicAttack {
		icon = 5
	} else if id == p.Dash {
		icon = 3
	}
	spellIcon(x, y, h.Class, icon, white)
}

func (r *Renderer) DrawDealScene(s p.Snapshot, id p.EntityID, after func()) {
	hero, ok := LocalPlayer(s, id)
	if !ok || !DealOpen(s, hero, hero.Deal.Token) {
		return
	}
	r.dealVisible = true
	defer func() { r.dealVisible = false }()
	r.Draw(s, id, hero.Position, nil, func() {
		uiWindow("deal", func() { r.dimWorld(); drawDeal(hero, r.rewardFX.reveal) })
		if after != nil {
			after()
		}
	}, "")
}
