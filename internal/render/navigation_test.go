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
func TestMenuSettingsReturn(t *testing.T) {
	m := Menu{options: true, Settings: config.DefaultClientSettings(), showRelics: true, historyPage: 2, drag: true}
	m.Settings.Language = "en"
	m.Settings.Renderer = "voxel"
	m.Settings.Fullscreen = false
	m.Settings.FPS = 71
	m.InventoryKey()
	if m.inventory || !m.InSettings() {
		t.Fatal("settings lost focus")
	}
	m.Back()
	if m.Resume || m.options || m.drag || !m.showRelics || m.historyPage != 2 {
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
	m := Menu{limit: 2, seed: seedEditor{value: "15"}}
	for _, route := range []string{"shortcut", "manual", "ordinary"} {
		t.Run(route, func(t *testing.T) {
			lobby, err := network.Dial(ctx, server.Addr())
			if err != nil {
				t.Fatal(err)
			}
			defer lobby.Close()
			list, err := lobby.Request(ctx, p.MessageList, route, p.LobbyInfo{}, "")
			if err != nil {
				t.Fatal(err)
			}
			m.Server = list.Settings
			switch route {
			case "shortcut":
				if !m.tryTraining() {
					t.Fatal(m.trainingReason())
				}
			case "manual":
				m.requestRoom(m.limit, p.TrainingSeed)
			default:
				seed, issue := parseSeed(m.seed.value)
				if issue != "" {
					t.Fatal(issue)
				}
				m.requestRoom(m.limit, seed)
			}
			reply, err := lobby.Request(ctx, m.Request, route, m.Target, "")
			if err != nil {
				t.Fatal(err)
			}
			training := route != "ordinary"
			if reply.Lobby.Training != training || training && reply.Lobby.Limit != 1 || !training && reply.Lobby.Limit != 2 {
				t.Fatal(reply.Lobby)
			}
			c, err := lobby.Join(ctx, route, p.Ranger)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if err = c.SendAction(p.Action{Sequence: 1, Kind: p.ActionStart}); err != nil {
				t.Fatal(err)
			}
			for {
				select {
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				case s := <-c.Snapshots():
					if s.WaitingHost == 0 && len(s.Players) == 1 && (s.Training.Epoch != 0) == training {
						m.Home()
						return
					}
				}
			}
		})
	}
}

func TestTrainingShortcut(t *testing.T) {
	for _, s := range []p.LobbySettings{{}, {Mode: "graph"}, {Mode: "maze", Fixed: true, Seed: 42}, {Mode: "maze", Fixed: true, Seed: p.TrainingSeed}, {Mode: "maze"}} {
		m := Menu{screen: trainingScreen, Server: s, limit: 2, seed: seedEditor{value: "-41"}}
		allowed := s.Mode == "maze" && (!s.Fixed || s.Seed == p.TrainingSeed)
		if m.tryTraining() != allowed {
			t.Fatal(s)
		}
		if allowed && (m.Request != p.MessageCreate || m.Target.Limit != 1 || m.Target.Seed != p.TrainingSeed || !m.Target.HasSeed || m.Target.Training) {
			t.Fatal(m.Target)
		}
		if !allowed && m.Request != "" {
			t.Fatal("bypassed policy")
		}
		m.Home()
		if m.limit != 2 || m.seed.value != "-41" {
			t.Fatal("overwrote form")
		}
		m.requestRoom(m.limit, p.TrainingSeed)
		if m.Target.Limit != 2 || m.Target.Seed != p.TrainingSeed {
			t.Fatal("manual seed")
		}
	}
}
