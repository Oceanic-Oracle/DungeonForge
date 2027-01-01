package render

import (
	"fmt"
	"image/color"
	"time"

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

// Reserve the opaque HUD first; the combat planner then packs the drawn
// labels and bars around it. The numbers use that same occupancy below.
func (r *Renderer) drawHealthBars(snapshot protocol.Snapshot, localIDs ...protocol.EntityID) []rl.Rectangle {
	w, h := float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight())
	localID := protocol.EntityID(0)
	if len(localIDs) != 0 {
		localID = localIDs[0]
	} else if len(snapshot.Players) != 0 {
		localID = snapshot.Players[0].ID
	}
	local, _ := LocalPlayer(snapshot, localID)
	viewed := spectator(snapshot, local)
	context := combatPlateContext{run: snapshot.RunID, epoch: snapshot.Training.Epoch, viewed: viewed.ID, room: viewed.RoomID, w: w, h: h}
	if context != r.plateContext {
		r.worldPlates.reset()
		r.numberPlates.reset()
		r.plateContext = context
	}
	reserved := plateHUDReserved(snapshot, w, h)
	if !local.Dead {
		reserved = append(reserved, effectBoxes(badges(local, frameTime(snapshot), snapshot))...)
	}
	if status, ok := r.campaignHordeHUD(snapshot, viewed.RoomID); ok {
		reserved = append(reserved, status.bounds(int32(w)))
	}
	if snapshot.King == nil && snapshot.Lich == nil {
		if label := visitedRoomLabel(snapshot, viewed.RoomID); label != "" {
			roomW := max(textWidth(label, 18), textWidth(r.regionLabel(viewed.RoomID), 14)) + 36
			reserved = append(reserved, rl.Rectangle{X: w - float32(roomW) - 16, Y: 14, Width: float32(roomW), Height: 46})
		}
	}
	if !r.HideRunDialogs && !r.HideInteraction && !r.chart.open && !UIBlocksAttack() {
		for _, mark := range lichWardMarks(snapshot, viewed, r.camera, w, h) {
			reserved = append(reserved, rl.Rectangle{X: mark.at.X - 20, Y: mark.at.Y - 20, Width: 40, Height: 40})
		}
	}
	if cryptKeyCollected(snapshot) && snapshot.Training.Epoch == 0 {
		y := float32(112 + 42*max(0, len(snapshot.Players)-1))
		if runSeed(r.Run, snapshot.WaitingHost != 0 && !r.WaitingWithoutCopy) != "" {
			y += 20
		}
		reserved = append(reserved, rl.Rectangle{X: 15, Y: y, Width: 292, Height: 31})
	}
	if local.Dead && !snapshot.Victory && !snapshot.Defeat {
		reserved = append(reserved, rl.Rectangle{X: w/2 - 340, Y: h - 90, Width: 680, Height: 76})
	}
	type plateVisual struct {
		enemy   protocol.EnemyState
		label   string
		tint    color.RGBA
		focused bool
	}
	visuals := map[protocol.EntityID]plateVisual{}
	players := map[protocol.EntityID]protocol.PlayerState{}
	ghosts := map[protocol.EntityID]protocol.PlayerState{}
	specs := make([]enemyPlateSpec, 0, len(snapshot.Enemies)+len(snapshot.Players)+len(snapshot.Ghosts))
	for _, player := range snapshot.Players {
		if player.Dead {
			continue
		}
		point := visibleActorAnchor(r.playerBarPoint(snapshot, player), rl.GetWorldToScreen(worldPosition(player.Position, 0), r.camera), w, h)
		spec := enemyPlateSpec{id: player.ID, anchor: point, width: 70, below: 8, priority: plateHero}
		if player.Conditions.Active(protocol.Fear, snapshot.Tick) {
			// The fear badge is a real warning, not decoration. Keep it with
			// its hero's health bar and account for its asymmetric footprint.
			spec.leftExtra, spec.above, spec.below, spec.priority = 25, 6, 14, plateAction
		}
		specs = append(specs, spec)
		players[player.ID] = player
	}
	for _, g := range snapshot.Ghosts {
		point := rl.GetWorldToScreen(worldPosition(g.Position, 2.25), r.camera)
		specs = append(specs, enemyPlateSpec{id: g.ID, anchor: point, width: 42, below: 5, priority: plateHero})
		ghosts[g.ID] = g
	}
	near := map[protocol.EntityID]rl.Vector2{}
	for _, enemy := range snapshot.Enemies {
		if enemy.Dead || enemy.State == protocol.Emerging || enemy.State == protocol.MimicSleeping || !gargoyleHasPlate(enemy) {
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
			label = altarText("Cleric", "Клирик")
			if enemy.State == "heal" {
				label = altarText("Cleric · healing!", "Клирик · лечит!")
				if isLichHealer(snapshot, enemy) && enemy.HealTargetID == snapshot.Lich.ID {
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
		case protocol.CaveSpider:
			label = altarText("Cave spider", "Пещерный паук")
			height = 1.18
			if enemy.Spider != nil {
				height += enemy.Spider.Lift
			}
			switch enemy.State {
			case protocol.SpiderCrouch:
				label = altarText("Pounce!", "Прыжок!")
			case protocol.SpiderSpit:
				label = altarText("Silk!", "Паутина!")
			}
		case protocol.BoneRat:
			height = .85
			label = Text("Bone rat")
		case protocol.Shieldbearer:
			label = altarText("Shieldbearer", "Щитоносец")
			switch enemy.State {
			case config.GuardBash:
				label = altarText("Shield bash!", "Удар щитом!")
			case config.GuardBreak:
				label = altarText("Guard broken", "Стойка сломана")
			case config.GuardOpen:
				label = altarText("Shield down", "Щит опущен")
			}
		case protocol.PossessedKnight:
			height = 2.61
			label = knightLabel(enemy, swarmTime(snapshot))
		case protocol.Gargoyle:
			height = 2.8
			label = gargLabel(enemy.State)
		case protocol.Spearman:
			label = spearHUDLabel(enemy, swarmTime(snapshot))
		case protocol.Necromancer, protocol.Mimic:
			label = darkLabel(enemy)
			height = 2.7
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
		case protocol.BoneGolem:
			height = 3.36
			label = altarText("Bone golem", "Костяной голем")
			if enemy.State == config.GolemSweep {
				label = altarText("Sweep!", "Размах!")
			} else if enemy.State == config.GolemSlam {
				label = altarText("Crush!", "Обвал!")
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
			label = zombiePlateLabel(enemy.FormerName, 116)
		case protocol.ExplodingSkull:
			label = Text("Exploding skull")
		}
		point := rl.GetWorldToScreen(worldPosition(enemy.Position, height), r.camera)
		fixed := enemy.Kind == protocol.LichCrystal || enemy.Kind == protocol.LichAnchor || enemy.Kind == protocol.LichPrison || isLichHealer(snapshot, enemy)
		if fixed {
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
		}
		priority, tint := enemyPlateStyle(enemy)
		if fixed {
			priority = max(priority, plateObjective)
		}
		if activeSpearPlate(enemy, swarmTime(snapshot)) {
			priority = plateThreat
		}
		spec := enemyPlateSpec{id: enemy.ID, anchor: point, width: 56, below: 7, priority: priority, canCompact: priority == 0, fixed: fixed}
		// Only the confirmed, visible creature at the edge may have a
		// clamped label when its elevated anchor projects outside. Keep
		// the old special limits for Lich objectives.
		if !fixed && !onPlateScreen(point, w, h) && enemy.RoomID == viewed.RoomID {
			spec.anchor = visibleActorAnchor(point, rl.GetWorldToScreen(worldPosition(enemy.Position, 0), r.camera), w, h)
		}
		if label != "" {
			spec.width = max(spec.width, float32(textWidth(label, 13)+10))
			spec.above = 18
		}
		if enemy.Trait != "" {
			spec.width = max(spec.width, float32(traitLabelWidth(enemy.Trait)))
			spec.above += 23
			spec.canCompact = false
		}
		if enemy.BoneShield > 0 {
			spec.below = 11
		}
		visuals[enemy.ID] = plateVisual{enemy: enemy, label: label, tint: tint}
		specs = append(specs, spec)
		if point.X >= 4 && point.X <= w-4 && point.Y >= 4 && point.Y <= h-4 {
			near[enemy.ID] = rl.GetWorldToScreen(worldPosition(enemy.Position, .35), r.camera)
		}
	}
	if !motion.unfocused && !r.HideInteraction && !r.chart.open && !UIBlocksAttack() {
		if id := focusedPlate(near, rl.GetMousePosition()); id != 0 {
			v := visuals[id]
			v.focused = true
			if v.label == "" {
				switch v.enemy.Kind {
				case protocol.SkeletonWarrior:
					v.label = altarText("Warrior", "Воин")
				case protocol.SkeletonArcher:
					v.label = altarText("Archer", "Лучник")
				}
			}
			visuals[id] = v
			for i := range specs {
				if specs[i].id == id {
					specs[i].priority = max(specs[i].priority, plateFocus)
					specs[i].canCompact = false
					if v.label != "" {
						specs[i].width = max(specs[i].width, float32(textWidth(v.label, 13)+10))
						specs[i].above = max(specs[i].above, 18)
						if v.enemy.Trait != "" {
							specs[i].above = 41
						}
					}
				}
			}
		}
	}
	placements := r.worldPlates.pack(specs, reserved, w, h, func(spec enemyPlateSpec, point rl.Vector2) bool {
		return visibleLichObjectBar(snapshot, point, float32(textWidth(visuals[spec.id].label, 13)), w, h)
	})
	// Leaders run under every backing plate, so a displaced warning cannot
	// scratch through another warning's text or obscure a fear icon.
	for _, placement := range placements {
		tint := visuals[placement.spec.id].tint
		if _, ok := players[placement.spec.id]; ok {
			tint = rgb(0x9debd3)
		}
		if _, ok := ghosts[placement.spec.id]; ok {
			tint = white
		}
		drawPlateLeader(placement, tint)
	}
	for _, placement := range placements {
		v := visuals[placement.spec.id]
		point := placement.point
		x, y := int32(point.X), int32(point.Y)
		if player, ok := players[placement.spec.id]; ok {
			if player.Conditions.Active(protocol.Fear, snapshot.Tick) {
				badgeIcon(protocol.Fear, x-49, y+4, rgb(0xe9a7ff))
			}
			r.hud.healthBar(player, x-35, y, 70, 8, rgb(0x41be55))
			continue
		}
		if g, ok := ghosts[placement.spec.id]; ok {
			bar(x-21, y, 42, 5, g.Resources.HP, g.Resources.MaxHP, white)
			continue
		}
		width := int32(56)
		if placement.compact {
			width = 44
		}
		if !placement.compact {
			if v.enemy.Trait != "" {
				ty := y
				if v.label != "" {
					ty -= 18
				}
				drawTraitLabel(v.enemy.Trait, x, ty)
			}
			if v.label != "" {
				labelW := max(int32(56), textWidth(v.label, 13)+10)
				rl.DrawRectangle(x-labelW/2, y-18, labelW, 18, rl.Fade(ink, .90))
				drawText(v.label, x-textWidth(v.label, 13)/2, y-16, 13, v.tint)
			}
		}
		if v.enemy.BoneShield > 0 {
			bar(x-width/2, y+7, width, 4, v.enemy.BoneShield, config.BoneShieldHP, rgb(0xbdeea1))
		}
		bar(x-width/2, y, width, 7, v.enemy.HP, v.enemy.MaxHP, color.RGBA{R: 210, G: 60, B: 50, A: 255})
		if v.focused {
			rl.DrawRectangleLines(x-width/2-2, y-1, width+4, 10, gold)
		} else if v.enemy.Kind == protocol.SkeletonCleric {
			rl.DrawRectangleLines(x-width/2, y, width, 7, rgb(0x9debd3))
		}
	}
	return r.worldPlates.used
}

func drawPlateLeader(placement enemyPlatePlacement, tint color.RGBA) {
	if rl.Vector2Distance(placement.point, placement.spec.anchor) < 1 {
		return
	}
	end := rl.Vector2{X: placement.point.X, Y: placement.point.Y + min(7, placement.spec.below)}
	rl.DrawLineEx(placement.spec.anchor, end, 1.4, rl.Fade(ink, .85))
	rl.DrawLineEx(placement.spec.anchor, end, .8, rl.Fade(tint, .75))
	if placement.spec.priority >= plateAction && rl.Vector2Distance(placement.point, placement.spec.anchor) >= 12 {
		rl.DrawCircleV(placement.spec.anchor, 2.4, rl.Fade(ink, .92))
		rl.DrawCircleV(placement.spec.anchor, 1.3, tint)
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
	r.drawHUDWithCompletion(snapshot, localID, messages, status, "")
}

func (r *Renderer) drawHUDWithCompletion(snapshot protocol.Snapshot, localID protocol.EntityID, messages []string, status, completion string) {
	completion = victoryCompletionNotice(snapshot, completion)
	local, ok := LocalPlayer(snapshot, localID)
	if !ok {
		if status != "" {
			drawText(status, 250, 350, 22, white)
		}
		return
	}
	choicePanel(15, 15, 300, 34, uiBronze)
	rewardLine(fmt.Sprintf(Text("%s  %s  Level %d"), local.Name, Text(config.Classes[local.Class].Name), local.Level), 165, 22, 276, 18, gold)
	partyY := 58
	if label := runSeed(r.Run, snapshot.WaitingHost != 0 && !r.WaitingWithoutCopy); label != "" {
		tint := gold
		if delayed := r.worldDataDelayLabel(snapshot, local, time.Now()); delayed != "" {
			label, tint = delayed, rgb(0xffcb91)
		}
		rewardLine(label, 165, 54, 296, 15, tint)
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
			r.drawResources(local)
			drawBadges(local, frameTime(snapshot), !r.HideInteraction && !motion.unfocused, snapshot)
			r.drawAbilities(local, frameTime(snapshot))
		}
		if !snapshot.Defeat && !snapshot.Victory {
			drawNavigationHints(snapshot)
		}
	}
	if !local.Dead && !snapshot.Defeat && !snapshot.Victory && snapshot.WaitingHost == 0 {
		messageY := int32(abilityPanel().Y) - 26
		width := min(436, int32(abilityPanel().X)-20)
		if width < 200 {
			width = min(436, int32(rl.GetScreenWidth()/2)-165)
			messageY = effectsTop(snapshot, local) - 26
		}
		shown := 0
		for index := len(messages) - 1; index >= 0 && shown < 3; index-- {
			if combatHint(messages[index]) {
				continue
			}
			shown++
			msg := playerRunNotice(messages[index], local.Class)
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
	if status != "" && completion == "" {
		centerText(Text(status), int32(rl.GetScreenWidth()/2), 110, 16, gold)
	}
	if text := visitedRoomLabel(snapshot, spectator(snapshot, local).RoomID); snapshot.King != nil {
		kingBar(snapshot)
		r.ritualHUD(snapshot, spectator(snapshot, local))
	} else if snapshot.Lich != nil {
		lichBar(snapshot)
		r.drawLichWardMarkers(snapshot, spectator(snapshot, local))
	} else if text != "" {
		area := r.regionLabel(spectator(snapshot, local).RoomID)
		w := max(textWidth(text, 18), textWidth(area, 14)) + 36
		x := int32(rl.GetScreenWidth()) - w - 16
		panel(x, 16, w, 42, uiBronze)
		if area != "" {
			centerText(area, x+w/2, 19, 14, mist)
			centerText(text, x+w/2, 35, 18, gold)
			r.drawGroundHint(snapshot, spectator(snapshot, local))
		} else {
			centerText(text, x+w/2, 28, 18, gold)
		}
	}
	r.drawHordeHUD(snapshot, spectator(snapshot, local).RoomID)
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
		uiWindow("defeat", func() { r.drawResults(snapshot) })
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
				drawVictoryTitle(cx, completion)
				return
			}
		}
		uiWindow("victory", func() { r.drawResultsWithCompletion(snapshot, completion) })
	}
}

// The cinematic title and its completion notice occupy distinct rows even
// when the first terminal snapshot is the last one received from a host.
func drawVictoryTitle(cx int32, completion string) {
	centerText(Text("DUNGEON COMPLETED"), cx, 112, 26, gold)
	drawCompletionNotice(completion, cx, 146, min(704, int32(rl.GetScreenWidth())-32))
}

// Combat-end is broadcast to the party. Resource recovery is personal UI:
// a hero without ordinary cells should not be told that another class recovered them.
func playerRunNotice(msg string, class protocol.ClassID) string {
	if class != protocol.Cleric {
		switch msg {
		case "Room cleared. Cleric recovers up to 2 ordinary cells.", "Room cleared. Cleric recovers 1 ordinary cell.":
			return altarText("Room cleared.", "Комната зачищена.")
		}
	}
	return runNotice(msg)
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
func combatHint(msg string) bool {
	switch msg {
	case "you are stunned", "you are afraid", "cannot attack", "cannot cast", "dash blocked", "empty slot", "cannot dash while slowed, rooted or stunned", "not enough mana", "not enough mana for dash", "not enough ordinary cells", "not enough heavy cells", "target out of reach", "no injured ally in range":
		return true
	}
	return strings.HasSuffix(msg, " is on cooldown")
}

func (r *Renderer) drawResources(local protocol.PlayerState) {
	p := abilityPanel()
	x, y, w := int32(p.X), int32(p.Y)-28, int32(p.Width)/2-4
	resources := local.Resources
	r.hud.healthBar(local, x, y, w, 22, rgb(0xbe3232))
	hp := fmt.Sprintf(Text("HP %.0f / %.0f"), resources.HP, resources.MaxHP)
	if local.TemporaryHP > 0 {
		hp += fmt.Sprintf("  +%.0f", local.TemporaryHP)
	}
	rewardLine(hp, x+w/2, y+3, w-10, 16, white)
	x += w + 8
	if resources.MaxMana > 0 {
		mw := w
		if resources.MaxOrdinary > 0 {
			mw = 132
		}
		bar(x, y, mw, 22, resources.Mana, resources.MaxMana, rgb(0x3769dc))
		rewardLine(fmt.Sprintf(Text("Mana %.0f / %.0f"), resources.Mana, resources.MaxMana), x+mw/2, y+3, mw-10, 16, white)
	}
	if resources.MaxOrdinary > 0 {
		mid, width := x+w/2, w-8
		if resources.MaxMana > 0 {
			w -= 136
			mid = x + 136 + w/2
			width = w - 8
		}
		panel(mid-w/2, y, w, 22, uiBronze)
		rewardLine(fmt.Sprintf(altarText("Cells %d/%d   Heavy %d/%d", "Ячейки %d/%d   Тяжёлые %d/%d"), resources.Ordinary, resources.MaxOrdinary, resources.Heavy, resources.MaxHeavy), mid, y+3, width, 16, white)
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
