package render

import (
	"fmt"
	"strconv"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func historySeedText(seed int64) string    { return strconv.FormatInt(seed, 10) }
func historySeedAvailable(seed int64) bool { return seed != 0 && seed != p.TrainingSeed }

// The list is deliberately compact; the selected row always shows and copies
// the complete signed decimal seed, including values at either int64 limit.
func historyTableSeed(seed int64) string {
	if !historySeedAvailable(seed) {
		return "—"
	}
	s := historySeedText(seed)
	if len(s) > 13 {
		return s[:5] + "..." + s[len(s)-5:]
	}
	return s
}

func historySelection(rows []config.RunRecord, current uint64) uint64 {
	for _, row := range rows {
		if row.RunID == current {
			return current
		}
	}
	if len(rows) > 0 {
		return rows[0].RunID
	}
	return 0
}

func historyMapLabel(layout *config.RunMapSignature) string {
	tr := altarText
	if !layout.Known() {
		return tr("Generator / public map signature unknown", "Генератор / отпечаток публичной карты неизвестен")
	}
	label := fmt.Sprintf(tr("Generator %d · schema %d · public map hash %s", "Генератор %d · схема %d · хеш публичной карты %s"), layout.Generator, layout.Schema, layout.PublicSHA256[:12])
	if layout.Fallback {
		label += tr(" · fallback", " · резервная карта")
	} else if layout.Attempt > 0 {
		label += fmt.Sprintf(tr(" · attempt %d", " · попытка %d"), layout.Attempt)
	}
	return label
}

// Shared seed row. Both views keep the full signed integer and use the exact
// same clipboard action. Resize text instead of omitting digits.
func (m *Menu) drawHistorySeedLine(row config.RunRecord, left, y, seedWidth int32) {
	seed := historySeedText(row.Seed)
	if !historySeedAvailable(row.Seed) {
		seed = altarText("unknown", "неизвестен")
	}
	label := Text("Seed") + ": " + seed
	size := int32(19)
	for size > 10 && textWidth(label, size) > seedWidth {
		size--
	}
	drawText(label, left+12, y+9, size, bone)
	if historySeedAvailable(row.Seed) {
		label := altarText("Copy seed", "Копировать сид")
		now := time.Now()
		copied := m.historyCopied == row.RunID && now.Before(m.historyCopyUntil)
		if copied {
			label = altarText("Copied", "Скопировано")
		}
		if button("history.seed.copy", left+712-180, y+5, 168, 28, label, copied) {
			// Use the original int64, not table ellipsis or floating conversion.
			rl.SetClipboardText(historySeedText(row.Seed))
			m.historyCopied, m.historyCopyUntil = row.RunID, now.Add(2*time.Second)
		}
	}
}

func (m *Menu) drawRunHistoryDetail(row config.RunRecord, x, y int32) {
	const width, height int32 = 712, 76
	left := x - width/2
	panel(left, y, width, height, uiBronze)
	m.drawHistorySeedLine(row, left, y, 352)
	label := altarText("Build", "Сборка")
	if !row.Build.Known() {
		label = altarText("Build ?", "Сборка ?")
	}
	if button("history.build.open", left+374, y+5, 148, 28, label, false) {
		m.historyBuild = historyBuildView{runID: row.RunID}
	}
	caption(historyMapLabel(row.Layout), x, y+34, width-20, 16, mist)
	caption(altarText("Same seed does not guarantee the same map or fight.", "Тот же сид не гарантирует повтор карты или боя."), x, y+55, width-20, 15, mist)
}
