package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestRelicFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Relics")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w, err := simulation.NewWorldWithLayout(15, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Mira", p.Ranger); err != nil {
		t.Fatal(err)
	}
	world, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	hero := w.Players[1]
	var before, drop, shard, collection, firstChest, fullChest, duplicate, victory, claimed p.Snapshot
	var seq uint32
	for _, id := range []p.RoomID{"m01", "m02", "m06", "m08", "m11", "m19", "m23", "m34", "m39", "m34", "m50", "m36", "m33", "m22"} {
		room := w.Dungeon.Room(id)
		hero.Position = room.Bounds.Center()
		if room.Role == dungeon.RoleRest {
			hero.Position.Y += 2
		}
		w.Step(config.FixedDelta)
		for i := 0; i < 400 && room.State == dungeon.RoomActive; i++ {
			if id == "m22" && len(w.Enemies) > 0 {
				before = w.Snapshot()
				before.RunID = 1
			}
			for _, e := range w.Enemies {
				e.Dead = true
			}
			w.Step(config.FixedDelta)
		}
		for _, ch := range w.Snapshot().Chests {
			if ch.Room != id {
				continue
			}
			if id == "m22" {
				victory = w.Snapshot()
				victory.RunID = 1
			}
			hero.Position = ch.Position.Add(p.Vec2{Y: 1.55})
			snap := w.Snapshot()
			snap.RunID = 1
			v := snap.Players[0].Relics
			if id == "m01" {
				firstChest = snap
			}
			if id == "m22" {
				fullChest = snap
			}
			if id == "m39" {
				duplicate = snap
			}
			slot := -1
			if v.Best[v.Nearby.Kind] == 0 {
				slot = slices.Index(v.Slots[:], 0)
				if slot < 0 {
					slot = 1
				}
			}
			seq++
			if err := w.ApplyAction(1, p.Action{Kind: p.ActionClaim, Choice: slot, Chest: id, OfferToken: v.OfferToken, RelicRevision: v.Revision, Sequence: seq}); err != nil {
				t.Fatal(err)
			}
		}
		if id == "m22" {
			claimed = w.Snapshot()
			claimed.RunID = 1
		}
		if id == "m39" {
			shard = w.Snapshot()
			shard.RunID = 1
		}
		if id == "m01" {
			drop = w.Snapshot()
			drop.RunID = 1
		}
	}
	seq++
	if err := w.ApplyAction(1, p.Action{Kind: p.ActionEquip, Relic: p.Feather, Choice: 1, Sequence: seq, RelicRevision: hero.Relics.Revision}); err != nil {
		t.Fatal(err)
	}
	// Complete the fixture with two additional finds for reserve paging.
	hero.Relics.Best[p.Sundial] = 3
	hero.Relics.Best[p.HunterTip] = 2
	hero.Relics.Shards = 3
	collection = w.Snapshot()
	collection.RunID = 1
	if drop.Players[0].Relics == nil || hero.Relics.Best[p.HunterTip] == 0 {
		t.Fatal("missing drop")
	}
	if err := w.ApplyAction(1, p.Action{Kind: p.ActionEquip, Sequence: seq + 1, Relic: p.HunterTip, Choice: 1, RelicRevision: hero.Relics.Revision}); err != nil {
		t.Fatal(err)
	}
	equipped := w.Snapshot()
	equipped.RunID = 1
	if equipped.Players[0].Relics.Slots[1] != p.HunterTip || collection.Players[0].Relics.Slots[1] != p.Feather {
		t.Fatal("swap snapshots")
	}
	if err := w.ApplyAction(1, p.Action{Kind: p.ActionImproveRelic, Sequence: seq + 2, Relic: p.HunterTip, RelicRevision: hero.Relics.Revision}); err != nil {
		t.Fatal(err)
	}
	for k := p.Feather; k < p.RelicCount; k++ {
		hero.Relics.Best[k] = 3
	}
	complete := w.Snapshot()
	complete.RunID = 1
	if !complete.Players[0].Relics.Complete() {
		t.Fatal("incomplete")
	}
	if dir != "" {
		trainingRewards(t, dir)
	}
	for _, size := range [][2]int{{1280, 720}, {800, 540}} {
		rl.SetWindowSize(size[0], size[1])
		rl.PollInputEvents()
		r := New()
		r.InstallMap(1, world)
		r.Run.Mode = "maze"
		r.Run.Seed = 15
		for range 2 {
			if size[0] == 800 && dir != "" {
				SetLanguage("ru")
				recordChest(t, r, dir, before, victory, fullChest, claimed)
			}
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				ui := Menu{Settings: config.DefaultClientSettings(), inventory: true, showRelics: true}
				ui.Settings.Language = lang
				ui.Settings.Renderer = string(r.Mode())
				for _, stage := range []string{"approach", "chest", "chest-dismantle", "inventory-dismantle", "duplicate", "rank-up", "maxed", "compare", "chest-wait", "chest-refused", "drop", "shard", "reserve-first", "reserve-middle", "replace", "equipped", "shared-repeat", "preview", "complete", "locked", "dead", "ended", "waiting", "short", "choose-reserve", "choose-slot", "receipt", "chains-info"} {
					s := drop
					chest := false
					switch stage {
					case "approach":
						s = victory
					case "chest", "chest-dismantle":
						s = firstChest
						chest = true
					case "rank-up", "maxed":
						s = duplicate
						s.Players = []p.PlayerState{duplicate.Players[0]}
						v := *s.Players[0].Relics
						s.Players[0].Relics = &v
						if stage == "rank-up" {
							v.Best[v.Nearby.Kind] = 1
							v.Nearby.Rank = 3
						} else {
							v.Best = complete.Players[0].Relics.Best
						}
						chest = true
					case "shared-repeat":
						s = fullChest
						s.Players = []p.PlayerState{fullChest.Players[0]}
						v := *s.Players[0].Relics
						v.Best[v.Nearby.Kind] = 3
						s.Players[0].Relics = &v
						chest = true
					case "duplicate":
						s = duplicate
						chest = true
					case "compare", "chest-wait", "chest-refused":
						s = fullChest
						chest = true
					}
					if chest {
						r.CloseChest()
						if !r.OpenChest(s.Players[0]) {
							t.Fatal(stage)
						}
						r.chest.opened -= 1
						if stage == "chest-dismantle" {
							r.chest.salvaging = true
						}
						if stage == "chest-wait" || stage == "chest-refused" {
							r.chest.pending = true
							if stage == "chest-refused" {
								r.RefreshChest()
							}
						}
						if stage == "compare" {
							r.chest.slot = 1
						}
					} else {
						r.CloseChest()
					}
					if stage == "shard" {
						s = shard
					} else if stage == "inventory-dismantle" || stage == "preview" || stage == "locked" || stage == "dead" || stage == "ended" || stage == "waiting" || stage == "short" || stage == "choose-reserve" || stage == "choose-slot" || stage == "chains-info" || stage == "receipt" {
						s = collection
						v := *collection.Players[0].Relics
						v.Locked = stage == "locked"
						s.Players = []p.PlayerState{collection.Players[0]}
						s.Players[0].Relics = &v
						ui.relicRevision = v.Revision
						ui.focusRelic = p.HunterTip
						ui.CancelRelicSelection()
						ui.RunEnded = stage == "ended"
						ui.relicPending = stage == "waiting"
						s.Players[0].Dead = stage == "dead"
						switch stage {
						case "receipt":
							v.Best[p.HunterTip] = 3
							v.Shards = 0
							v.History = complete.Players[0].Relics.History
						case "short":
							v.Shards = 1
						case "choose-slot":
							ui.startSwap(&v)
						case "choose-reserve":
							ui.focusRelic = v.Slots[0]
							ui.startSwap(&v)
						case "chains-info":
							s.Players[0].Deal.Chains = true
							ui.focusRelic = chainsIcon
						case "inventory-dismantle":
							ui.previewRelic, ui.dismantlingRelic = p.HunterTip, true
						case "preview", "locked":
							ui.previewRelic = p.HunterTip
						}
					} else if stage == "complete" {
						s = complete
					} else if stage == "reserve-first" || stage == "reserve-middle" {
						s = collection
						ui.focusRelic = p.Cloak
						if stage == "reserve-middle" {
							ui.focusRelic = p.StoneSeal
						}
					} else if stage == "replace" {
						ui.focusRelic = p.HunterTip
						ui.relicRevision = collection.Players[0].Relics.Revision
						ui.selectedRelic = p.HunterTip
						ui.relicSlot = 2
						s = collection
					} else if stage == "equipped" {
						s = equipped
					}
					r.UpdateCamera(s, 1, 1)
					r.Draw(s, 1, s.Players[0].Position, nil, func() {
						if chest {
							r.DrawChest(s.Players[0], func(p.Action) {})
						} else if stage != "approach" && stage != "drop" && stage != "shard" {
							local := s.Players[0]
							ui.Overlay(local, func(p.Action) {})
							if stage == "locked" && ui.previewRelic != 0 {
								t.Fatal("pending upgrade in combat")
							}
						}
						if dir == "" {
							return
						}
						rl.DrawRenderBatchActive()
						im := captureFramebuffer()
						defer rl.UnloadImage(im)
						path := filepath.Join(dir, fmt.Sprintf("%s-%d-%s-%s.png", stage, size[0], lang, r.Mode()))
						if im.Width != int32(size[0]) || im.Height != int32(size[1]) || !rl.ExportImage(*im, path) {
							t.Error(path)
						}
					}, "")
				}
			}
			r.ToggleMode("")
		}
		r.Close()
	}
}

func trainingRewards(t *testing.T, dir string) {
	for _, room := range []p.RoomID{"spring1", "curse", "chest"} {
		w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
		if err != nil {
			t.Fatal(err)
		}
		w.EnableTraining("")
		if err = w.AddPlayer(1, "Mira", p.Guardian); err != nil {
			t.Fatal(err)
		}
		g := w.Dungeon.Opening(w.Dungeon.Neighbors(room)[0])
		hero := w.Players[1]
		hero.Position = g.Position.Add(g.Inward.Mul(2))
		w.Step(config.FixedDelta)
		for _, e := range w.Enemies {
			e.Dead = true
		}
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		var at p.Vec2
		want := p.ActionFountain
		switch room {
		case "spring1":
			at = s.Fountains[0].Position
		case "curse":
			at = s.Curse.Position
			want = p.ActionDeal
		case "chest":
			if len(s.Chests) == 0 {
				t.Fatal("training chest")
			}
			at = s.Chests[0].Position
			want = p.ActionClaim
		}
		hero.Position = at.Add(p.Vec2{Y: 1.75})
		s = w.Snapshot()
		s.RunID = 1
		window := s
		if room == "spring1" {
			if err = w.ActivateFountain(1); err != nil {
				t.Fatal(err)
			}
			window = w.Snapshot()
			window.RunID = 1
		}
		world, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r := New()
		r.InstallMap(1, world)
		if got := r.Interaction(s, s.Players[0]); got != want {
			t.Fatalf("%s got %s want %s", room, got, want)
		}
		for range 2 {
			for _, size := range [][2]int{{800, 540}, {1280, 720}} {
				rl.SetWindowSize(size[0], size[1])
				rl.PollInputEvents()
				for _, lang := range []string{"ru", "en"} {
					SetLanguage(lang)
					r.UpdateCamera(s, 1, 1)
					capture := func(stage string) func() {
						return func() {
							rl.DrawRenderBatchActive()
							im := captureFramebuffer()
							defer rl.UnloadImage(im)
							path := filepath.Join(dir, fmt.Sprintf("%s-%s-%d-%s-%s.png", room, stage, size[0], lang, r.Mode()))
							if !rl.ExportImage(*im, path) {
								t.Fatal(path)
							}
						}
					}
					r.Draw(s, 1, at, nil, capture("hint"), "")
					save := capture("window")
					switch room {
					case "curse":
						r.DrawDealScene(s, 1, save)
					case "chest":
						r.OpenChest(s.Players[0])
						r.chest.opened -= 1
						r.Draw(s, 1, at, nil, func() { r.DrawChest(s.Players[0], func(p.Action) {}); save() }, "")
						r.CloseChest()
					default:
						r.Draw(window, 1, at, nil, save, "")
					}
				}
			}
			r.ToggleMode("")
		}
		r.Close()
	}
}

func TestRelicReplacement(t *testing.T) {
	r := p.Relics{Slots: [3]p.Relic{p.Fang, p.Feather, p.Cloak}}
	for k := p.Feather; k < p.RelicCount; k++ {
		r.Best[k] = 1
	}
	for _, first := range []p.Relic{p.Feather, p.HunterTip} {
		m := Menu{focusRelic: first}
		m.startSwap(&r)
		if first == p.Feather {
			m.pickRelic(&r, p.HunterTip, 0)
		} else {
			m.pickRelic(&r, p.Feather, 2)
		}
		if m.focusRelic != p.HunterTip || m.relicSlot != 2 || m.selectedRelic != first || r.Slots[1] != p.Feather {
			t.Fatal(first)
		}
		m.Back()
		if m.selectedRelic != 0 || m.relicSlot != 0 {
			t.Fatal("cancel")
		}
		m.startSwap(&r)
		r.Revision++
		m.syncRelics(&r)
		if m.selectedRelic != 0 || m.focusRelic != p.HunterTip {
			t.Fatal("stale comparison")
		}
		m.previewRelic = m.focusRelic
		r.Locked = true
		m.syncRelics(&r)
		if m.previewRelic != 0 {
			t.Fatal("combat")
		}
		r.Locked = false
		m.relicPending = true
		m.syncRelics(&r)
		if !m.relicPending {
			t.Fatal("premature receipt")
		}
		m.RejectRelic()
		if m.relicPending || m.relicError == "" {
			t.Fatal("rejection")
		}
		m.ResetRewardHistory()
		if m.focusRelic != 0 || m.relicError != "" {
			t.Fatal("new run")
		}
	}
}
