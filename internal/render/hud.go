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
	partyY := 120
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
		if local.Position.Distance(fountain.Position) <= config.InteractionRange && !local.FountainUsed {
			centerText(Text("F - activate fountain (one full restore + level)"), int32(rl.GetScreenWidth()/2), 130, 20, mist)
		}
	}
	if local.PendingUpgrade {
		r.drawUpgrade(local)
	}
	cx, cy := int32(rl.GetScreenWidth()/2), int32(rl.GetScreenHeight()/2)
	if local.Dead {
		rl.DrawRectangle(0, 0, int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight()), color.RGBA{A: 100})
		centerText(Text("YOU DIED"), cx, cy-50, 48, color.RGBA{R: 220, G: 60, B: 55, A: 255})
		centerText(Text("The party respawns at its checkpoint after a group wipe."), cx, cy+15, 20, white)
	}
	if snapshot.Victory {
		panel(cx-330, cy-80, 660, 160, gold)
		centerText(Text("DUNGEON COMPLETED"), cx, cy-44, 38, clericColor)
		centerText(Text("The group is victorious. Esc opens the exit menu."), cx, cy+22, 20, white)
	}
}
func (r *Renderer) drawAbilities(local protocol.PlayerState) {
	definition := config.Classes[local.Class]
	slots := []protocol.AbilitySlot{protocol.SlotQ, protocol.SlotE, protocol.SlotR}
	cx := int32(rl.GetScreenWidth() / 2)
	y := int32(rl.GetScreenHeight()) - 114
	panel(cx-250, y-10, 500, 110, uiBronze)

	for index := 0; index < 4; index++ {
		x := cx - 236 + int32(index)*120
		isDash := index == len(slots)
		key, label := "SPACE", Text("Dash")
		locked := false
		cost := fmt.Sprintf(Text("%.0f mana"), config.DashManaCost)
		cooldown := local.DashCooldown
		description := Text("Dash: unlimited fixed-distance evasive movement. Costs mana and has a cooldown.")
		if !isDash {
			slot := slots[index]
			ability := definition.Abilities[slot]
			key, label = string(slot), Text(ability.Name)
			cost = ""
			if ability.Mana > 0 {
				cost = fmt.Sprintf(Text("%.0f mana"), ability.Mana)
			}
			if local.Class == protocol.Cleric {
				cells, maximum := local.Resources.Ordinary, local.Resources.MaxOrdinary
				if slot == protocol.SlotR {
					cells, maximum = local.Resources.Heavy, local.Resources.MaxHeavy
				}
				cost = fmt.Sprintf(Text("Cells %d/%d"), cells, maximum)
			}
			if slot == protocol.SlotR && !local.RUnlocked {
				locked = true
			}
			cooldown = local.Cooldowns[slot]
			description = Text(view.AbilityDescription(local.Class, slot))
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
		if locked {
			tint = uiBronze
			cost = Text("LOCKED")
		}
		iconX := x + 56
		if isDash {
			iconX += 12
		}
		rl.DrawCircle(iconX, y+26, 23, ink)
		spellIcon(iconX, y+26, local.Class, index, tint)
		if cooldown > 0 {
			rl.DrawRectangle(x+1, y+1, 110, 49, color.RGBA{5, 9, 16, 198})
			centerText(fmt.Sprintf("%.1f", cooldown), iconX, y+15, 22, gold)
		}
		drawText(key, x+6, y+5, 12, gold)
		fontSize := int32(16)
		for fontSize > 11 && textWidth(label, fontSize) > 106 {
			fontSize--
		}
		centerText(label, x+56, y+52, fontSize, white)
		centerText(cost, x+56, y+72, 14, mist)
		if hot {
			width := int32(rl.GetScreenWidth()) - 40
			size := int32(16)
			for size > 10 && textWidth(description, size) > width-30 {
				size--
			}
			width = min(width, textWidth(description, size)+30)
			panel(cx-width/2, y-64, width, 42, gold)
			centerText(description, cx, y-51, size, white)
		}
	}
}
func (r *Renderer) drawUpgrade(local protocol.PlayerState) {
	rl.DrawRectangleGradientV(0, 0, int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight()), rgb(0x101f2a), rgb(0x060a11))
	x, y := int32(rl.GetScreenWidth()/2)-320, int32(rl.GetScreenHeight()/2)-103
	panel(x, y, 640, 205, gold)
	drawText(Text("LEVEL UP - choose one upgrade"), x+45, y+20, 28, clericColor)
	drawText(Text("1  +25 maximum health (does not heal)"), x+45, y+70, 21, white)
	resource := Text("2  +1 maximum ordinary cell and refill it")
	if local.Class != protocol.Cleric {
		resource = Text("2  +20 maximum mana and restore 20 mana")
	}
	drawText(resource, x+45, y+110, 21, white)
	drawText(Text("3  Unlock R, or improve its power by 25%"), x+45, y+150, 21, white)
}
