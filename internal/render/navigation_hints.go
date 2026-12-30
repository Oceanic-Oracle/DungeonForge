package render

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func drawNavigationHints(s p.Snapshot) {
	right := int32(rl.GetScreenWidth()) - 16
	y := lichHintY(s, 65)
	for _, item := range []struct {
		bind config.BindAction
		name string
	}{
		{config.BindMap, altarText("Map", "Карта")},
		{config.BindInventory, altarText("Inventory", "Инвентарь")},
	} {
		key := bindPrimary(item.bind)
		kw := min(72, max(25, textWidth(key, 16)+10))
		w := kw + textWidth(item.name, 16) + 21
		right -= w
		rl.DrawRectangle(right, y, w, 30, rl.Fade(ink, .89))
		rl.DrawRectangleLines(right+4, y+4, kw, 22, uiBronze)
		caption(key, right+4+kw/2, y+7, kw-3, 16, gold)
		drawText(item.name, right+kw+11, y+7, 16, bone)
		right -= 5
	}
}

func (r *Renderer) drawGroundHint(s p.Snapshot, h p.PlayerState) {
	if r.dungeon == nil || h.RoomID == s.Curse.Room || h.Dead {
		return
	}
	room := r.dungeon.Room(h.RoomID)
	if room != nil && room.Portal > 0 {
		charge, left := portalCharge(s, room.ID)
		if left > 0 {
			label := fmt.Sprintf(altarText("Portal %d in %d s", "Портал %d через %d с"), room.Portal, (left+p.TickRate-1)/p.TickRate)
			w := textWidth(label, 16) + 22
			x := int32(rl.GetScreenWidth()) - 16 - w
			rl.DrawRectangle(x, 101, w, 28, rl.Fade(ink, .89))
			rl.DrawRectangle(x, 126, int32(float32(w)*charge), 3, rgb(0x79deff))
			drawText(label, x+11, 105, 16, bone)
		}
		return
	}
	if room == nil || room.Role != d.RoleCombat || d.BossArenaTheme(room) != "" {
		return
	}
	var text string
	switch room.Region {
	case d.Fortress:
		text = altarText("Carpet   +18% speed", "Ковёр   +18% к скорости")
	case d.Catacombs:
		text = altarText("Slabs   -40% enemy speed", "Плиты   -40% к скорости врагов")
	case d.Cistern:
		text = altarText("Water   -18% speed, enemies -30%", "Вода   скорость -18%, враги -30%")
	case d.Chapel:
		text = altarText("Rose   -18% damage taken", "Витраж   -18% входящего урона")
	default:
		return
	}
	tint := mist
	if room.GroundAt(h.Position) != 0 {
		tint = gold
	}
	w := textWidth(text, 15) + 18
	x := int32(rl.GetScreenWidth()) - 16 - w
	rl.DrawRectangle(x, 101, w, 23, rl.Fade(ink, .84))
	drawText(text, x+9, 105, 15, tint)
}
