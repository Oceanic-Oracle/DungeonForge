package render

import (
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
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 540, "Relic input")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	saved := motion
	motion = uiMotion{}
	defer func() { motion = saved }()
	w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err := w.AddPlayer(1, "Hero", p.Guardian); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	h.Relics.Best[p.Feather], h.Relics.Best[p.Cloak] = 1, 1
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
	// At 800x540 the partly filled chest is 458px tall.
	click(400, 452, chest)
	if !r.chest.salvaging || seq != 1 {
		t.Fatal("must preview first", seq)
	}
	click(320, 452, chest) // still inside original button; must not confirm
	if seq != 1 || !r.chest.salvaging {
		t.Fatal("overlapping double-click confirmed a destructive action")
	}
	click(550, 452, chest)
	if r.chest.salvaging || seq != 1 {
		t.Fatal("cancel must not claim")
	}
	click(400, 452, chest)
	click(210, 452, chest)
	if h.Relics.Best[p.Sundial] != 0 || h.Relics.Shards != 2 || !w.Snapshot().Chests[0].Opened {
		t.Fatal("find not broken", h.Relics)
	}
	r.CloseChest()
	m := Menu{Settings: config.DefaultClientSettings()}
	m.OpenInventory(true)
	inv := func() { m.Overlay(local(), send) }
	click(650, 101, inv) // Relics tab
	click(165, 190, inv) // Cloak in slot 2
	click(580, 406, inv)
	if !m.dismantlingRelic || m.previewRelic != p.Cloak || seq != 2 {
		t.Fatal("wrong preview", m.focusRelic, m.previewRelic, seq)
	}
	click(680, 455, inv) // cancel
	if m.previewRelic != 0 || m.dismantlingRelic || h.Relics.Best[p.Cloak] != 1 {
		t.Fatal("cancel changed ownership")
	}
	click(580, 406, inv)
	click(515, 455, inv)
	if h.Relics.Slots[1] != 0 || h.Relics.Best[p.Cloak] != 0 || h.Relics.Shards != 3 {
		t.Fatal("owned relic not broken", h.Relics)
	}
	click(72, 190, inv)
	click(680, 455, inv) // select Feather, preview upgrade
	if m.previewRelic != p.Feather || m.dismantlingRelic {
		t.Fatal("not an upgrade preview")
	}
	click(515, 455, inv)
	if h.Relics.Best[p.Feather] != 2 || h.Relics.Shards != 0 || h.Relics.Slots[0] != p.Feather {
		t.Fatal("salvaged shards not spendable", h.Relics)
	}
}
