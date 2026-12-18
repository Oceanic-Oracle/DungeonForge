package render

import (
	"fmt"
	"image/color"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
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
func (r *Renderer) drawHealthBars(snapshot protocol.Snapshot) {
	for _, player := range snapshot.Players {
		if player.Dead {
			continue
		}
		point := rl.GetWorldToScreen(rl.Vector3Add(worldPosition(player.Position, 0), rl.Vector3{Y: 2.25}), r.camera)
		bar(int32(point.X)-35, int32(point.Y), 70, 8, player.Resources.HP, player.Resources.MaxHP, color.RGBA{R: 65, G: 190, B: 85, A: 255})
	}
	for _, g := range snapshot.Ghosts {
		point := rl.GetWorldToScreen(worldPosition(g.Position, 2.25), r.camera)
		bar(int32(point.X)-21, int32(point.Y), 42, 5, g.Resources.HP, g.Resources.MaxHP, white)
	}
	for _, enemy := range snapshot.Enemies {
		if enemy.Dead {
			continue
		}
		point := rl.GetWorldToScreen(rl.Vector3Add(worldPosition(enemy.Position, 0), rl.Vector3{Y: 2.1}), r.camera)
		bar(int32(point.X)-28, int32(point.Y), 56, 7, enemy.HP, enemy.MaxHP, color.RGBA{R: 210, G: 60, B: 50, A: 255})
	}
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
	panel(15, 15, 300, 88, uiBronze)
	drawText(fmt.Sprintf(Text("%s  %s  Level %d"), local.Name, Text(config.Classes[local.Class].Name), local.Level), 25, 21, 18, gold)
	bar(25, 48, 270, 20, resources.HP, resources.MaxHP, color.RGBA{R: 190, G: 50, B: 50, A: 255})
	drawText(fmt.Sprintf(Text("HP %.0f / %.0f"), resources.HP, resources.MaxHP), 30, 50, 16, white)
	if resources.MaxMana > 0 {
		bar(25, 76, 270, 18, resources.Mana, resources.MaxMana, color.RGBA{R: 55, G: 105, B: 220, A: 255})
		drawText(fmt.Sprintf(Text("Mana %.0f / %.0f"), resources.Mana, resources.MaxMana), 30, 77, 15, white)
	} else {
		drawText(Text("Ability cells are shown in the hotbar"), 25, 78, 16, white)
	}
	if local.TemporaryHP > 0 {
		drawText(fmt.Sprintf("+%.0f HP", local.TemporaryHP), 325, 48, 18, gold)
	}
	partyY := 120
	if r.Run.Mode == "generated" {
		label := fmt.Sprintf("Seed %d", r.Run.Seed)
		if r.Run.Fallback {
			label += " (Standard fallback)"
		}
		drawText(label, 22, 110, 15, gold)
		partyY += 20
	}
	for _, player := range snapshot.Players {
		if player.ID == localID {
			continue
		}
		drawText(fmt.Sprintf("%s (%s)", player.Name, Text(config.Classes[player.Class].Name)), 22, int32(partyY), 17, classColor(player.Class))
		bar(22, int32(partyY+22), 220, 13, player.Resources.HP, player.Resources.MaxHP, color.RGBA{R: 65, G: 170, B: 75, A: 255})
		if player.Dead {
			drawText(Text("DEAD"), 250, int32(partyY+18), 15, color.RGBA{R: 230, G: 70, B: 60, A: 255})
		}
		partyY += 50
	}
	if snapshot.WaitingHost == 0 {
		r.drawAbilities(local)
	}
	messageY := int32(rl.GetScreenHeight()) - 230
	for index := len(messages) - 1; index >= 0 && index >= len(messages)-5; index-- {
		drawText(eventText(messages[index]), 20, messageY, 18, white)
		messageY -= 22
	}
	if status != "" {
		centerText(Text(status), int32(rl.GetScreenWidth()/2), 110, 16, gold)
	}
	for _, room := range snapshot.Rooms {
		if room.ID == local.RoomID {
			text := roomName(room.Name)
			if room.State == "active" {
				text += fmt.Sprintf(Text(" - enemies: %d"), room.EnemiesLeft)
			}
			w := textWidth(text, 18) + 36
			x := int32(rl.GetScreenWidth()) - w - 16
			panel(x, 16, w, 42, uiBronze)
			centerText(text, x+w/2, 28, 18, gold)
		}
	}
	for _, fountain := range snapshot.Fountains {
		if local.Position.Distance(fountain.Position) <= config.InteractionRange && !local.Used[fountain.ID] && local.Offer.Token == 0 && !local.Dead {
			centerText(Text("F - choose a fountain reward"), int32(rl.GetScreenWidth()/2), 130, 20, mist)
		}
	}
	if snapshot.WaitingForReward && !local.Dead {
		centerText(Text("Waiting for a teammate to choose a reward before combat."), int32(rl.GetScreenWidth()/2), 158, 18, gold)
	} else if local.Offer.Token != 0 && !local.Dead && !snapshot.Victory && !snapshot.Defeat {
		centerText(Text("Reward saved until combat ends."), int32(rl.GetScreenWidth()/2), 130, 18, gold)
	}
	cx, cy := int32(rl.GetScreenWidth()/2), int32(rl.GetScreenHeight()/2)
	if snapshot.Defeat {
		panel(cx-280, cy-65, 560, 130, gold)
		centerText(Text("RUN OVER"), cx, cy-39, 32, gold)
		centerText(Text("Esc - leave and start a new run"), cx, cy+12, 20, white)
	} else if local.Dead {
		rl.DrawRectangle(0, 0, int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight()), color.RGBA{A: 100})
		centerText(Text("YOU DIED"), cx, cy-50, 48, color.RGBA{R: 220, G: 60, B: 55, A: 255})
		centerText(Text("Wait for the first visit to a fountain."), cx, cy+15, 20, white)
	}
	if snapshot.Victory {
		panel(cx-330, cy-80, 660, 160, gold)
		centerText(Text("DUNGEON COMPLETED"), cx, cy-44, 38, clericColor)
		centerText(Text("The group is victorious. Esc opens the exit menu."), cx, cy+22, 20, white)
	}
}
func (r *Renderer) drawAbilities(local protocol.PlayerState) {

	slots := []protocol.AbilitySlot{protocol.SlotQ, protocol.SlotE, protocol.SlotR}
	cx := int32(rl.GetScreenWidth() / 2)
	y := int32(rl.GetScreenHeight()) - 114
	panel(cx-310, y-10, 620, 110, uiBronze)

	for index := -1; index < 4; index++ {
		x := cx - 176 + int32(index)*120
		isDash := index == len(slots)
		key, label := "SPACE", Text("Dash")
		icon := 3
		var cost string
		cooldown := local.DashCooldown
		var lines []string
		if index < 0 {
			key, label, icon, cooldown = Text("LMB"), Text("Attack"), 5, local.AttackCooldown
			cost, lines = basicTooltip(local)
		} else if isDash {
			cost, lines = dashTooltip(local)
		} else {
			slot := slots[index]
			a := view.Assigned(local, slot)
			key, label = string(slot), Text(a.Name)
			cost = skillCost(a)
			icon = skillIcon[local.Skills[slot]]
			lines = skillTooltip(local, local.Skills[slot], a)
			if a.Name == "" {
				icon = -1
				label = Text("Empty")
				lines = []string{Text("Find a skill at a fountain.")}
				cost = ""
			}
			if a.Ordinary > 0 || a.Heavy > 0 {
				cells, maximum := local.Resources.Ordinary, local.Resources.MaxOrdinary
				if a.Heavy > 0 {
					cells, maximum = local.Resources.Heavy, local.Resources.MaxHeavy
				}
				cost = fmt.Sprintf(Text("Cells %d/%d"), cells, maximum)
			}
			cooldown = local.Cooldowns[slot]

		}
		hot := over(x, y, 112, 90)
		edge := uiBronze
		if hot {
			edge = gold
		}
		panel(x, y, 112, 90, edge)
		tint := classColor(local.Class)
		if isDash {
			tint = mist
		}
		if icon < 0 {
			tint = uiBronze
		}
		iconX := x + 56
		if isDash {
			iconX += 12
		}
		rl.DrawCircle(iconX, y+26, 23, ink)
		if icon >= 0 {
			spellIcon(iconX, y+26, local.Class, icon, tint)
		}
		if cooldown > 0 {
			rl.DrawRectangle(x+1, y+1, 110, 49, color.RGBA{5, 9, 16, 198})
			centerText(fmt.Sprintf("%.1f", cooldown), iconX, y+15, 22, gold)
		}
		drawText(key, x+6, y+5, 12, gold)
		fontSize := int32(16)
		for fontSize > 9 && textWidth(label, fontSize) > 106 {
			fontSize--
		}
		centerText(label, x+56, y+52, fontSize, white)
		centerText(cost, x+56, y+72, 14, mist)
		if hot {
			width := int32(rl.GetScreenWidth()) - 40
			size := int32(16)
			var widest int32
			for _, line := range lines {
				for size > 10 && textWidth(line, size) > width-30 {
					size--
				}
				widest = max(widest, textWidth(line, size))
			}
			width = min(width, widest+30)
			height := int32(len(lines))*22 + 20
			top := y - height - 22
			panel(cx-width/2, top, width, height, gold)
			for j, line := range lines {
				centerText(line, cx, top+13+int32(j)*22, size, white)
			}
		}
	}
}
