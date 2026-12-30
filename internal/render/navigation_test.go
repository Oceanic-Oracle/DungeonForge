package render

import (
	"context"
	"dungeonforge/internal/config"
	"dungeonforge/internal/network"
	p "dungeonforge/internal/protocol"
	"path/filepath"
	"testing"
	"time"
)

func TestInventoryReturnAndPriority(t *testing.T) {
	for _, direct := range []bool{false, true} {
		m := Menu{}
		m.OpenInventory(direct)
		m.previewRelic = p.Feather
		m.InventoryKey()
		if !m.inventory || m.previewRelic != 0 || m.Resume {
			t.Fatal("preview must close first")
		}
		m.skillSelection.selected = "Q"
		m.Back()
		if !m.inventory || m.skillSelection.selected != "" {
			t.Fatal("selection must close first")
		}
		m.InventoryKey()
		if m.inventory || m.Resume != direct {
			t.Fatal("wrong return", direct)
		}
	}
	m := Menu{confirm: true}
	m.InventoryKey()
	m.Back()
	if m.confirm || m.Resume || m.Leave || m.inventory {
		t.Fatal("leave confirmation")
	}
	if !CanOpenInventory(p.Snapshot{}, p.PlayerState{}, true, false, false) {
		t.Fatal("normal input")
	}
	for _, s := range []p.Snapshot{{Defeat: true}, {Victory: true}, {WaitingHost: 1}} {
		if CanOpenInventory(s, p.PlayerState{}, true, false, false) {
			t.Fatal("blocked overlay")
		}
	}
	for _, args := range [][4]bool{{false, false, false, false}, {true, true, false, false}, {true, false, true, false}, {true, false, false, true}} {
		if CanOpenInventory(p.Snapshot{}, p.PlayerState{Dead: args[3]}, args[0], args[1], args[2]) {
			t.Fatal(args)
		}
	}
}
func TestDisplaySlider(t *testing.T) {
	for offset, want := range map[int32]int{-10: 50, 0: 50, sliderWidth / 2: 100, 3 * sliderWidth / 4: 125, sliderWidth + 1: 150} {
		if value := sliderValue(offset, config.MinSaturation, config.MaxSaturation); value != want {
			t.Errorf("offset %d: %d, want %d", offset, value, want)
		}
	}
	// All integer FPS limits must still be reachable with the mouse.
	previous := 30
	for offset := int32(0); offset <= sliderWidth; offset++ {
		next := sliderValue(offset, 30, 240)
		if next < previous || next > previous+1 {
			t.Fatalf("offset %d: %d -> %d", offset, previous, next)
		}
		previous = next
	}
	if previous != 240 {
		t.Fatal(previous)
	}
}

func TestMenuSettingsReturn(t *testing.T) {
	m := Menu{options: true, Settings: config.DefaultClientSettings(), showRelics: true, historyPage: 2, drag: fpsSlider}
	m.Settings.Language = "en"
	m.Settings.Renderer = "voxel"
	m.Settings.Fullscreen = false
	m.Settings.FPS = 71
	m.InventoryKey()
	if m.inventory || !m.InSettings() {
		t.Fatal("settings lost focus")
	}
	m.Back()
	if m.Resume || m.options || m.drag != noSlider || !m.showRelics || m.historyPage != 2 {
		t.Fatal("navigation changed")
	}
	path := filepath.Join(t.TempDir(), "client.json")
	if err := config.SaveClientSettings(path, m.Settings); err != nil {
		t.Fatal(err)
	}
	got, err := config.LoadClientSettings(path)
	if err != nil || got != m.Settings {
		t.Fatal(err, got)
	}
	m.options = true
	m.Home()
	if !m.AtHome() || m.options || m.Settings != got {
		t.Fatal("home")
	}
}
func TestMenuLobbyQUIC(t *testing.T) {
	server := network.NewServer("127.0.0.1:0", 0)
	server.UseMaze(true)
	if err := server.Listen(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx) }()
	defer func() { cancel(); <-done; server.Close() }()
	for _, route := range []string{"training", "solo", "coop-2", "coop-3"} {
		t.Run(route, func(t *testing.T) {
			m := Menu{Settings: config.DefaultClientSettings(), seed: seedEditor{value: "15"}}
			m.Settings.Admin = 1
			lobby, err := network.Dial(ctx, server.Addr())
			if err != nil {
				t.Fatal(err)
			}
			defer lobby.Close()
			list, err := lobby.Request(ctx, p.MessageList, route, p.LobbyInfo{}, "")
			if err != nil {
				t.Fatal(err)
			}
			training, limit := route == "training", 1
			switch route {
			case "training":
				m.selectFront(trainingScreen)
			case "solo":
				m.selectFront(soloScreen)
			case "coop-2":
				limit = 2
				m.selectFront(createScreen)
			case "coop-3":
				limit = 3
				m.selectFront(createScreen)
			}
			m.Server = list.Settings
			if training {
				if !m.tryTraining() {
					t.Fatal(m.trainingReason())
				}
			} else {
				m.requestRoom(limit, 15)
			}
			reply, err := lobby.Request(ctx, m.Request, route, m.Target, "")
			if err != nil {
				t.Fatal(err)
			}
			if reply.Lobby.Training != training || reply.Lobby.Limit != limit {
				t.Fatal(reply.Lobby)
			}
			client, err := lobby.Join(ctx, route, p.Ranger)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			// QUIC authoritative start remains explicit: client solo convenience
			// sends the same one action automatically, coop requires host click.
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case waiting := <-client.Snapshots():
				if waiting.WaitingHost != client.PlayerID() || waiting.LobbyLimit != limit {
					t.Fatalf("first ready: %+v", waiting)
				}
			}
			if err = client.SendAction(p.Action{Sequence: 1, Kind: p.ActionStart}); err != nil {
				t.Fatal(err)
			}
			for {
				select {
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				case snap := <-client.Snapshots():
					if snap.WaitingHost == 0 && len(snap.Players) == 1 && (snap.Training.Epoch != 0) == training {
						return
					}
				}
			}
		})
	}
}

func TestTrainingShortcut(t *testing.T) {
	for _, s := range []p.LobbySettings{{}, {Mode: "graph"}, {Mode: "maze", Fixed: true, Seed: 42}, {Mode: "maze", Fixed: true, Seed: p.TrainingSeed}, {Mode: "maze"}} {
		for _, unlocked := range []bool{false, true} {
			m := Menu{screen: trainingScreen, Server: s, limit: 2, seed: seedEditor{value: "-41"}}
			if unlocked {
				m.Settings.Admin = 1
			}
			allowed := unlocked && s.Mode == "maze" && (!s.Fixed || s.Seed == p.TrainingSeed)
			if m.tryTraining() != allowed {
				t.Fatal(s, unlocked)
			}
			if allowed && (m.Request != p.MessageCreate || m.Target.Limit != 1 || m.Target.Seed != p.TrainingSeed || !m.Target.HasSeed || !m.Target.Training) {
				t.Fatal(m.Target)
			}
			if !allowed && m.Request != "" {
				t.Fatal("bypassed policy")
			}
			m.Home()
			if m.limit != 2 || m.seed.value != "-41" {
				t.Fatal("overwrote form")
			}
			for _, screen := range []menuScreen{createScreen, soloScreen} {
				m.selectFront(screen)
				m.requestRoom(m.limit, p.TrainingSeed)
				if m.Request != "" || m.LobbyError == "" {
					t.Fatal("manual reserved seed bypass", screen, unlocked)
				}
			}
		}
	}
}

func Test47aMenuRoutes(t *testing.T) {
	m := Menu{Progression: config.Progression{Guardian: true, Ranger: true}}
	if m.homeItems()[0].screen != soloScreen || m.homeItems()[1].screen != createScreen || m.homeItems()[3].enabled {
		t.Fatal(m.homeItems())
	}
	m.pickHome(3)
	if !m.AtHome() || m.NeedsServer() {
		t.Fatal("locked shortcut")
	}
	m.Progression.Cleric = true
	m.pickHome(3)
	if m.screen != trainingScreen || !m.NeedsServer() {
		t.Fatal("progress unlock")
	}
	gen := m.FrontGeneration()
	m.Server = p.LobbySettings{Mode: "maze"}
	if !m.tryTraining() || m.Target.Limit != 1 || !m.Target.Training {
		t.Fatal(m.Target)
	}
	m.Home()
	if gen == m.FrontGeneration() || !m.AtHome() || m.Request != "" || m.Party.ID != 0 {
		t.Fatal("cancelled route not invalidated")
	}
	m.pickHome(0)
	m.requestRoom(3, 15)
	if m.Target.Limit != 1 || m.Target.Training {
		t.Fatal("solo")
	}
	m.Home()
	m.pickHome(1)
	m.requestRoom(1, 15)
	if m.Target.Limit != 2 {
		t.Fatal("coop lower bound")
	}
	m.requestRoom(3, 15)
	if m.Target.Limit != 3 {
		t.Fatal("coop limit three")
	}
	m.Home()
	m.pickHome(2)
	if !m.BrowserOpen() || m.NeedsServer() {
		t.Fatal("discovery must be independent")
	}
	m.SetManualAddress("26.4.3.2")
	if m.ManualEndpoint != "26.4.3.2:7777" {
		t.Fatal(m.ManualEndpoint)
	}
	m.Progression = config.Progression{}
	a := p.LobbyInfo{ID: 1, ServerID: "a", Endpoint: "26.1.1.1:7777", Count: 1, Limit: 3}
	b := p.LobbyInfo{ID: 1, ServerID: "b", Endpoint: "26.1.1.2:7777", Count: 1, Limit: 3}
	m.requestEnter(a)
	if m.Target.ID != a.ID || m.Target.Endpoint != a.Endpoint || m.Target.ServerID != a.ServerID || m.Request != p.MessageEnter {
		t.Fatal("lost address A")
	}
	m.Request = ""
	m.requestEnter(b)
	if m.Target.ID != b.ID || m.Target.Endpoint != b.Endpoint || m.Target.ServerID != b.ServerID || m.Request != p.MessageEnter {
		t.Fatal("lost address B")
	}
	m.Request = ""
	b.Training = true
	m.requestEnter(b)
	if m.Request != "" {
		t.Fatal("entered locked training")
	}
	b.Training = false
	b.Count = b.Limit
	m.requestEnter(b)
	if m.Request != "" {
		t.Fatal("entered full lobby")
	}
}
