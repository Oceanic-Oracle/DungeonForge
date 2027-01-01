package render

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Drive the actual mouse hitboxes, including both confirmation/cancel flows.
// The UI's send callback dispatches to the same authoritative actions as QUIC.
func TestDismantle47eMouseFlow(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		for _, lang := range []string{"ru", "en"} {
			t.Run(fmt.Sprintf("%dx%d/%s", size[0], size[1], lang), func(t *testing.T) {
				dismantleMouseFlow(t, size, lang)
			})
		}
	}
}

func dismantleMouseFlow(t *testing.T, size [2]int, lang string) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	bindTestWindow(rl.InitWindow, size[0], size[1])
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage(lang)
	saved := motion
	motion = uiMotion{}
	defer func() { motion = saved }()
	defer CloseUI()
	if int(rl.GetScreenWidth()) != size[0] || int(rl.GetScreenHeight()) != size[1] {
		t.Fatal("wrong actual window", rl.GetScreenWidth(), rl.GetScreenHeight())
	}
	cx, cy := int32(size[0]/2), int32(size[1]/2)
	w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err := w.AddPlayer(1, "Hero", p.Guardian); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	h.Relics.Best[p.Feather], h.Relics.Best[p.Cloak], h.Relics.Best[p.Fang] = 1, 1, 1
	h.Relics.Slots = [3]p.Relic{p.Feather, p.Cloak}
	h.Relics.Shards = 1
	seq := uint32(0)
	send := func(a p.Action) {
		t.Helper()
		seq++
		a.Sequence = seq
		a.Epoch = w.Snapshot().Training.Epoch
		if err := w.ApplyAction(h.ID, a); err != nil {
			t.Fatalf("%v: %v", a, err)
		}
	}
	send(p.Action{Kind: p.ActionTraining, Command: "drop", Relic: p.Sundial, Choice: 1})
	gate := w.Dungeon.Opening(w.Dungeon.Neighbors("chest")[0])
	h.Position = gate.Position.Add(gate.Inward.Mul(2))
	w.Step(config.FixedDelta)
	for i := 0; i < 400 && len(w.Snapshot().Chests) == 0; i++ {
		for _, e := range w.Enemies {
			e.Dead = true
		}
		w.Step(config.FixedDelta)
	}
	if len(w.Snapshot().Chests) != 1 {
		t.Fatal("no real chest")
	}
	h.Position = w.Snapshot().Chests[0].Position
	local := func() p.PlayerState { return w.Snapshot().Players[0] }
	// raylib AutomationEventType values: mouse button up, down, position.
	click := func(x, y int32, draw func()) {
		t.Helper()
		rl.PlayAutomationEvent(rl.AutomationEvent{Type: 5})
		rl.PollInputEvents()
		rl.PlayAutomationEvent(rl.AutomationEvent{Type: 7, Params: [4]int32{x, y}})
		rl.PlayAutomationEvent(rl.AutomationEvent{Type: 6})
		if !rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			t.Fatal("mouse press was not generated")
		}
		rl.BeginDrawing()
		rl.ClearBackground(ink)
		draw()
		rl.EndDrawing()
	}
	r := Renderer{}
	if !r.OpenChest(local()) {
		t.Fatal("no personal offer")
	}
	chest := func() { r.DrawChest(local(), send) }
	// The partly filled chest is 458px tall, centered at both sizes.
	chestY := cy + 185
	click(cx, chestY, chest)
	if !r.chest.salvaging || seq != 1 {
		t.Fatal("must preview first", seq)
	}
	click(cx-80, chestY, chest) // still inside original button; must not confirm
	if seq != 1 || !r.chest.salvaging {
		t.Fatal("overlapping double-click confirmed a destructive action")
	}
	click(cx+150, chestY, chest)
	if r.chest.salvaging || seq != 1 {
		t.Fatal("cancel must not claim")
	}
	click(cx, chestY, chest)
	click(cx-190, chestY, chest)
	if h.Relics.Best[p.Sundial] != 0 || h.Relics.Shards != 2 || !w.Snapshot().Chests[0].Opened {
		t.Fatal("find not broken", h.Relics)
	}
	r.CloseChest()
	m := Menu{Settings: config.DefaultClientSettings()}
	m.OpenInventory(true)
	inv := func() { m.Overlay(local(), send) }
	// Current inventory has three tabs, then a 52% left grid and a details
	// column; compute their actual hitbox centers at each supported size.
	width := min(int32(960), int32(size[0])-40)
	x, y := cx-width/2, cy-192
	tab := (width - 32) / 3
	grid := width * 52 / 100
	step := (grid - 18) / 3
	slot1, slot2 := x+12+(step-6)/2, x+12+step+(step-6)/2
	slotY := y + 130
	rx, rw := x+grid, width-grid-12
	half := (rw - 34) / 2
	confirmX, cancelX := rx+12+half/2, rx+22+half+half/2
	dismantleY, destructiveConfirmY := y+384, y+336
	ordinaryConfirmY, improveY := y+376, y+334
	shot := func(name string) {
		if os.Getenv("DUNGEONFORGE_SCREENSHOTS") == "" {
			return
		}
		rl.PlayAutomationEvent(rl.AutomationEvent{Type: 5})
		rl.PollInputEvents()
		rl.BeginDrawing()
		rl.ClearBackground(ink)
		inv()
		captureMenuSize(t, fmt.Sprintf("atlas-inventory-%s-%s-%d", name, lang, size[0]), size[0], size[1])
		rl.EndDrawing()
	}
	click(x+16+tab+tab/2, y+24, inv) // actual middle Relics tab, not ledger
	if !m.showRelics || m.showLedger {
		t.Fatal("wrong inventory tab")
	}
	click(slot2, slotY, inv)
	if m.focusRelic != p.Cloak {
		t.Fatal("wrong relic", m.focusRelic)
	}
	// Locked preview/action must remain unavailable; no change to world
	// or input rules. This copy represents the combat-locked snapshot.
	lockedInv := func() { hero := local(); r := *hero.Relics; r.Locked = true; hero.Relics = &r; m.Overlay(hero, send) }
	click(confirmX, dismantleY, lockedInv)
	if m.dismantlingRelic || seq != 2 {
		t.Fatal("combat lock allowed dismantle")
	}
	shot("dismantle-action")
	click(confirmX, dismantleY, inv)
	if !m.dismantlingRelic || m.previewRelic != p.Cloak || seq != 2 {
		t.Fatal("wrong preview", m.focusRelic, m.previewRelic, seq)
	}
	shot("dismantle-preview")
	click(confirmX, dismantleY, inv) // repeated click at *identical original* point
	if seq != 2 || !m.dismantlingRelic || h.Relics.Best[p.Cloak] != 1 {
		t.Fatal("same-coordinate double-click dismantled relic", seq, h.Relics, m.dismantlingRelic)
	}
	shot("dismantle-repeat-safe")
	m.Back() // the exact visible inventory Esc action used by cmd/client
	if !m.InventoryVisible() || m.previewRelic != 0 || m.dismantlingRelic || seq != 2 {
		t.Fatal("Esc changed ownership or closed the wrong layer")
	}
	click(confirmX, dismantleY, inv)
	click(cancelX, destructiveConfirmY, inv)
	if m.previewRelic != 0 || m.dismantlingRelic || h.Relics.Best[p.Cloak] != 1 || seq != 2 {
		t.Fatal("cancel changed ownership")
	}
	click(confirmX, dismantleY, inv)
	click(confirmX, destructiveConfirmY, inv) // distinct, intentional confirmation
	if h.Relics.Slots[1] != 0 || h.Relics.Best[p.Cloak] != 0 || h.Relics.Shards != 3 || seq != 3 {
		t.Fatal("owned relic not broken", h.Relics)
	}
	click(slot1, slotY, inv)
	click(cancelX, improveY, inv)
	if m.previewRelic != p.Feather || m.dismantlingRelic {
		t.Fatal("not an upgrade preview")
	}
	click(confirmX, ordinaryConfirmY, inv)
	if h.Relics.Best[p.Feather] != 2 || h.Relics.Shards != 0 || h.Relics.Slots[0] != p.Feather || seq != 4 {
		t.Fatal("salvaged shards not spendable", h.Relics)
	}
	reserveStep := (grid - 18) / 4
	click(x+12+(reserveStep-6)/2, y+257, inv) // existing reserve Fang
	if m.focusRelic != p.Fang {
		t.Fatal("wrong reserve selection", m.focusRelic)
	}
	click(confirmX, improveY, inv) // existing Equip button
	click(slot2, slotY, inv)       // ordinary empty slot selection
	if m.selectedRelic != p.Fang || m.relicSlot != 2 {
		t.Fatal("equip preview changed", m.selectedRelic, m.relicSlot)
	}
	click(confirmX, ordinaryConfirmY, inv)
	if h.Relics.Slots[1] != p.Fang || h.Relics.Best[p.Fang] != 1 || h.Relics.Shards != 0 || seq != 5 {
		t.Fatal("ordinary equip changed", h.Relics)
	}
}
