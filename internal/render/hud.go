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
	rl.DrawRectangle(x, y, width, height, color.RGBA{R: 25, G: 27, B: 32, A: 230})
	if maximum > 0 {
		rl.DrawRectangle(x+2, y+2, int32(float32(width-4)*value/maximum), height-4, tint)
	}
	rl.DrawRectangleLines(x, y, width, height, color.RGBA{R: 130, G: 130, B: 135, A: 255})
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
			rl.DrawText(status, 250, 350, 22, white)
		}
		return
	}
	resources := local.Resources
	rl.DrawRectangle(15, 15, 300, 88, color.RGBA{R: 12, G: 14, B: 20, A: 220})
	rl.DrawText(fmt.Sprintf("%s  %s  Level %d", local.Name, local.Class, local.Level), 25, 20, 20, white)
	bar(25, 48, 270, 20, resources.HP, resources.MaxHP, color.RGBA{R: 190, G: 50, B: 50, A: 255})
	rl.DrawText(fmt.Sprintf("HP %.0f / %.0f", resources.HP, resources.MaxHP), 30, 50, 16, white)
	if resources.MaxMana > 0 {
		bar(25, 76, 270, 18, resources.Mana, resources.MaxMana, color.RGBA{R: 55, G: 105, B: 220, A: 255})
		rl.DrawText(fmt.Sprintf("Mana %.0f / %.0f", resources.Mana, resources.MaxMana), 30, 77, 15, white)
	} else {
		rl.DrawText("Ability cells are shown in the hotbar", 25, 78, 16, white)
	}
	partyY := 120
	for _, player := range snapshot.Players {
		if player.ID == localID {
			continue
		}
		rl.DrawText(fmt.Sprintf("%s (%s)", player.Name, player.Class), 22, int32(partyY), 17, classColor(player.Class))
		bar(22, int32(partyY+22), 220, 13, player.Resources.HP, player.Resources.MaxHP, color.RGBA{R: 65, G: 170, B: 75, A: 255})
		if player.Dead {
			rl.DrawText("DEAD", 250, int32(partyY+18), 15, color.RGBA{R: 230, G: 70, B: 60, A: 255})
		}
		partyY += 50
	}
	r.drawAbilities(local)
	messageY := int32(rl.GetScreenHeight()) - 230
	for index := len(messages) - 1; index >= 0 && index >= len(messages)-5; index-- {
		rl.DrawText(messages[index], 20, messageY, 18, white)
		messageY -= 22
	}
	if status != "" {
		rl.DrawRectangle(250, 12, 790, 32, color.RGBA{R: 15, G: 15, B: 20, A: 210})
		rl.DrawText(status, 260, 18, 18, color.RGBA{R: 240, G: 190, B: 90, A: 255})
	}
	for _, room := range snapshot.Rooms {
		if room.ID == local.RoomID {
			text := room.Name
			if room.State == "active" {
				text += fmt.Sprintf(" - enemies: %d", room.EnemiesLeft)
			}
			rl.DrawText(text, 850, 55, 22, white)
		}
	}
	for _, fountain := range snapshot.Fountains {
		if local.Position.Distance(fountain.Position) < 3 && !local.FountainUsed {
			rl.DrawText("F - activate fountain (one full restore + level)", 360, 130, 20, color.RGBA{R: 90, G: 210, B: 245, A: 255})
		}
	}
	if local.PendingUpgrade {
		r.drawUpgrade(local)
	}
	if local.Dead {
		rl.DrawRectangle(0, 0, int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight()), color.RGBA{A: 100})
		rl.DrawText("YOU DIED", 450, 270, 48, color.RGBA{R: 220, G: 60, B: 55, A: 255})
		rl.DrawText("The party respawns at its checkpoint after a group wipe.", 310, 335, 20, white)
	}
	if snapshot.Victory {
		rl.DrawRectangle(250, 180, 800, 180, color.RGBA{R: 10, G: 20, B: 16, A: 235})
		rl.DrawText("DUNGEON COMPLETED", 335, 220, 38, clericColor)
		rl.DrawText("The group is victorious. Esc opens the exit menu.", 350, 290, 20, white)
	}
}
func (r *Renderer) drawAbilities(local protocol.PlayerState) {
	definition := config.Classes[local.Class]
	slots := []protocol.AbilitySlot{protocol.SlotQ, protocol.SlotE, protocol.SlotR}
	y := int32(rl.GetScreenHeight()) - 92
	mouse := rl.GetMousePosition()
	for index := 0; index < 4; index++ {
		x := int32(340 + index*150)
		isDash := index == len(slots)
		label := "SPACE Dash"
		cost := fmt.Sprintf("%.0f mana", config.DashManaCost)
		cooldown := local.DashCooldown
		description := "Dash: unlimited fixed-distance evasive movement. Costs mana and has a cooldown."
		if !isDash {
			slot := slots[index]
			ability := definition.Abilities[slot]
			label = string(slot) + " " + ability.Name
			cost = ""
			if ability.Mana > 0 {
				cost = fmt.Sprintf("%.0f mana", ability.Mana)
			}
			if local.Class == protocol.Cleric {
				cells, maximum := local.Resources.Ordinary, local.Resources.MaxOrdinary
				if slot == protocol.SlotR {
					cells, maximum = local.Resources.Heavy, local.Resources.MaxHeavy
				}
				rl.DrawRectangle(x, y-30, 140, 24, color.RGBA{R: 20, G: 24, B: 32, A: 235})
				rl.DrawRectangleLines(x, y-30, 140, 24, classColor(local.Class))
				rl.DrawText(fmt.Sprintf("Cells %d/%d", cells, maximum), x+6, y-26, 16, white)
			}
			if slot == protocol.SlotR && !local.RUnlocked {
				label = string(slot) + " LOCKED"
			}
			cooldown = local.Cooldowns[slot]
			description = view.AbilityDescription(local.Class, slot)
		}
		rl.DrawRectangle(x, y, 140, 72, color.RGBA{R: 20, G: 24, B: 32, A: 235})
		rl.DrawRectangleLines(x, y, 140, 72, classColor(local.Class))
		rl.DrawText(label, x+6, y+7, 16, white)
		rl.DrawText(cost, x+6, y+32, 16, white)
		if cooldown > 0 {
			rl.DrawText(fmt.Sprintf("%.1fs", cooldown), x+48, y+48, 20, color.RGBA{R: 245, G: 145, B: 75, A: 255})
		}
		if int32(mouse.X) >= x && int32(mouse.X) <= x+140 && int32(mouse.Y) >= y && int32(mouse.Y) <= y+72 {
			tooltipX := x - 100
			rl.DrawRectangle(tooltipX, y-88, 640, 48, color.RGBA{R: 12, G: 16, B: 24, A: 245})
			rl.DrawText(description, tooltipX+8, y-74, 16, white)
		}
	}
	rl.DrawText("LMB attack | Q/E/R abilities | Space/Shift dash | F fountain | Esc menu", 340, y+78, 17, white)
}
func (r *Renderer) drawUpgrade(local protocol.PlayerState) {
	rl.DrawRectangle(250, 155, 800, 205, color.RGBA{R: 18, G: 23, B: 35, A: 245})
	rl.DrawText("LEVEL UP - choose one upgrade", 340, 175, 28, clericColor)
	rl.DrawText("1  +25 maximum health (does not heal)", 310, 225, 21, white)
	resource := "2  +1 maximum ordinary cell and refill it"
	if local.Class != protocol.Cleric {
		resource = "2  +20 maximum mana and restore 20 mana"
	}
	rl.DrawText(resource, 310, 265, 21, white)
	rl.DrawText("3  Unlock R, or improve its power by 25%", 310, 305, 21, white)
}
func (r *Renderer) drawMenu() {
	rl.DrawRectangle(350, 135, 600, 395, color.RGBA{R: 15, G: 18, B: 27, A: 245})
	rl.DrawText("SETTINGS / MENU", 450, 165, 32, white)
	rl.DrawText("Esc - return to game", 430, 230, 22, white)
	rl.DrawText(fmt.Sprintf("R - switch renderer (current: %s)", r.mode), 430, 280, 22, white)
	rl.DrawText("Renderer choice is saved automatically", 430, 315, 18, color.RGBA{R: 180, G: 185, B: 190, A: 255})
	rl.DrawText("X - exit client", 430, 365, 22, color.RGBA{R: 235, G: 110, B: 85, A: 255})
	rl.DrawText("The server simulation keeps running.", 430, 440, 19, color.RGBA{R: 180, G: 185, B: 190, A: 255})
}
