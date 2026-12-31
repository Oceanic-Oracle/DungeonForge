package render

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// No full-screen callouts or arena overlays: the current cast lives beside
// the boss HP. The same authoritative state supplies late joiners and replays.
func lichCastLabel(a p.LichAction) string {
	switch a {
	case p.LichIntro:
		return altarText("Materializing · untouchable", "Материализация · неуязвим")
	case p.LichVolley:
		return altarText("Soul volley", "Залп душ")
	case p.LichCurse:
		return altarText("Curse", "Проклятие")
	case p.LichTeleport:
		return altarText("Veil step", "Шаг сквозь завесу")
	case p.LichSummon:
		return altarText("Call the dead", "Призыв мёртвых")
	case p.LichCrystals:
		return altarText("Crystal ward", "Кристальный заслон")
	case p.LichDrain:
		return altarText("Soul drain · Strike the Lich or pull away", "Похищение души · Бейте Лича или отойдите")
	case p.LichRaise:
		return altarText("Raise the fallen", "Воскрешение слуг")
	case p.LichPrisonCast:
		return altarText("Bone prison", "Костяная тюрьма")
	case p.LichReap:
		return altarText("Soul harvest · Back away or dash through", "Жатва душ · Рывок сквозь волну или отход")
	case p.LichCollapse:
		return altarText("Fracturing crypt", "Обрушение склепа")
	case p.LichGrasp:
		return altarText("Bone grasp · Step aside", "Костяная хватка · Шаг в сторону")
	case p.LichThread:
		return altarText("Soul thread", "Нить душ")
	case p.LichGlide:
		return altarText("Gliding", "Парение")
	}
	return ""
}

// Keep cast and target-priority text independent. In phase II the actual
// living healers matter even during a different spell, and the ward never
// disappears from the UI merely because the Lich started his next cast.
type lichHUDInfo struct {
	boss           p.EnemyState
	cast, priority string
	warning        string
	castDanger     bool
	crystals       []p.EnemyState
	clerics        int
	healing        int
}

// Every volley windup names an actual locked fan; no local burst ordinal
// is simulated. Phase II/III relock their aim between successive fans.
func lichActiveCastLabel(k *p.LichState) string {
	if k == nil {
		return ""
	}
	if combat.LichCrossfire(k) {
		return altarText("Crossfire · Sidestep", "Перекрёстный залп · Шаг в сторону")
	}
	if k.Action == p.LichCurse && k.Phase == 3 {
		for _, z := range k.Zones {
			if z.Kind == p.LichCurse && z.Start == k.Start && z.Radius == config.LichCurseSideRadius {
				return altarText("Curse · Leave the seals", "Проклятие · Выйдите из печатей")
			}
		}
	}
	if k.Action == p.LichVolley && k.Phase >= 2 {
		return altarText("Soul volleys · Dodge the sequence", "Залпы душ · Уклоняйтесь от серии")
	}
	if k.Action == p.LichGrasp && len(k.Hands) > 1 {
		return altarText("Bone grasps · Dodge the sequence", "Костяные хватки · Уклоняйтесь от серии")
	}
	return lichCastLabel(k.Action)
}

func lichHUDTick(s p.Snapshot) float64 {
	if s.SwarmTick > 0 {
		return s.SwarmTick
	}
	return float64(s.Tick)
}

func activeReapWave(s p.Snapshot) bool {
	k := s.Lich
	if k == nil {
		return false
	}
	tick := lichHUDTick(s)
	for _, z := range k.Zones {
		if z.Kind == p.LichReap && z.Impact > 0 && tick >= float64(z.Impact) && tick <= float64(z.Impact+config.LichReapWaveTicks) && (z.End == 0 || tick < float64(z.End)) {
			return true
		}
	}
	return false
}

// The hand's real inclusive travel window is independent of its remaining
// fading mesh. The cast may have already switched to recovery or another
// action, but the moving hand is still able to catch a hero in its path.
func activeLichGrasp(s p.Snapshot) bool {
	if s.Lich == nil {
		return false
	}
	t := lichHUDTick(s)
	active := func(h p.LichHandState) bool {
		return h.Release > 0 && h.Finish >= h.Release && t >= float64(h.Release) && t <= float64(h.Finish) && (h.End == 0 || t < float64(h.End))
	}
	if len(s.Lich.Hands) > 0 {
		return slices.ContainsFunc(s.Lich.Hands, active)
	}
	return s.Lich.Hand != nil && active(*s.Lich.Hand)
}

// Only an actual, living and matching anchor is actionable. A scheduled
// summoning location, another enemy or a destroyed anchor is not a target.
func isLichThreadTarget(s p.Snapshot, e p.EnemyState) bool {
	if s.Lich == nil || s.Lich.Thread == nil {
		return false
	}
	t := s.Lich.Thread
	tick := lichHUDTick(s)
	return t.Anchor != 0 && t.Anchor == e.ID && t.End > t.Start && tick >= float64(t.Start) && tick < float64(t.End) && e.Kind == p.LichAnchor && e.Position.Distance(t.Position) <= .25 && !e.Dead && e.HP > 0
}
func liveThreadAnchor(s p.Snapshot, boss p.EnemyState) (p.EnemyState, bool) {
	for _, e := range s.Enemies {
		if e.RoomID == boss.RoomID && isLichThreadTarget(s, e) {
			return e, true
		}
	}
	return p.EnemyState{}, false
}

func activeLichThread(s p.Snapshot, boss p.EnemyState) bool {
	if _, ok := liveThreadAnchor(s, boss); !ok {
		return false
	}
	t := s.Lich.Thread
	return t.Active > 0 && t.End > t.Active && lichHUDTick(s) >= float64(t.Active)
}

type lichDangerCue struct {
	action      p.LichAction
	full, short string
}

// At most one extra row even when multiple independent hazards overlap.
// This compact combined instruction neither obscures the current spell
// nor lets a still-moving attack disappear when the caster changes action.
func lichDangerCues(s p.Snapshot, boss p.EnemyState) []lichDangerCue {
	var out []lichDangerCue
	if activeReapWave(s) {
		out = append(out, lichDangerCue{p.LichReap, altarText("Harvest wave · Dash through", "Волна жатвы · Рывок сквозь неё"), altarText("Wave: dash", "Жатва: рывок")})
	}
	if activeLichGrasp(s) {
		if len(s.Lich.Hands) > 1 {
			out = append(out, lichDangerCue{p.LichGrasp, altarText("Bone hands · Dodge sideways", "Костяные руки · Уходите в сторону"), altarText("Hands: step aside", "Руки: вбок")})
		} else {
			out = append(out, lichDangerCue{p.LichGrasp, altarText("Bone hand · Dodge sideways", "Костяная рука · Уйдите в сторону"), altarText("Hand: step aside", "Рука: вбок")})
		}
	}
	if activeLichThread(s, boss) {
		out = append(out, lichDangerCue{p.LichThread, altarText("Soul thread · Break anchor or leave line", "Нить душ · Разбейте якорь или уйдите с линии"), altarText("Thread: break anchor", "Нить: разбейте якорь")})
	}
	return out
}

func liveLichHUD(s p.Snapshot) (lichHUDInfo, bool) {
	var v lichHUDInfo
	k := s.Lich
	if k == nil || k.Phase < 1 || k.Phase > 3 {
		return v, false
	}
	for _, e := range s.Enemies {
		if e.ID == k.ID && e.Kind == p.Lich && !e.Dead && e.HP > 0 {
			v.boss = e
			break
		}
	}
	if v.boss.ID == 0 {
		return v, false
	}
	v.cast = lichActiveCastLabel(k)
	// Distinguish cast anticipation from an independently live hazard.
	v.castDanger = k.Action == p.LichReap || k.Action == p.LichGrasp
	if k.Action == p.LichPrisonCast {
		if k.PrisonLock > 0 && lichHUDTick(s) < float64(k.PrisonLock) {
			v.cast = altarText("Bone prison · Tracks the target", "Костяная тюрьма · Следит за целью")
		} else {
			v.cast = altarText("Bone prison · Dodge clear", "Костяная тюрьма · Уклонитесь")
			v.castDanger = true
		}
	}
	if _, ok := liveThreadAnchor(s, v.boss); ok && (v.cast == "" || k.Action == p.LichThread) {
		v.cast = altarText("Soul thread · Break the anchor", "Нить душ · Разбейте якорь")
	}
	cues := lichDangerCues(s, v.boss)
	if len(cues) > 0 {
		matchesCast := false
		for _, c := range cues {
			if c.action == k.Action {
				matchesCast = true
				break
			}
		}
		text := cues[0].full
		if len(cues) > 1 {
			var short []string
			for _, c := range cues {
				short = append(short, c.short)
			}
			text = strings.Join(short, " · ")
		}
		if v.cast == "" || matchesCast || k.Action == p.LichGlide || k.Action == p.LichRecover {
			v.cast = text
			v.castDanger = true
		} else {
			v.warning = text
		}
	}

	for _, e := range s.Enemies {
		if e.RoomID != v.boss.RoomID || e.Dead || e.HP <= 0 {
			continue
		}
		switch {
		case k.Immune && e.Kind == p.LichCrystal:
			v.crystals = append(v.crystals, e)
		case v.cast == "" && e.Kind == p.LichPrison:
			v.cast = altarText("Bone prison · Break the clasp", "Костяная тюрьма · Разбейте замок")
		case k.Phase == 2 && isLichHealer(s, e):
			v.clerics++
			if e.State == "heal" && e.HealTargetID == k.ID {
				v.healing++
			}
		}
	}
	slices.SortFunc(v.crystals, func(a, b p.EnemyState) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	// Count only existing clerics and crystals, not planned summons from cues.
	// Use a compact prescription across both locales at the minimum window.
	switch {
	case v.clerics > 0 && len(v.crystals) > 0:
		v.priority = fmt.Sprintf(altarText("Clerics first (%d) → Crystals (%d)", "Сначала клирики (%d) → кристаллы (%d)"), v.clerics, len(v.crystals))
	case v.clerics > 0:
		v.priority = fmt.Sprintf(altarText("Defeat the clerics (%d)", "Убейте клириков (%d)"), v.clerics)
	case len(v.crystals) > 0:
		v.priority = fmt.Sprintf(altarText("Shatter crystals (%d)", "Разбейте кристаллы (%d)"), len(v.crystals))
	case k.Immune:
		v.priority = altarText("Crystal ward", "Кристальный заслон")
	}
	return v, true
}

func isLichHealer(s p.Snapshot, e p.EnemyState) bool {
	k := s.Lich
	if k == nil || k.Phase != 2 || e.Kind != p.SkeletonCleric || e.Dead || e.HP <= 0 || !slices.Contains(k.Summons, e.ID) {
		return false
	}
	return slices.ContainsFunc(s.Enemies, func(b p.EnemyState) bool {
		return b.ID == k.ID && b.Kind == p.Lich && b.RoomID == e.RoomID && !b.Dead && b.HP > 0
	})
}

func (v lichHUDInfo) height() int32 {
	height := int32(49)
	if v.cast != "" {
		height += 20
	}
	if v.priority != "" {
		height += 20
	}
	if v.warning != "" {
		height += 20
	}
	return height
}

func lichHintY(s p.Snapshot, base int32) int32 {
	if v, ok := liveLichHUD(s); ok {
		return max(base, 9+v.height()+6)
	}
	return base
}

func lichBar(s p.Snapshot) {
	k := s.Lich
	v, ok := liveLichHUD(s)
	if !ok {
		return
	}
	e := v.boss
	width := min(int32(480), int32(rl.GetScreenWidth())-344)
	if width < 100 {
		return
	}
	x := int32(rl.GetScreenWidth()) - width - 20
	phase := [...]string{"I", "II", "III"}[k.Phase-1]
	tint := [...]uint32{0x5caa91, 0x7571be, 0xaf5b7f}[k.Phase-1]
	panel(x-6, 9, width+12, v.height(), uiBronze)
	title := fmt.Sprintf("%s   %s   ·   %.0f / %.0f", altarText("Lich", "Лич"), phase, e.HP, e.MaxHP)
	if k.Immune {
		title += altarText("  ·  Warded", "  ·  Заслон")
		tint = 0x85a4ba
	}
	caption(title, x+width/2, 14, width-6, 17, gold)
	if k.Action == p.LichIntro {
		tint = 0x9d7cbc
		bar(x, 35, width, 16, e.HP, e.MaxHP, rgb(tint))
	} else {
		bar(x, 35, width, 16, e.HP, e.MaxHP, rgb(tint))
	}
	for _, t := range [...]float32{config.LichSecond, config.LichThird} {
		pip := x + 2 + int32(float32(width-4)*t)
		rl.DrawRectangle(pip, 35, 2, 4, gold)
	}
	nextY := int32(55)
	if v.cast != "" {
		shade := mist
		if v.castDanger {
			shade = rgb(0xe4b7c8)
		}
		caption(v.cast, x+width/2, nextY, width-10, 16, shade)
		nextY += 20
	}
	if v.warning != "" {
		caption(v.warning, x+width/2, nextY, width-10, 16, rgb(0xe4b7c8))
		nextY += 20
	}
	if v.priority != "" {
		shade := rgb(0x9bdce0)
		if v.healing > 0 {
			shade = rgb(0xbde4a9)
		}
		caption(v.priority, x+width/2, nextY, width-10, 16, shade)
	}
}

// An unobtrusive objective marker only when the real ward crystal is
// beyond the viewport. The ray from the viewport centre is clipped to
// margins reserved for HUD, party, map shortcut and hotbar.
type lichWardMark struct {
	at, direction rl.Vector2
}

func clippedWardMark(pixel rl.Vector2, behind bool, w, h float32, previous []lichWardMark) (lichWardMark, bool) {
	return clippedWardMarkBelow(pixel, behind, w, h, 167, previous)
}
func clippedWardMarkBelow(pixel rl.Vector2, behind bool, w, h, topMargin float32, previous []lichWardMark) (lichWardMark, bool) {
	var m lichWardMark
	if !behind && pixel.X >= 10 && pixel.Y >= 10 && pixel.X <= w-10 && pixel.Y <= h-10 {
		return m, false
	}
	if w < 400 || h < 420 || math.IsNaN(float64(pixel.X)) || math.IsNaN(float64(pixel.Y)) || math.IsInf(float64(pixel.X), 0) || math.IsInf(float64(pixel.Y), 0) {
		return m, false
	}
	c := rl.Vector2{X: w / 2, Y: h / 2}
	d := rl.Vector2Subtract(pixel, c)
	if behind {
		d = rl.Vector2Scale(d, -1)
		pixel = rl.Vector2Add(c, d)
	}
	if rl.Vector2Length(d) < .01 {
		return m, false
	}
	d = rl.Vector2Normalize(d)
	left, right, top, bottom := float32(26), w-26, min(h/2-5, topMargin), h-136
	// Ray-box intersection without clamping the ray direction.
	tx, ty := float32(math.Inf(1)), float32(math.Inf(1))
	if d.X > 0 {
		tx = (right - c.X) / d.X
	} else if d.X < 0 {
		tx = (left - c.X) / d.X
	}
	if d.Y > 0 {
		ty = (bottom - c.Y) / d.Y
	} else if d.Y < 0 {
		ty = (top - c.Y) / d.Y
	}
	m.at = rl.Vector2Add(c, rl.Vector2Scale(d, min(tx, ty)))
	// At the left side, leave the party list free. Slide the marker down
	// the margin and recompute its pointing direction from the new anchor.
	if m.at.X < 300 && m.at.Y < 251 {
		m.at.X = left
		tx = 0 // slide subsequent overlaps along the left edge
		m.at.Y = min(bottom, float32(251))
	}
	// Leave space for the prior crystal's small chevron if both lie almost
	// in the same angular direction. At most two in the authoritative fight.
	for _, other := range previous {
		if rl.Vector2Distance(m.at, other.at) < 30 {
			if tx < ty {
				m.at.Y = min(bottom, max(top, m.at.Y-36))
				if m.at.X < 300 {
					m.at.Y = max(float32(251), m.at.Y)
				}
				if rl.Vector2Distance(m.at, other.at) < 30 {
					m.at.Y = min(bottom, other.at.Y+36)
				}
			} else {
				m.at.X = max(left, min(right, m.at.X+36))
				if rl.Vector2Distance(m.at, other.at) < 30 {
					m.at.X = max(left, other.at.X-36)
				}
			}
			if rl.Vector2Distance(m.at, other.at) < 30 {
				return lichWardMark{}, false
			}
		}
	}
	m.direction = rl.Vector2Normalize(rl.Vector2Subtract(pixel, m.at))
	if rl.Vector2Length(m.direction) < .01 {
		m.direction = d
	}
	return m, true
}

func lichWardMarks(s p.Snapshot, local p.PlayerState, camera rl.Camera3D, w, h float32) []lichWardMark {
	v, ok := liveLichHUD(s)
	if !ok || local.Dead || s.Defeat || s.Victory || !s.Lich.Immune || len(v.crystals) == 0 || v.boss.RoomID != local.RoomID || local.RoomID == "" {
		return nil
	}
	if !slices.ContainsFunc(s.Rooms, func(r p.RoomState) bool { return r.ID == local.RoomID && r.Visited }) {
		return nil
	}
	forward := rl.Vector3Normalize(rl.Vector3Subtract(camera.Target, camera.Position))
	out := make([]lichWardMark, 0, len(v.crystals))
	top := max(float32(167), float32(max(int32(64), 9+v.height()+6)+58))
	for _, e := range v.crystals {
		target := worldPosition(e.Position, .85)
		behind := rl.Vector3DotProduct(rl.Vector3Subtract(target, camera.Position), forward) <= 0
		pixel := rl.GetWorldToScreen(target, camera)
		if mark, ok := clippedWardMarkBelow(pixel, behind, w, h, top, out); ok {
			out = append(out, mark)
		}
	}
	return out
}

// Do not leave a partial floating name/health bar hanging off the screen,
// or cut across the fixed HUD, when a crystal, anchor or cleric stands near an edge.
// Its world-space mesh, visible ward tether, and objective marker remain.
func visibleLichObjectBar(s p.Snapshot, point rl.Vector2, labelWidth, w, h float32) bool {
	half := max(labelWidth/2+2, 28)
	box := rl.Rectangle{X: point.X - half, Y: point.Y - 17, Width: 2 * half, Height: 25}
	if box.X < 4 || box.X+box.Width > w-4 || box.Y < 4 || box.Y+box.Height > h-4 {
		return false
	}
	if rl.CheckCollisionRecs(box, rl.Rectangle{X: 12, Y: 12, Width: 306, Height: 96}) {
		return false
	}
	if v, ok := liveLichHUD(s); ok {
		wardWidth := min(float32(480), w-344)
		if rl.CheckCollisionRecs(box, rl.Rectangle{X: w - wardWidth - 26, Y: 6, Width: wardWidth + 12, Height: float32(v.height() + 6)}) {
			return false
		}
		// The map and training shortcuts move below this variable-height
		// panel. Leave their reserved rows clear in either locale.
		hintY := float32(max(int32(64), 9+v.height()+6))
		hints := rl.Rectangle{X: w - 160, Y: hintY - 2, Width: 156, Height: 23}
		if s.Training.Epoch != 0 {
			hints = rl.Rectangle{X: w - 300, Y: hintY - 2, Width: 296, Height: 47}
		}
		if rl.CheckCollisionRecs(box, hints) {
			return false
		}
	}
	return !rl.CheckCollisionRecs(box, hotbar(int(w), int(h)).bounds)
}

// If the model itself is visible just below the top HUD but the nameplate
// would overlap the shortcuts, put the entire plate beneath its pedestal.
// Nothing is drawn for an off-screen object.
func lichObjectBarPoint(s p.Snapshot, e p.EnemyState, labelWidth, height, w, h float32, camera rl.Camera3D) (rl.Vector2, bool) {
	point := rl.GetWorldToScreen(worldPosition(e.Position, height), camera)
	if visibleLichObjectBar(s, point, labelWidth, w, h) {
		return point, true
	}
	floor := rl.GetWorldToScreen(worldPosition(e.Position, 0), camera)
	if floor.X < 12 || floor.X > w-12 || floor.Y < 12 || floor.Y > h-12 {
		return rl.Vector2{}, false
	}
	floor.Y += 28
	return floor, visibleLichObjectBar(s, floor, labelWidth, w, h)
}

func (r *Renderer) drawLichWardMarkers(s p.Snapshot, local p.PlayerState) {
	if r.HideRunDialogs || r.HideInteraction || r.chart.open || UIBlocksAttack() {
		return
	}
	for _, mark := range lichWardMarks(s, local, r.camera, float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight())) {
		at, d := mark.at, mark.direction
		n := rl.Vector2{X: -d.Y, Y: d.X}
		tint := rgb(0x96d5df)
		// Dark backdrop + 10px diamond and an outward facing open tip.
		rl.DrawPoly(at, 4, 10, 0, rl.Fade(ink, .89))
		rl.DrawPolyLinesEx(at, 4, 7, 0, 1.5, tint)
		b := rl.Vector2Add(at, rl.Vector2Scale(d, 9))
		tip := rl.Vector2Add(at, rl.Vector2Scale(d, 17))
		for _, side := range []float32{-1, 1} {
			p := rl.Vector2Add(b, rl.Vector2Scale(n, side*4.5))
			rl.DrawLineEx(p, tip, 3, rl.Fade(ink, .85))
			rl.DrawLineEx(p, tip, 1.3, tint)
		}
	}
}
