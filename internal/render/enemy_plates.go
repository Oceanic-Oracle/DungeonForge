package render

import (
	"image/color"
	"sort"

	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Every plate keeps a nearby world-space anchor. Relocate a crowded plate by
// at most one label or a short stack of bars; omit an ordinary duplicate
// label before moving it far from the creature it represents.
type enemyPlateSpec struct {
	id                  p.EntityID
	anchor              rl.Vector2
	width, above, below float32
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
	return rl.Rectangle{X: q.X - width/2 - gap, Y: q.Y - above - gap, Width: width + 2*gap, Height: above + s.below + 2*gap}
}

func overlapPlate(a, b rl.Rectangle) bool {
	return a.X < b.X+b.Width && a.X+a.Width > b.X && a.Y < b.Y+b.Height && a.Y+a.Height > b.Y
}

func placeEnemyPlates(specs []enemyPlateSpec, reserved []rl.Rectangle, w, h float32) []enemyPlatePlacement {
	return placeEnemyPlatesChecked(specs, reserved, w, h, nil)
}

// Critical Lich plates retain their original special visibility test even
// when a nearby hero bar forces a small full-label offset.
func placeEnemyPlatesChecked(specs []enemyPlateSpec, reserved []rl.Rectangle, w, h float32, visibleFixed func(enemyPlateSpec, rl.Vector2) bool) []enemyPlatePlacement {
	// Stable regardless of unordered server maps or vertical movement.
	items := append([]enemyPlateSpec(nil), specs...)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].priority != items[j].priority {
			return items[i].priority > items[j].priority
		}
		return items[i].id < items[j].id
	})
	used := append([]rl.Rectangle(nil), reserved...)
	out := make([]enemyPlatePlacement, 0, len(items))
	for _, spec := range items {
		if spec.anchor.X < 0 || spec.anchor.X > w || spec.anchor.Y < 0 || spec.anchor.Y > h {
			continue
		}
		try := func(dx, dy float32, compact bool) bool {
			q := rl.Vector2{X: spec.anchor.X + dx, Y: spec.anchor.Y + dy}
			if spec.fixed && (compact || visibleFixed != nil && !visibleFixed(spec, q)) {
				return false
			}
			box := plateBox(spec, q, compact)
			if box.X < 4 || box.X+box.Width > w-4 || box.Y < 4 || box.Y+box.Height > h-4 {
				return false
			}
			for _, r := range used {
				if overlapPlate(r, box) {
					return false
				}
			}
			used = append(used, box)
			out = append(out, enemyPlatePlacement{spec: spec, point: q, box: box, compact: compact})
			return true
		}
		if try(0, 0, false) {
			continue
		}
		if spec.canCompact && !spec.fixed {
			if try(0, 0, true) {
				continue
			}
			for _, offset := range [][2]float32{{-26, 0}, {26, 0}, {0, -16}, {-26, -16}, {26, -16}, {0, -32}, {-45, -16}, {45, -16}, {0, 16}} {
				if try(offset[0], offset[1], true) {
					break
				}
			}
			continue
		}
		// Priority labels retain their full text. Their actual anchor is
		// linked to a nearby shifted plate, rather than a disconnected label.
		for _, offset := range [][2]float32{{0, -24}, {-38, 0}, {38, 0}, {0, -42}, {-38, -24}, {38, -24}, {-68, -20}, {68, -20}, {0, -64}, {-45, 24}, {45, 24}, {0, 28}} {
			if try(offset[0], offset[1], false) {
				break
			}
		}
	}
	return out
}

func enemyPlateStyle(e p.EnemyState) (int, color.RGBA) {
	switch e.Kind {
	case p.LichCrystal, p.LichAnchor, p.LichPrison:
		return 4, rgb(0xbde5ff)
	case p.SkeletonCleric:
		if e.State == "heal" {
			return 4, rgb(0x9debd3)
		}
		return 2, rgb(0x9debd3)
	case p.Necromancer, p.Mimic:
		return 3, rgb(0xffcd9c)
	case p.Spearman, p.Spirit, p.Ghoul, p.Zombie, p.ExplodingSkull, p.SummonAltar:
		return 2, rgb(0xf3dcbd)
	}
	if e.Trait != "" {
		return 2, rgb(0xf3dcbd)
	}
	return 0, white
}

// Priority in rendering, not automatic targeting. The cursor simply makes
// the one creature under it easier to follow in a dense pack.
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
	// General HUD panels and resource bars. The Lich's own special plates
	// are pre-checked by lichObjectBarPoint, so use its actual HUD width.
	partyH := float32(80 + max(0, len(s.Players)-1)*42)
	rightW, rightH := float32(310), float32(132)
	if s.Wave.RoomID != "" && s.Wave.Number > 0 && s.Wave.Phase != p.WaveComplete {
		rightH = 178
	}
	hot := hotbar(int(w), int(h)).bounds
	hot.Y -= 30
	hot.Height += 30
	reserved := []rl.Rectangle{{X: 10, Y: 10, Width: 310, Height: partyH}, hot}
	if v, ok := liveLichHUD(s); ok {
		wardWidth := min(float32(480), w-344)
		reserved = append(reserved, rl.Rectangle{X: w - wardWidth - 26, Y: 6, Width: wardWidth + 12, Height: float32(v.height() + 6)})
		hintY := float32(max(int32(64), 9+v.height()+6))
		reserved = append(reserved, rl.Rectangle{X: w - 300, Y: hintY - 2, Width: 296, Height: 33})
		return reserved
	}
	return append(reserved, rl.Rectangle{X: w - rightW, Y: 6, Width: rightW - 8, Height: rightH})
}
