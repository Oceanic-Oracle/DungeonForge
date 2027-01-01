package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type chartCamera struct {
	portalFrom     int
	active         uint8
	pressed        int
	pressAt        rl.Vector2
	open, detached bool
	center         protocol.Vec2
	scale          float32
}

// Capture the closing frame too, including simultaneous clicks and wheel input.
func (m *chartCamera) capture(blocked, toggle, escape bool) bool {
	if blocked {
		m.open = false
		return false
	}
	if m.open && (toggle || escape) {
		m.open = false
		return true
	}
	if toggle && !escape {
		*m = chartCamera{open: true, scale: 10}
	}
	return m.open
}

// A portal destination picker owns the same fixed numeric selectors as
// other choice windows. Outside that picker every map/pause binding is live.
func chartBindingEdges(b config.Bindings, picking bool, keyPressed func(int32) bool) (toggle, escape bool) {
	if picking {
		return choiceBindingPressed(b, config.BindMap, keyPressed), pauseBindingPressed(b, true, keyPressed)
	}
	return bindingActive(b, config.BindMap, false, keyPressed, nil), pauseBindingPressed(b, false, keyPressed)
}

// The destination picker must not advertise a fixed destination number as
// a close key. Ordinary map labels still show every configured map binding.
func chartCloseHint(picking bool) string {
	keys := activeBindings[config.BindMap]
	if picking {
		for i, key := range keys {
			if code, ok := bindKeyboard[key]; ok && choiceNumberKey(code) {
				keys[i] = ""
			}
		}
	}
	label := bindingLabels(keys)
	if label != "" {
		label += " / "
	}
	return label + "Esc   " + altarText("Close", "Закрыть")
}

func (r *Renderer) MapInput(blocked bool) bool {
	m := &r.chart
	if motion.unfocused {
		return m.open
	}
	toggle, escape := false, false
	if !bindingCaptureSuppress {
		toggle, escape = chartBindingEdges(activeBindings, m.open && m.portalFrom != 0, rl.IsKeyPressed)
	}
	captured := m.capture(blocked, toggle, escape)
	if m.open && m.portalFrom == 0 {
		delta := rl.Vector2{}
		if rl.IsMouseButtonDown(rl.MouseButtonLeft) {
			delta = rl.GetMouseDelta()
		}
		m.move(rl.GetMouseWheelMove(), delta, BindPressed(config.BindMapCenter, false), r.floorAxes())
	}
	return captured
}
func (m *chartCamera) move(wheel float32, delta rl.Vector2, home bool, axes floorAxes) {
	m.scale = max(.6, min(24, m.scale*float32(math.Pow(1.2, float64(wheel)))))
	if delta != (rl.Vector2{}) {
		m.detached = true
		m.center = m.center.Sub(axes.unproject(delta, m.scale))
	}
	if home {
		m.detached = false
	}
}
func (r *Renderer) MapOverlay(s protocol.Snapshot, id protocol.EntityID) func() {
	if !r.chart.open || s.RunID != r.runID {
		return nil
	}
	if s.Training.Epoch != 0 {
		hero, _ := LocalPlayer(s, id)
		return func() { uiWindow("training.map", func() { r.trainingMap(hero) }) }
	}
	c := view.Discover(r.dungeon, s, id)
	r.chart.active = s.ActivePortals
	if r.chart.portalFrom != 0 {
		r.fitPortalMap(c, float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight()))
	}
	if !r.chart.detached {
		r.chart.center = c.Hero
	}
	return func() { uiWindow("map", func() { r.drawChart(c) }) }
}

func (r *Renderer) drawChart(c view.Chart) {
	w, h := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	right := w - 190
	m := r.chartProjection(float32(w), float32(h))
	point := m.point
	line := func(a, b rl.Vector2, width float32, col color.RGBA) { rl.DrawLineEx(a, b, width, col) }
	teal := color.RGBA{85, 192, 178, 255}
	red := color.RGBA{254, 107, 85, 255}
	blue := color.RGBA{107, 184, 255, 255}
	floor := color.RGBA{32, 66, 74, 255}
	dark := color.RGBA{11, 20, 31, 255}
	rl.DrawRectangle(0, 0, w, h, color.RGBA{5, 10, 16, 210})
	choicePanel(16, 16, w-32, h-32, uiBronze)
	tr := func(en, ru string) string {
		if russian {
			return ru
		}
		return en
	}
	picking := r.chart.portalFrom != 0
	title := tr("Expedition map", "Карта подземелья")
	if picking {
		title = tr("Choose a portal", "Выберите портал")
	}
	drawText(title, 34, 26, 26, gold)
	closeHint := chartCloseHint(picking)
	drawText(closeHint, w-34-textWidth(closeHint, 18), 31, 18, mist)
	if !picking {
		caption(tr("Wheel to zoom   ·   Drag to pan   ·   ", "Колесо — масштаб   ·   ЛКМ — сдвиг   ·   ")+BindLabel(config.BindMapCenter)+" — "+tr("Follow hero", "к герою"), w/2, h-48, w-48, 19, mist)
	}
	rl.BeginScissorMode(26, 62, right-26, h-124)
	rl.DrawRectangle(26, 62, right-26, h-124, dark)
	grid := color.RGBA{23, 36, 49, 255}
	spacing := m.scale * 10
	for spacing < 32 {
		spacing *= 2
	}
	origin := point(protocol.Vec2{})
	for x := float32(math.Mod(float64(origin.X), float64(spacing))); x < float32(right); x += spacing {
		rl.DrawLine(int32(x), 62, int32(x), h-62, grid)
	}
	for y := float32(math.Mod(float64(origin.Y), float64(spacing))); y < float32(h-62); y += spacing {
		rl.DrawLine(26, int32(y), right, int32(y), grid)
	}
	for _, r := range c.Rooms {
		fill, edge := floor, teal
		if r.Region != 0 {
			fill = uiMix(floor, regionTint(r.Region), .18)
		}
		if r.Fighting {
			fill, edge = color.RGBA{86, 40, 44, 255}, red
		}
		m.drawRect(r.Bounds, fill, edge, 2)
		if r.Fighting {
			p := point(r.Bounds.Center())
			centerText("!", int32(p.X), int32(p.Y)-22, 20, red)
		}
	}
	for _, l := range c.Links {
		m.drawRect(l, rgb(0x926b41), gold, 1)
	}
	for _, pos := range c.Columns {
		rl.DrawCircleV(point(pos), max(1.5, .72*m.scale), dark)
	}
	for _, e := range c.Exits {
		a, b := point(e.From), point(e.Tip)
		line(a, b, e.Width*m.scale, uiBronze)
		rl.DrawCircleV(b, 8, dark)
		centerText("?", int32(b.X), int32(b.Y)-10, 19, gold)
	}
	for _, g := range c.Doors {
		a, b := point(g.A), point(g.B)
		if g.Closed {
			line(a, b, 5, red)
		} else {
			line(a, rl.Vector2Lerp(a, b, .24), 4, teal)
			line(b, rl.Vector2Lerp(b, a, .24), 4, teal)
		}
	}
	mark := func(x, y int32, kind int) {
		p := rl.Vector2{X: float32(x), Y: float32(y)}
		switch kind {
		case 0:
			rl.DrawCircleV(p, 9, dark)
			rl.DrawCircleV(p, 6, gold)
		case 1:
			rl.DrawRectangle(x-6, y-6, 13, 13, dark)
			rl.DrawRectangle(x-4, y-4, 9, 9, blue)
		case 2:
			rl.DrawRectangleLines(x-7, y-6, 15, 12, teal)
		case 3:
			centerText("!", x, y-11, 21, red)
		case 4:
			centerText("?", x, y-11, 21, gold)
		case 5:
			rl.DrawRectangle(x-8, y-2, 16, 4, red)
		case 9:
			rl.DrawRectangle(x-8, y-6, 16, 12, gold)
			rl.DrawRectangle(x-8, y-2, 16, 2, ink)
			rl.DrawRectangle(x-2, y-2, 4, 5, ink)
		case 10: // Awakening altar: a lit stone between two steps.
			rl.DrawRectangle(x-8, y+5, 16, 3, gold)
			rl.DrawRectangle(x-5, y+2, 10, 3, uiBronze)
			rl.DrawPoly(rl.Vector2{X: p.X, Y: p.Y - 3}, 4, 5, 0, rgb(0xb9f1cc))
		case 11: // Morgrave's broad, single blade and crossguard.
			a := rl.Vector2{X: p.X - 6, Y: p.Y + 7}
			b := rl.Vector2{X: p.X + 6, Y: p.Y - 7}
			line(a, b, 3, rgb(0x88cede))
			line(rl.Vector2{X: p.X - 7, Y: p.Y + 1}, rl.Vector2{X: p.X, Y: p.Y + 7}, 2, gold)
		case 12: // The Lich's spectral staff.
			tint := rgb(0xc899ea)
			line(rl.Vector2{X: p.X - 3, Y: p.Y + 8}, rl.Vector2{X: p.X + 1, Y: p.Y - 4}, 2, tint)
			rl.DrawPoly(rl.Vector2{X: p.X + 2, Y: p.Y - 5}, 4, 5, 0, tint)
			rl.DrawCircleV(rl.Vector2{X: p.X + 2, Y: p.Y - 5}, 2, dark)
		case 13:
			rl.DrawCircleV(p, 10, rgb(0x87e3ff))
			rl.DrawCircleV(p, 8, rgb(0x30245d))
		case 8:
			rl.DrawRectangle(x-9, y-2, 18, 4, gold)
		case 6, 7:
			col := teal
			if kind == 7 {
				col = mist
			}
			rl.DrawPoly(p, 4, 10, 0, col)
			rl.DrawPoly(p, 4, 7, 0, dark)
			if kind == 6 {
				rl.DrawCircleV(p, 3, teal)
			} else {
				rl.DrawLine(x-6, y+6, x+6, y-6, mist)
			}
		}
	}
	// Keep hero coordinates exact. At overview scale shrink the party
	// symbols and move overlapping spring badges beside the party.
	hero := point(c.Hero)
	party := []rl.Vector2{hero}
	for _, pos := range c.Allies {
		party = append(party, point(pos))
	}
	drawLandmark := func(pos protocol.Vec2, kind int) {
		b := point(pos)
		// In combat the exclamation sits above center; landmarks sit below it.
		b.Y += 4
		for _, q := range party {
			if rl.Vector2Distance(b, q) < 16 {
				offset := rl.Vector2Add(b, rl.Vector2{X: -13, Y: 13})
				line(b, offset, 1, mist)
				b = offset
				break
			}
		}
		mark(int32(b.X), int32(b.Y), kind)
	}
	for _, pos := range c.Altars {
		drawLandmark(pos, 10)
	}
	for _, boss := range c.Bosses {
		kind := 11
		if boss.Kind == protocol.Lich {
			kind = 12
		}
		drawLandmark(boss.Position, kind)
	}
	for _, pos := range c.Chests {
		b := point(pos)
		for _, q := range party {
			if rl.Vector2Distance(b, q) < 18 {
				offset := rl.Vector2Add(b, rl.Vector2{X: -16, Y: -16})
				line(b, offset, 1, gold)
				b = offset
				break
			}
		}
		mark(int32(b.X), int32(b.Y), 9)
	}
	for _, f := range c.Springs {
		p := point(f.Position)
		for _, q := range party {
			if rl.Vector2Distance(p, q) < 15 {
				offset := rl.Vector2Add(p, rl.Vector2{X: 15, Y: -15})
				line(p, offset, 1, mist)
				p = offset
				break
			}
		}
		if f.Used {
			mark(int32(p.X), int32(p.Y), 7)
		} else {
			mark(int32(p.X), int32(p.Y), 6)
		}
	}
	for _, room := range c.Rooms {
		if room.Portal == 0 || picking {
			continue
		}
		pos := point(room.Bounds.Center())
		x, y := int32(pos.X)+17, int32(pos.Y)+13
		if r.chart.active&(1<<room.Portal) != 0 {
			mark(x, y, 13)
		} else {
			rl.DrawCircle(x, y, 10, dark)
			rl.DrawCircleLines(x, y, 10, mist)
		}
		centerText(string(rune('0'+room.Portal)), x, y-8, 16, white)
	}
	for _, p := range party[1:] {
		if rl.Vector2Distance(p, hero) < 12 {
			rl.DrawRectangleLines(int32(p.X)-10, int32(p.Y)-10, 21, 21, blue)
		} else if m.scale < 2 {
			rl.DrawRectangle(int32(p.X)-3, int32(p.Y)-3, 7, 7, blue)
		} else {
			mark(int32(p.X), int32(p.Y), 1)
		}
	}
	if m.scale < 2 {
		rl.DrawCircleV(hero, 5, dark)
		rl.DrawCircleV(hero, 4, gold)
	} else {
		mark(int32(hero.X), int32(hero.Y), 0)
	}
	rl.EndScissorMode()
	if picking {
		r.drawPortalChoices(c, m, w, h)
		return
	}
	labels := []string{tr("You", "Вы"), tr("Ally", "Союзник"), tr("Safe", "Безопасно"), tr("Combat", "Бой"), tr("Unexplored", "Неизвестно"), tr("Locked", "Закрыто"), tr("Path", "Путь"), tr("Portal", "Портал"), tr("Fountain", "Фонтан"), tr("Claimed", "Получено"), tr("Chest", "Сундук"), tr("Altar", "Алтарь"), tr("Morgrave", "Моргрейв"), tr("Lich", "Лич")}
	drawText(tr("Legend", "Легенда"), right+20, 73, 20, gold)
	// Fit every symbol and category heading at 800×540.
	step := min(int32(31), max(int32(20), (h-204)/int32(len(labels))))
	for i, label := range labels {
		y := int32(108) + int32(i)*step
		if i >= 8 {
			y += 24
		}
		if i >= 12 {
			y += 24
		}
		if i == 8 {
			drawText(tr("Rewards", "Награды"), right+20, y-29, 17, gold)
		}
		if i == 12 {
			drawText(tr("Bosses", "Боссы"), right+20, y-29, 17, gold)
		}
		mark(right+28, y, [...]int{0, 1, 2, 3, 4, 5, 8, 13, 6, 7, 9, 10, 11, 12}[i])
		drawText(label, right+46, y-9, 17, rl.RayWhite)
	}
}
