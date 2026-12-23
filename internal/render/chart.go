package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type chartCamera struct {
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
func (r *Renderer) MapInput(blocked bool) bool {
	m := &r.chart
	if motion.unfocused {
		return m.open
	}
	captured := m.capture(blocked, rl.IsKeyPressed(rl.KeyM), rl.IsKeyPressed(rl.KeyEscape))
	if m.open {
		delta := rl.Vector2{}
		if rl.IsMouseButtonDown(rl.MouseButtonLeft) {
			delta = rl.GetMouseDelta()
		}
		m.move(rl.GetMouseWheelMove(), delta, rl.IsKeyPressed(rl.KeyC), r.floorAxes())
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
	drawText(tr("Expedition map", "Карта подземелья"), 34, 26, 26, gold)
	closeHint := tr("M / Esc   Close", "M / Esc   Закрыть")
	drawText(closeHint, w-34-textWidth(closeHint, 18), 31, 18, mist)
	centerText(tr("Wheel   Zoom       LMB + drag   Pan       C   Follow hero", "Колесо   Масштаб       ЛКМ + движение   Сдвиг       C   К герою"), w/2, h-48, 19, mist)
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
	labels := []string{tr("You", "Вы"), tr("Ally", "Союзник"), tr("Safe", "Безопасно"), tr("Combat", "Бой"), tr("Unexplored", "Неизвестно"), tr("Locked", "Закрыто"), tr("Path", "Путь"), tr("Fountain", "Фонтан"), tr("Claimed", "Получено"), tr("Chest", "Сундук")}
	drawText(tr("Legend", "Легенда"), right+20, 73, 20, gold)
	for i, label := range labels {
		y := int32(112 + i*33)
		if i >= 7 {
			y += 35
		}
		mark(right+28, y, [...]int{0, 1, 2, 3, 4, 5, 8, 6, 7, 9}[i])
		drawText(label, right+46, y-10, 18, rl.RayWhite)
	}
	drawText(tr("Rewards", "Награды"), right+20, 335, 20, gold)
}
