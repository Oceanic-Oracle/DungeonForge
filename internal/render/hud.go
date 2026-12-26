package render

import (
	"fmt"
	"image/color"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"strings"
)

func bar(x, y, width, height int32, value, maximum float32, tint color.RGBA) {
	rl.DrawRectangle(x, y, width, height, ink)
	if maximum > 0 {
		fill := int32(float32(width-4) * min(1, max(0, value/maximum)))
		if fill > 0 {
			dark := color.RGBA{tint.R / 2, tint.G / 2, tint.B / 2, 255}
			rl.DrawRectangleGradientV(x+2, y+2, fill, height-4, tint, dark)
			rl.DrawRectangle(x+2, y+2, fill, 1, color.RGBA{255, 255, 255, 100})
			if height >= 16 {
				rl.DrawRectangle(x+1+fill, y+2, 1, height-4, white)
			}
		}
	}
	rl.DrawRectangleLines(x, y, width, height, uiBronze)
}
func (r *Renderer) playerBarPoint(snapshot protocol.Snapshot, player protocol.PlayerState) rl.Vector2 {
	pos := player.Position.Add(r.effects.actorCast46(player).offset)
	point := rl.GetWorldToScreen(worldPosition(pos, 2.25), r.camera)
	// Keep nearby lids and bowls visible from behind the player.
	if r.Interaction(snapshot, player) != "" {
		point.Y -= 42
	}
	for _, ch := range snapshot.Chests {
		if player.Position.Distance(ch.Position) > 4 {
			continue
		}
		lid := rl.GetWorldToScreen(worldPosition(ch.Position, 1.1), r.camera)
		if point.X > lid.X-74 && point.X < lid.X+74 && point.Y > lid.Y-36 && point.Y < lid.Y+32 {
			point.Y = lid.Y - 46
		}
	}
	if armorHeat(player, frameTime(snapshot)) > 0 {
		point.Y -= 16
	}
	return point
}

func (r *Renderer) drawHealthBars(snapshot protocol.Snapshot) {
	for _, player := range snapshot.Players {
		if player.Dead {
			continue
		}
		point := r.playerBarPoint(snapshot, player)
		if player.Conditions.Active(protocol.Fear, snapshot.Tick) {
			// Keep the affected hero identifiable even behind a foreground wall.
			badgeIcon(protocol.Fear, int32(point.X)-49, int32(point.Y)+4, rgb(0xe9a7ff))
		}
		r.hud.healthBar(player, int32(point.X)-35, int32(point.Y), 70, 8, color.RGBA{R: 65, G: 190, B: 85, A: 255})
	}
	for _, g := range snapshot.Ghosts {
		point := rl.GetWorldToScreen(worldPosition(g.Position, 2.25), r.camera)
		bar(int32(point.X)-21, int32(point.Y), 42, 5, g.Resources.HP, g.Resources.MaxHP, white)
	}
	for _, enemy := range snapshot.Enemies {
		if enemy.Dead || enemy.State == protocol.Emerging {
			continue
		}
		height := float32(2.1)
		label := ""
		switch enemy.Kind {
		case protocol.Morgrave, protocol.Lich:
			continue
		case protocol.LichCrystal:
			label = altarText("Ward crystal", "Кристалл защиты")
			height = 1.65
		case protocol.SkeletonCleric:
			if isLichHealer(snapshot, enemy) {
				label = altarText("Cleric", "Клирик")
				if enemy.State == "heal" && enemy.HealTargetID == snapshot.Lich.ID {
					label = altarText("Healing the Lich", "Лечит Лича")
				}
			}
		case protocol.LichAnchor:
			if !isLichThreadTarget(snapshot, enemy) {
				continue
			}
			label = altarText("Soul anchor", "Якорь души")
			height = 1.65
		case protocol.LichPrison:
			label = altarText("Prison clasp", "Замок тюрьмы")
			height = 1.75
		case protocol.SummonAltar:
			label = ""
			height = 1.65
		case protocol.BoneRat:
			height = .85
			label = Text("Bone rat")
		case protocol.Spearman:
			label = spearHUDLabel(enemy, swarmTime(snapshot))
		case protocol.Spirit:
			height = 2.7
			label = altarText("Spirit", "Дух")
			switch enemy.State {
			case "scream":
				label = altarText("Shriek!", "Крик!")
			case "veil":
				label = altarText("Intangible", "Бесплотен")
			case "touch":
				label = altarText("Chill", "Холод")
			case "cast_orb":
				label = altarText("Orb", "Сгусток")
			}
		case protocol.Ghoul:
			height = 1.86 + ghoulMotionAt(enemy, swarmTime(snapshot)).lift
			label = altarText("Ghoul", "Гуль")
			switch enemy.State {
			case "bite_ready", "leap":
				label = altarText("Bite!", "Укус!")
			case "devour":
				label = altarText("Devouring", "Пожирание")
			}
		case protocol.Zombie:
			label = altarText("Zombie · ", "Зомби · ") + enemy.FormerName
		case protocol.ExplodingSkull:
			label = Text("Exploding skull")
		}
		point := rl.GetWorldToScreen(worldPosition(enemy.Position, height), r.camera)
		if enemy.Kind == protocol.LichCrystal || enemy.Kind == protocol.LichAnchor || enemy.Kind == protocol.LichPrison || isLichHealer(snapshot, enemy) {
			var visible bool
			point, visible = lichObjectBarPoint(snapshot, enemy, float32(textWidth(label, 13)), height, float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight()), r.camera)
			if !visible {
				continue
			}
		}
		if enemy.Kind == protocol.Spirit {
			// Leave room for the party and room panels at the top corners.
			if point.Y < 122 && (point.X < 352 || point.X > float32(rl.GetScreenWidth())-322) {
				point = rl.GetWorldToScreen(worldPosition(enemy.Position, 0), r.camera)
				point.Y += 24
			}
			width := max(int32(56), textWidth(label, 13)+8)
			rl.DrawRectangle(int32(point.X)-width/2, int32(point.Y)-17, width, 18, rl.Fade(ink, .86))
		}
		if enemy.Trait != "" {
			drawTraitLabel(enemy.Trait, int32(point.X), int32(point.Y))
		}
		if label != "" {
			drawText(label, int32(point.X)-textWidth(label, 13)/2, int32(point.Y)-16, 13, white)
		}
		bar(int32(point.X)-28, int32(point.Y), 56, 7, enemy.HP, enemy.MaxHP, color.RGBA{R: 210, G: 60, B: 50, A: 255})
	}
}
func visitedRoomLabel(snapshot protocol.Snapshot, id protocol.RoomID) string {
	for _, room := range snapshot.Rooms {
		if room.ID != id || !room.Visited {
			continue
		}
		if snapshot.Wave.RoomID == id && snapshot.Wave.Phase != "" {
			return roomName(room.Name)
		}
		text := roomName(room.Name)
		if room.State == "active" {
			text += fmt.Sprintf(Text(" - enemies: %d"), room.EnemiesLeft)
		}
		return text
	}
	return ""
}
func (r *Renderer) drawHUD(snapshot protocol.Snapshot, localID protocol.EntityID, messages []string, status string) {
	local, ok := LocalPlayer(snapshot, localID)
	if !ok {
		if status != "" {
			drawText(status, 250, 350, 22, white)
		}
		return
	}
	resources := local.Resources
	choicePanel(15, 15, 300, 88, uiBronze)
	rewardLine(fmt.Sprintf(Text("%s  %s  Level %d"), local.Name, Text(config.Classes[local.Class].Name), local.Level), 165, 22, 276, 18, gold)
	hpWidth := int32(270)
	if local.TemporaryHP > 0 {
		hpWidth = 190
	}
	r.hud.healthBar(local, 25, 48, hpWidth, 20, color.RGBA{R: 190, G: 50, B: 50, A: 255})
	drawText(fmt.Sprintf(Text("HP %.0f / %.0f"), resources.HP, resources.MaxHP), 30, 50, 16, white)
	if resources.MaxMana > 0 {
		manaWidth := int32(270)
		if resources.MaxOrdinary > 0 {
			manaWidth = 132
		}
		bar(25, 76, manaWidth, 18, resources.Mana, resources.MaxMana, color.RGBA{R: 55, G: 105, B: 220, A: 255})
		drawText(fmt.Sprintf(Text("Mana %.0f / %.0f"), resources.Mana, resources.MaxMana), 30, 77, 15, white)
	}
	if resources.MaxOrdinary > 0 {
		mid, width := int32(160), int32(265)
		if resources.MaxMana > 0 {
			mid, width = 229, 134
		}
		rewardLine(fmt.Sprintf(altarText("Cells %d/%d   Heavy %d/%d", "Ячейки %d/%d   Тяжёлые %d/%d"), resources.Ordinary, resources.MaxOrdinary, resources.Heavy, resources.MaxHeavy), mid, 76, width, 16, white)
	}
	if local.TemporaryHP > 0 {
		panel(218, 47, 78, 22, gold)
		rewardLine(fmt.Sprintf("+%.0f HP", local.TemporaryHP), 257, 49, 72, 16, gold)
	}
	partyY := 112
	if label := runSeed(r.Run, snapshot.WaitingHost != 0 && !r.WaitingWithoutCopy); label != "" {
		rewardLine(label, 165, 108, 296, 15, gold)
		partyY += 20
	}
	for _, player := range snapshot.Players {
		if player.ID == localID {
			continue
		}
		rewardLine(fmt.Sprintf("%s (%s)", player.Name, Text(config.Classes[player.Class].Name)), 132, int32(partyY), 220, 17, white)
		r.hud.healthBar(player, 22, int32(partyY+22), 220, 13, color.RGBA{R: 65, G: 170, B: 75, A: 255})
		if player.Dead {
			drawText(Text("DEAD"), 250, int32(partyY+18), 15, color.RGBA{R: 230, G: 70, B: 60, A: 255})
		} else if player.Conditions.Active(protocol.Infection, snapshot.Tick) {
			left := player.Conditions[protocol.Infection].End - snapshot.Tick
			drawText(fmt.Sprintf(altarText("Bite %ds", "Укус %dс"), (left+protocol.TickRate-1)/protocol.TickRate), 250, int32(partyY+18), 15, rgb(0xb8ed86))
		}
		partyY += 42
	}
	if snapshot.WaitingHost == 0 {
		if !snapshot.Victory && !snapshot.Defeat && !local.Dead {
			drawBadges(local, frameTime(snapshot), !r.HideInteraction && !motion.unfocused, snapshot)
			r.drawAbilities(local, frameTime(snapshot))
		}
		if !snapshot.Defeat && !snapshot.Victory {
			hint := BindLabel(config.BindMap) + " - " + altarText("Map", "Карта")
			drawText(hint, int32(rl.GetScreenWidth())-34-textWidth(hint, 17), lichHintY(snapshot, 64), 17, mist)
		}
	}
	messageY := int32(abilityPanel().Y) - 26
	if !local.Dead && !snapshot.Defeat && !snapshot.Victory && snapshot.WaitingHost == 0 {
		for index := len(messages) - 1; index >= 0 && index >= len(messages)-3; index-- {
			width := min(436, int32(rl.GetScreenWidth()/2)-165)
			msg := runNotice(messages[index])
			height := int32(22)
			if textWidth(msg, 13) > width-10 {
				height = 36
			}
			if messageY-height < 290 {
				break
			}
			panel(12, messageY+20-height, width, height, uiBronze)
			fitDescription(msg, 12+width/2, messageY+22-height, width-10, 15, height-2)
			messageY -= height + 2
		}
	}
	if status != "" {
		centerText(Text(status), int32(rl.GetScreenWidth()/2), 110, 16, gold)
	}
	if text := visitedRoomLabel(snapshot, spectator(snapshot, local).RoomID); snapshot.King != nil {
		kingBar(snapshot)
		r.ritualHUD(snapshot, spectator(snapshot, local))
	} else if snapshot.Lich != nil {
		lichBar(snapshot)
		r.drawLichWardMarkers(snapshot, spectator(snapshot, local))
	} else if text != "" {
		w := textWidth(text, 18) + 36
		x := int32(rl.GetScreenWidth()) - w - 16
		panel(x, 16, w, 42, uiBronze)
		centerText(text, x+w/2, 28, 18, gold)
	}
	if snapshot.WaitingHost == 0 && snapshot.WaitingForReward && local.Offer.Token == 0 && !local.Dead {
		rewardLine(Text("Waiting for a teammate to choose a reward before combat."), int32(rl.GetScreenWidth()/2)+125, 158, int32(rl.GetScreenWidth())-300, 18, gold)
	} else if snapshot.WaitingHost == 0 && !snapshot.WaitingForReward && local.Offer.Token != 0 && !local.Dead && !snapshot.Victory && !snapshot.Defeat {
		centerText(Text("Reward saved until combat ends."), int32(rl.GetScreenWidth()/2), 130, 18, gold)
	}
	cx := int32(rl.GetScreenWidth() / 2)
	if r.HideRunDialogs {
		return
	}
	if snapshot.Defeat {
		uiWindow("defeat", func() { drawOutcome(false) })
	} else if local.Dead && !snapshot.Victory {
		y := int32(rl.GetScreenHeight()) - 90
		choicePanel(cx-340, y, 680, 76, uiBronze)
		target := spectator(snapshot, local)
		title := Text("YOU DIED")
		if !target.Dead {
			title += altarText("    /    Watching ", "    /    Наблюдение за игроком ") + target.Name
		}
		rewardLine(title, cx, y+11, 650, 21, gold)
		hint := Text("Wait for the first visit to a fountain.")
		if transformed(snapshot, local.ID) {
			hint = altarText("Your allies must kill your zombie before visiting a new fountain.", "Союзникам нужно убить вашего зомби и найти новый фонтан.")
		}
		rewardLine(hint, cx, y+40, 650, 18, white)
	}
	if !snapshot.Defeat && !snapshot.Victory && snapshot.WaitingHost == 0 {
		hudFade(r.hud.relicAlpha(&motion), func() {
			toastX := max(cx, 496)
			panel(toastX-172, 85, 344, 36, gold)
			d := r.hud.drop
			relicIcon(d.Kind, toastX-150, 103, .8)
			if d.ShardDelta != 0 {
				relicIcon(shardIcon, toastX+150, 103, .65)
			}
			rewardLine(relicResult(d), toastX, 94, 262, 18, gold)
		})
	}
	if snapshot.Victory {
		for _, e := range snapshot.Enemies {
			if (e.Kind == protocol.Morgrave || e.Kind == protocol.Lich) && e.Dead && snapshot.Tick < e.PhaseTick+45 {
				centerText(Text("DUNGEON COMPLETED"), cx, 112, 26, gold)
				return
			}
		}
		uiWindow("victory", func() { drawOutcome(true) })
	}
}
func runNotice(msg string) string {
	text := eventText(msg)
	if strings.HasSuffix(msg, " gained a level") {
		return text + "   /   " + BindLabel(config.BindInventory) + "   " + altarText("Build", "Сборка")
	}
	if strings.HasSuffix(msg, " revived at the fountain") {
		return text + "   /   " + BindLabel(config.BindMap) + "   " + altarText("Map", "Карта")
	}
	return text
}

func spectator(s protocol.Snapshot, h protocol.PlayerState) protocol.PlayerState {
	if h.Dead && !s.Defeat && !s.Victory {
		for _, ally := range s.Players {
			if !ally.Dead {
				return ally
			}
		}
	}
	return h
}

func runSeed(run protocol.Welcome, copying bool) string {
	if copying || run.Mode != "generated" && run.Mode != "maze" {
		return ""
	}
	label := fmt.Sprintf("%s %d", Text("Seed"), run.Seed)
	if run.Fallback {
		if run.Mode == "maze" {
			label += altarText("  /  Backup maze", "  /  Запасной лабиринт")
		} else {
			label += altarText("  /  Standard map", "  /  Стандартная карта")
		}
	}
	return label
}
func drawBuffs(h protocol.PlayerState, now float32, top int32) {
	var buffs []string
	for _, v := range []struct {
		end    float32
		en, ru string
	}{
		{h.ShieldUntil, "Shield", "Щит"}, {h.HasteUntil, "Haste", "Ускорение"},
		{h.AvatarUntil, "Avatar", "Аватар"}, {h.InvulnerableUntil, "Invulnerable", "Неуязвимость"},
	} {
		if v.end > now {
			buffs = append(buffs, fmt.Sprintf("%s %.1f", altarText(v.en, v.ru), max(.1, v.end-now)))
		}
	}
	if len(buffs) > 0 {
		label := strings.Join(buffs, "    ")
		width := min(int32(rl.GetScreenWidth()/2)-165, textWidth(label, 16)+24)
		x, y := int32(rl.GetScreenWidth())-width-14, top-28
		tint := rgb(0x7edbff)
		panel(x, y, width, 25, tint)
		rewardLine(label, x+width/2, y+4, width-10, 16, tint)
	}
}
func drawOutcome(win bool) {
	x, y := int32(rl.GetScreenWidth()/2), int32(rl.GetScreenHeight()/2)
	title, hint, edge := Text("RUN OVER"), altarText("Esc opens the exit menu. Leave to start another run.", "Esc откроет меню выхода. Выйдите, чтобы начать новый забег."), rgb(0xf4977a)
	if win {
		title, hint, edge = Text("DUNGEON COMPLETED"), Text("The group is victorious. Esc opens the exit menu."), gold
	}
	choicePanel(x-327, y-94, 654, 188, edge)
	rl.DrawRectangle(x-154, y-50, 308, 1, uiBronze)
	rl.DrawPoly(rl.NewVector2(float32(x), float32(y-50)), 4, 12, 0, edge)
	rl.DrawPoly(rl.NewVector2(float32(x), float32(y-50)), 4, 7, 0, ink)
	rewardLine(title, x, y-24, 618, 36, edge)
	rewardLine(hint, x, y+34, 610, 20, white)
}
