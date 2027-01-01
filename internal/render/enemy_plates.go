package render

import (
	"image/color"
	"slices"
	"strings"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Priority affects presentation only, never the chosen combat target.
const (
	plateOrdinary  = 0
	plateState     = 2
	plateFocus     = 3
	plateHero      = 4
	plateObjective = 5
	plateAction    = 6
	plateThreat    = 7
)

const plateReach = 75 // maximum screen-space relocation from the source

// Every label keeps a nearby world-space anchor. Store only its relative
// layout (not text or position from an older server snapshot).
type enemyPlateSpec struct {
	id                  p.EntityID
	anchor              rl.Vector2
	width, above, below float32
	leftExtra           float32 // e.g. the fear and absorption icons
	priority            int
	canCompact, fixed   bool
}
type enemyPlatePlacement struct {
	spec    enemyPlateSpec
	point   rl.Vector2
	box     rl.Rectangle
	compact bool
}

func plateBox(s enemyPlateSpec, q rl.Vector2, compact bool) rl.Rectangle {
	width, above := s.width, s.above
	if compact {
		width, above = 44, 0
	}
	const gap = float32(3)
	return rl.Rectangle{X: q.X - width/2 - gap - s.leftExtra, Y: q.Y - above - gap, Width: width + 2*gap + s.leftExtra, Height: above + s.below + 2*gap}
}

func overlapPlate(a, b rl.Rectangle) bool {
	return a.X < b.X+b.Width && a.X+a.Width > b.X && a.Y < b.Y+b.Height && a.Y+a.Height > b.Y
}

// Occupancy includes an inset and the drawn shadow/outline. When a longer
// label or an edge moves, fit the candidate as a single unit, not its text
// independently of the bar. No markers for off-screen actors.
func screenPlate(s enemyPlateSpec, offset rl.Vector2, compact bool, w, h float32) (rl.Vector2, rl.Rectangle, bool) {
	q := rl.Vector2Add(s.anchor, offset)
	box := plateBox(s, q, compact)
	if box.Width > w-8 || box.Height > h-8 {
		return q, box, false
	}
	q.X += max(4-box.X, 0) - max(box.X+box.Width-w+4, 0)
	q.Y += max(4-box.Y, 0) - max(box.Y+box.Height-h+4, 0)
	dx, dy := q.X-s.anchor.X, q.Y-s.anchor.Y
	// Negated comparisons also reject non-finite projections.
	return q, plateBox(s, q, compact), dx*dx+dy*dy <= plateReach*plateReach
}

type combatPlateContext struct {
	run, epoch uint64
	viewed     p.EntityID
	room       p.RoomID
	w, h       float32
}

type plateSlot struct {
	spec    enemyPlateSpec
	offset  rl.Vector2
	compact bool
}

type plateLayout struct {
	previous, next map[p.EntityID]plateSlot
	items          []enemyPlateSpec
	out            []enemyPlatePlacement
	used           []rl.Rectangle
}

func (l *plateLayout) reset() {
	clear(l.previous)
	clear(l.next)
	l.out = l.out[:0]
	l.used = l.used[:0]
}

func (l *plateLayout) pack(specs []enemyPlateSpec, reserved []rl.Rectangle, w, h float32, visibleFixed func(enemyPlateSpec, rl.Vector2) bool) []enemyPlatePlacement {
	// Stable regardless of unordered server maps or vertical movement.
	l.items = append(l.items[:0], specs...)
	slices.SortFunc(l.items, func(a, b enemyPlateSpec) int {
		if a.priority != b.priority {
			return b.priority - a.priority
		}
		if a.id < b.id {
			return -1
		}
		if a.id > b.id {
			return 1
		}
		return 0
	})
	l.used = append(l.used[:0], reserved...)
	l.out = l.out[:0]
	if l.previous == nil {
		l.previous = make(map[p.EntityID]plateSlot)
		l.next = make(map[p.EntityID]plateSlot)
	}
	clear(l.next)
	for _, spec := range l.items {
		if !onPlateScreen(spec.anchor, w, h) {
			continue
		}
		try := func(offset rl.Vector2, compact bool, breathing float32) bool {
			if compact && (!spec.canCompact || spec.fixed) {
				return false
			}
			q, box, ok := screenPlate(spec, offset, compact, w, h)
			if !ok || spec.fixed && visibleFixed != nil && !visibleFixed(spec, q) {
				return false
			}
			test := rl.Rectangle{X: box.X - breathing, Y: box.Y - breathing, Width: box.Width + 2*breathing, Height: box.Height + 2*breathing}
			for _, r := range l.used {
				if overlapPlate(r, test) {
					return false
				}
			}
			l.used = append(l.used, box)
			l.out = append(l.out, enemyPlatePlacement{spec: spec, point: q, box: box, compact: compact})
			// Store the proposed offset, not the clamped point at the old edge.
			l.next[spec.id] = plateSlot{spec: spec, offset: offset, compact: compact}
			return true
		}
		// Keep the previous slot while it is free. Reclaim the natural full
		// plate only when there is a small extra margin, so one-pixel camera
		// motion around a collision boundary cannot toggle rows every frame.
		if old, ok := l.previous[spec.id]; ok && old.spec.fixed == spec.fixed && old.spec.canCompact == spec.canCompact && old.spec.priority == spec.priority {
			if (old.offset != (rl.Vector2{}) || old.compact) && try(rl.Vector2{}, false, 5) {
				continue
			}
			if try(old.offset, old.compact, 0) {
				continue
			}
		}
		if try(rl.Vector2{}, false, 0) {
			continue
		}
		compact := spec.canCompact && !spec.fixed
		if compact && try(rl.Vector2{}, true, 0) {
			continue
		}
		// A bounded, deterministic search. Height-aware nearby rows avoid
		// losing a long instruction merely because the old fixed offsets
		// were a few pixels too short. Only true ordinary plates abbreviate.
		step := min(float32(38), max(float32(14), plateBox(spec, spec.anchor, compact).Height))
		placed := false
		for _, offset := range [...]rl.Vector2{
			{Y: -step}, {X: -26}, {X: 26}, {Y: step},
			{X: -38, Y: -step}, {X: 38, Y: -step}, {X: -38, Y: step}, {X: 38, Y: step},
			{Y: -2 * step}, {Y: 2 * step}, {X: -48}, {X: 48},
			{X: -48, Y: -step}, {X: 48, Y: -step}, {X: -48, Y: step}, {X: 48, Y: step},
			{Y: -64}, {Y: 64}, {X: -70}, {X: 70},
			{X: -60, Y: -30}, {X: 60, Y: -30}, {X: -60, Y: 30}, {X: 60, Y: 30},
			{X: -25, Y: -64}, {X: 25, Y: -64}, {X: -25, Y: 64}, {X: 25, Y: 64},
		} {
			if try(offset, compact, 0) {
				placed = true
				break
			}
		}
		if placed {
			continue
		}
		// For full actionable labels, also try the exact adjacent edge of
		// nearby obstacles. This finds small spaces between dense HUD rows
		// without arbitrarily pulling a caption away from its creature.
		if !compact && spec.priority >= plateHero {
			base := plateBox(spec, spec.anchor, false)
			for _, other := range l.used {
				if try(rl.Vector2{Y: other.Y - base.Y - base.Height - 1}, false, 0) || try(rl.Vector2{Y: other.Y + other.Height - base.Y + 1}, false, 0) || try(rl.Vector2{X: other.X - base.X - base.Width - 1}, false, 0) || try(rl.Vector2{X: other.X + other.Width - base.X + 1}, false, 0) {
					break
				}
			}
		}
	}
	// Absent/dead/hidden sources lose their layout immediately, even when
	// the same numeric ID is reused later; no lingering warning text.
	l.previous, l.next = l.next, l.previous
	return l.out
}

func onPlateScreen(q rl.Vector2, w, h float32) bool {
	return q.X >= 0 && q.X <= w && q.Y >= 0 && q.Y <= h
}

// A tall actor can have its elevated label outside while its feet are
// still in the viewport. Clip along that actor's projected body, not the
// entire screen edge: completely off-screen actors gain no new indicator.
func visibleActorAnchor(above, floor rl.Vector2, w, h float32) rl.Vector2 {
	if onPlateScreen(above, w, h) || !onPlateScreen(floor, w, h) {
		return above
	}
	d := rl.Vector2Subtract(above, floor)
	t := float32(1)
	if above.X < 0 {
		t = min(t, -floor.X/d.X)
	} else if above.X > w {
		t = min(t, (w-floor.X)/d.X)
	}
	if above.Y < 0 {
		t = min(t, -floor.Y/d.Y)
	} else if above.Y > h {
		t = min(t, (h-floor.Y)/d.Y)
	}
	q := rl.Vector2Add(floor, rl.Vector2Scale(d, t))
	return rl.Vector2{X: max(0, min(w, q.X)), Y: max(0, min(h, q.Y))}
}

func placeEnemyPlates(specs []enemyPlateSpec, reserved []rl.Rectangle, w, h float32) []enemyPlatePlacement {
	return placeEnemyPlatesChecked(specs, reserved, w, h, nil)
}

func placeEnemyPlatesChecked(specs []enemyPlateSpec, reserved []rl.Rectangle, w, h float32, visibleFixed func(enemyPlateSpec, rl.Vector2) bool) []enemyPlatePlacement {
	var l plateLayout
	return l.pack(specs, reserved, w, h, visibleFixed)
}

func enemyPlateStyle(e p.EnemyState) (int, color.RGBA) {
	switch e.Kind {
	case p.PossessedKnight:
		switch e.State {
		case config.KnightRiposte:
			return plateThreat, rgb(0xffc595)
		case config.KnightGuard:
			return plateAction, rgb(0xc1e5ea)
		case config.KnightFirst, config.KnightSecond:
			return plateState, rgb(0xffdcc2)
		case config.KnightMiss, config.KnightOpen:
			return plateState, rgb(0xbdcccb)
		}
	case p.LichPrison, p.LichAnchor:
		return plateAction, rgb(0xbde5ff)
	case p.LichCrystal:
		return plateObjective, rgb(0xbde5ff)
	case p.SkeletonCleric:
		if e.State == "heal" {
			return plateAction, rgb(0x9debd3)
		}
		return plateState, rgb(0x9debd3)
	case p.Necromancer, p.Mimic:
		priority := plateState
		switch e.State {
		case p.RaiseDead, p.LifeDrain, p.MimicSwallow:
			priority = plateAction
		case p.MimicBite, p.MimicLeap, p.MimicPull, p.MimicReel, p.CorpseBlast, p.SickleCast:
			priority = plateThreat
		}
		return priority, rgb(0xffcd9c)
	case p.BoneGolem:
		if e.State == "golem_sweep" || e.State == "golem_slam" {
			return plateThreat, rgb(0xf1cfa1)
		}
		return plateState, rgb(0xdac6a2)
	case p.Spirit, p.Ghoul, p.ExplodingSkull:
		priority := plateState
		switch e.State {
		case "scream", "touch", "cast_orb", "bite_ready", "leap", "fuse", "dive", "track":
			priority = plateThreat
		case "devour":
			priority = plateAction
		}
		return priority, rgb(0xf3dcbd)
	case p.CaveSpider:
		if e.State == p.SpiderCrouch || e.State == p.SpiderSpit {
			return plateThreat, rgb(0xf4dbb1)
		}
		return plateState, rgb(0xe4cdbf)
	case p.Shieldbearer:
		if e.State == config.GuardBash {
			return plateThreat, rgb(0xffcd9c)
		}
		return plateState, rgb(0xe4c99d)
	case p.Spearman, p.Zombie, p.SummonAltar:
		return plateState, rgb(0xf3dcbd)
	}
	if e.Trait != "" {
		return plateState, rgb(0xf3dcbd)
	}
	return plateOrdinary, white
}

func activeSpearPlate(e p.EnemyState, tick float64) bool {
	wind, active := config.SpearTiming(e.State)
	age := tick - float64(e.PhaseTick)
	return e.Kind == p.Spearman && !e.Dead && active != 0 && age >= 0 && age < float64(wind+active)
}

// A fallen hero's legal name can be wider than the space around its zombie.
// Shorten only the optional name, never an action, target or warning label.
func zombiePlateLabel(name string, maxWidth int32) string {
	prefix := altarText("Zombie · ", "Зомби · ")
	label := prefix + name
	if textWidth(label, 13) <= maxWidth {
		return label
	}
	for r := []rune(name); len(r) > 0; r = r[:len(r)-1] {
		label = prefix + strings.TrimRight(string(r), " ") + "…"
		if textWidth(label, 13) <= maxWidth {
			return label
		}
	}
	return strings.TrimSpace(prefix) + "…"
}

func focusedPlate(near map[p.EntityID]rl.Vector2, mouse rl.Vector2) p.EntityID {
	var id p.EntityID
	best := float32(28 * 28)
	for candidate, q := range near {
		dx, dy := q.X-mouse.X, q.Y-mouse.Y
		dist := dx*dx + dy*dy
		if dist < best || dist == best && id != 0 && candidate < id {
			best, id = dist, candidate
		}
	}
	return id
}

func plateHUDReserved(s p.Snapshot, w, h float32) []rl.Rectangle {
	partyH := float32(80 + max(0, len(s.Players)-1)*42)
	hot := hotbar(int(w), int(h)).bounds
	hot.Y -= 30
	hot.Height += 30
	reserved := []rl.Rectangle{{X: 10, Y: 10, Width: 310, Height: partyH}, hot}
	wardWidth := min(float32(480), w-344)
	if v, ok := liveLichHUD(s); ok {
		reserved = append(reserved, rl.Rectangle{X: w - wardWidth - 26, Y: 6, Width: wardWidth + 12, Height: float32(v.height() + 6)})
		hintY := float32(max(int32(64), 9+v.height()+6))
		hintHeight := float32(33)
		if s.Training.Epoch != 0 {
			hintHeight = 48
		}
		return append(reserved, rl.Rectangle{X: w - 300, Y: hintY - 2, Width: 296, Height: hintHeight})
	}
	if s.King != nil {
		reserved = append(reserved, rl.Rectangle{X: w - wardWidth - 26, Y: 6, Width: wardWidth + 12, Height: 57})
	}
	return append(reserved, rl.Rectangle{X: w - 310, Y: 6, Width: 302, Height: 126})
}
