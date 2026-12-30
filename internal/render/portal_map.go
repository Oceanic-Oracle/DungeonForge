package render

import (
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"time"
)

func (r *Renderer) OpenPortalMap(from int) {
	r.chart = chartCamera{open: true, detached: true, portalFrom: from, scale: 1}
}
func (r *Renderer) InTransit() bool  { return r.transit.destination != 0 }
func (r *Renderer) PortalBusy() bool { return r.InTransit() || r.chart.open && r.chart.portalFrom != 0 }

// Fit discoveries in camera space. The regular map keeps manual pan/zoom.
func (r *Renderer) fitPortalMap(c view.Chart, w, h float32) {
	a := r.floorAxes()
	lo, hi := rl.Vector2{}, rl.Vector2{}
	for _, room := range c.Rooms {
		v := room.Bounds.Center().Sub(c.Hero)
		x, y := v.Dot(a.right), -v.Dot(a.forward)
		lo.X = min(lo.X, x)
		lo.Y = min(lo.Y, y)
		hi.X = max(hi.X, x)
		hi.Y = max(hi.Y, y)
	}
	r.chart.center = c.Hero.Add(a.unproject(rl.Vector2Scale(rl.Vector2Add(lo, hi), .5), 1))
	r.chart.scale = min(float32(5), (w-276)/(hi.X-lo.X+32), (h-188)/(hi.Y-lo.Y+32))
}

func (m chartCamera) selectable(id int) bool {
	return id > 0 && id <= 3 && id != m.portalFrom && m.active&(1<<id) != 0 && m.active&(1<<m.portalFrom) != 0
}
func (m chartCamera) portalHit(c view.Chart, proj mapProjection, mouse rl.Vector2, w float32) int {
	for i := 1; i <= 3; i++ {
		y := float32(107 + 82*(i-1))
		if m.selectable(i) && mouse.X >= w-181 && mouse.X <= w-29 && mouse.Y >= y && mouse.Y < y+67 {
			return i
		}
	}
	best, dist := 0, float32(23)
	for _, room := range c.Rooms {
		if !m.selectable(room.Portal) {
			continue
		}
		if d := rl.Vector2Distance(mouse, proj.point(room.Bounds.Center())); d < dist {
			best, dist = room.Portal, d
		}
	}
	return best
}
func (r *Renderer) PortalInput(s p.Snapshot, h p.PlayerState, enabled bool) int {
	if r.InTransit() {
		return r.transit.request(h, enabled, time.Now())
	}
	m := &r.chart
	if !m.open || m.portalFrom == 0 {
		return 0
	}
	if h.Portal != m.portalFrom || h.Dead || s.RunID != r.runID {
		m.open = false
		return 0
	}
	if !enabled || motion.unfocused {
		m.pressed = 0
		return 0
	}
	c := view.Discover(r.dungeon, s, h.ID)
	w, height := float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight())
	r.fitPortalMap(c, w, height)
	m.active = s.ActivePortals
	mouse := rl.GetMousePosition()
	hover := m.portalHit(c, r.chartProjection(w, height), mouse, w)
	if rl.IsMouseButtonPressed(rl.MouseButtonRight) {
		m.open = false
		return 0
	}
	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		m.pressed, m.pressAt = hover, mouse
	}
	dest := 0
	if rl.IsMouseButtonReleased(rl.MouseButtonLeft) && m.pressed == hover && rl.Vector2Distance(mouse, m.pressAt) < 9 {
		dest = hover
	}
	for i, key := range []int32{rl.KeyOne, rl.KeyTwo, rl.KeyThree} {
		if m.selectable(i+1) && rl.IsKeyPressed(key) {
			dest = i + 1
		}
	}
	if dest != 0 {
		m.open = false
		r.transit = portalTransit{start: time.Now(), destination: dest, from: h.Portal, previous: h.PortalTick}
	}
	return 0
}

func (r *Renderer) drawPortalChoices(c view.Chart, proj mapProjection, w, h int32) {
	m := r.chart
	hover := m.portalHit(c, proj, rl.GetMousePosition(), float32(w))
	cyan := rgb(0x86edff)
	seen := [4]bool{}
	for _, room := range c.Rooms {
		i := room.Portal
		if i < 1 || i > 3 {
			continue
		}
		seen[i] = true
		pt := proj.point(room.Bounds.Center())
		x, y := int32(pt.X), int32(pt.Y)
		accent := mist
		if m.selectable(i) {
			accent = cyan
		}
		if i == m.portalFrom {
			accent = gold
		}
		if hover == i {
			accent = white
			rl.DrawCircle(x, y, 24, rl.Fade(cyan, .25))
		}
		rl.DrawCircle(x, y, 18, ink)
		rl.DrawCircleLines(x, y, 18, accent)
		rl.DrawCircleLines(x, y, 15, accent)
		centerText(fmt.Sprint(i), x, y-11, 21, accent)
	}
	x := w - 181
	caption(altarText("Portals", "Порталы"), x+76, 72, 148, 21, gold)
	available := false
	for i := 1; i <= 3; i++ {
		y := int32(107 + (i-1)*82)
		label, accent := altarText("Unknown", "Не найден"), mist
		switch {
		case i == m.portalFrom:
			label, accent = altarText("You are here", "Вы здесь"), gold
		case m.selectable(i):
			label, accent = altarText("Travel", "Перейти"), cyan
			available = true
		case seen[i]:
			label = altarText("Charging", "Заряжается")
		}
		if i == hover {
			accent = white
		}
		panel(x, y, 152, 67, accent)
		if i == hover {
			rl.DrawRectangle(x+2, y+2, 148, 63, rl.Fade(cyan, .18))
		}
		caption(fmt.Sprintf(altarText("Portal %d", "Портал %d"), i), x+76, y+8, 144, 18, accent)
		caption(label, x+76, y+35, 144, 17, accent)
	}
	hint := altarText("Click a portal or press its number", "Нажмите на портал или выберите его цифрой")
	if !available {
		hint = altarText("Discover another portal to travel", "Для перехода найдите ещё один зал с порталом")
	}
	caption(hint, w/2, h-48, w-48, 19, mist)
}
