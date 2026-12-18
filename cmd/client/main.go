package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"os"
	"time"

	gameConfig "dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/network"
	"dungeonforge/internal/protocol"
	gameRender "dungeonforge/internal/render"
	rl "github.com/gen2brain/raylib-go/raylib"
)

//go:embed icon.png
var windowIcon []byte

type connectResult struct {
	reply  protocol.Message
	kind   protocol.MessageKind
	lobby  *network.Lobby
	client *network.Client
	err    error
}
type notice struct {
	text    string
	expires time.Time
}

func main() {
	address := flag.String("server", "127.0.0.1:7777", "server address host:UDP-port")
	name := flag.String("name", fmt.Sprintf("Player%d", os.Getpid()), "player name")
	classFlag := flag.String("class", "", "guardian, ranger or cleric; empty opens selection")
	configPath := flag.String("config", "client.json", "client settings file")
	rendererFlag := flag.String("renderer", "3d", "renderer: voxel or 3d")
	debugFlag := flag.Bool("debug", false, "show renderer performance counters")
	assetRoot := flag.String("assets", "assets/stylized", "optional stylized renderer resource directory")
	flag.Parse()
	settings, settingsErr := gameConfig.LoadClientSettings(*configPath)
	if settingsErr != nil {
		fmt.Fprintln(os.Stderr, "Settings:", settingsErr)
	}
	provided := make(map[string]bool)
	flag.Visit(func(current *flag.Flag) { provided[current.Name] = true })
	if !provided["renderer"] {
		*rendererFlag = settings.Renderer
	}
	if !provided["debug"] {
		*debugFlag = settings.Debug
	}
	if !provided["assets"] {
		*assetRoot = settings.Assets
	}
	if _, err := gameRender.ParseMode(*rendererFlag); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	settings.Renderer, settings.Debug, settings.Assets = *rendererFlag, *debugFlag, *assetRoot
	var selected protocol.ClassID
	if *classFlag != "" {
		class, err := protocol.ParseClass(*classFlag)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		selected = class
	}
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagWindowResizable | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "DungeonForge - cooperative dungeon")
	if icon := rl.LoadImageFromMemory(".png", windowIcon, int32(len(windowIcon))); icon != nil && icon.Data != nil {
		rl.SetWindowIcon(*icon)
		rl.UnloadImage(icon)
	}
	rl.SetExitKey(0)
	rl.SetWindowMinSize(800, 540)
	if settings.Fullscreen {
		rl.ToggleBorderlessWindowed()
	}
	rl.SetTargetFPS(int32(settings.FPS))
	ui := gameRender.Menu{Settings: settings}
	var renderer *gameRender.Renderer
	var client *network.Client
	var lobby *network.Lobby
	defer func() {
		if client != nil {
			client.Close()
		}
		if lobby != nil {
			lobby.Close()
		}
		if renderer != nil {
			renderer.Close()
		}
		rl.CloseWindow()
	}()
	defer gameRender.LoadUIFont()()
	gameRender.SetLanguage(settings.Language)
	var rejoin protocol.EntityID
	var results chan connectResult
	installs := make(chan func())
	install := func(ctx context.Context, meta protocol.Welcome, d *dungeon.Dungeon) error {
		done := make(chan error, 1)
		select {
		case installs <- func() {
			if ctx.Err() != nil || !ui.NeedsServer() && rejoin == 0 {
				done <- context.Canceled
				return
			}
			renderer.InstallMap(meta.RunID, d)
			renderer.Run = meta
			done <- nil
		}:
		case <-ctx.Done():
			return ctx.Err()
		}
		select {
		case err := <-done:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	var reconnectAt, refreshAt time.Time
	var status string
	menu := false
	dirty := false
	var inputSequence, actionSequence uint32
	lastInput := time.Now()
	notices := make([]notice, 0, 8)
	retry := func(reason string) {
		ui.Party = protocol.LobbyInfo{}
		ui.Request = ""
		ui.Selected = ""
		ui.Lobbies = nil
		status = reason
		reconnectAt = time.Now().Add(3 * time.Second)
		menu = false
		notices = notices[:0]
	}
	for !rl.WindowShouldClose() && !ui.Quit {
		now := time.Now()
		if ui.Leave && client != nil {
			client.Close()
			client = nil
			ui.Leave = false
			ui.Home()
			rejoin = 0
			selected = ""
			retry("")
			reconnectAt = now
		}
		if ui.Resume {
			menu = false
			ui.Resume = false
		}
		if settings != ui.Settings {
			if settings.Fullscreen != ui.Settings.Fullscreen {
				rl.ToggleBorderlessWindowed()
			}
			if settings.Renderer != ui.Settings.Renderer {
				renderer.ToggleMode(settings.Assets)
			}
			renderer.SetDebug(ui.Settings.Debug)
			rl.SetTargetFPS(int32(ui.Settings.FPS))
			settings = ui.Settings
			gameRender.SetLanguage(settings.Language)
			dirty = true
		}
		if dirty && !rl.IsMouseButtonDown(rl.MouseButtonLeft) {
			dirty = false
			ui.Warning = ""
			if err := gameConfig.SaveClientSettings(*configPath, settings); err != nil {
				ui.Warning = "Could not save settings"
			}
		}
		if lobby != nil {
			select {
			case <-lobby.Done():
				lobby = nil
				retry("Connection lost")
			default:
			}
		}
		if client == nil && !ui.NeedsServer() && rejoin == 0 {
			status = ""
			reconnectAt = time.Time{}
			if lobby != nil {
				lobby.Close()
				lobby = nil
			}
		}
		if client == nil && results == nil && (ui.NeedsServer() || rejoin != 0) && !now.Before(reconnectAt) {
			kind, target := ui.Request, ui.Target
			switch {
			case lobby == nil:
				kind = ""
				status = "Connecting to server"
			case rejoin != 0:
				kind = protocol.MessageEnter
				target = protocol.LobbyInfo{ID: rejoin}
			case kind == "" && ui.Party.ID != 0 && ui.Selected != "":
				kind = protocol.MessageHello
			case kind == "" && !now.Before(refreshAt):
				kind = protocol.MessageList
			}
			if lobby == nil || kind != "" {
				results = make(chan connectResult, 1)
				pending := lobby
				lobby = nil
				if kind != "" && kind != protocol.MessageList {
					status = "Joining the party"
					ui.LobbyError = ""
				}
				go func(ch chan connectResult, class protocol.ClassID) {
					ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
					defer cancel()
					res := connectResult{kind: kind, lobby: pending}
					switch kind {
					case "":
						res.lobby, res.err = network.Dial(ctx, *address)
					case protocol.MessageHello:
						res.client, res.err = pending.JoinWithInstaller(ctx, *name, class, install)
					default:
						res.reply, res.err = pending.Request(ctx, kind, *name, target, "")
					}
					ch <- res
				}(results, ui.Selected)
			}
		}
		if renderer == nil {
			ui.Front(gameRender.Text("Preparing the dungeon"))
			rl.ClearWindowState(rl.FlagWindowHidden)
			if ui.Quit {
				break
			}
			renderer = gameRender.New(gameRender.Options{Renderer: settings.Renderer, Debug: settings.Debug, AssetRoot: settings.Assets})
			continue
		}
		select {
		case apply := <-installs:
			apply()
		case result := <-results:
			results = nil
			if result.kind != "" && result.kind != protocol.MessageList {
				ui.Request = ""
			}
			status = ""
			switch {
			case result.err != nil:
				if result.lobby == nil {
					if ui.Request == protocol.MessageCreate {
						ui.Request = ""
						ui.LobbyError = "Server unavailable"
						break
					}
					retry("Server unavailable")
					break
				}
				lobby = result.lobby
				ui.Selected = ""
				ui.LobbyError = result.err.Error()
				rejoin = 0
				selected = ""
				refreshAt = now
			case result.client != nil:
				client = result.client
				inputSequence, actionSequence = 0, 0
				notices = notices[:0]
			case result.kind == "":
				lobby = result.lobby
				refreshAt = now
			default:
				lobby = result.lobby
				ui.Party = result.reply.Lobby
				ui.Lobbies = result.reply.Lobbies
				refreshAt = now.Add(time.Second)
				if result.kind != protocol.MessageList {
					rejoin = 0
					ui.Selected = selected
					selected = ""
				}
			}
		default:
		}
		if client != nil {
		drain:
			for {
				select {
				case snapshot := <-client.Snapshots():
					renderer.AddSnapshot(snapshot)
				case event := <-client.Events():
					notices = append(notices, notice{text: event.Text, expires: now.Add(7 * time.Second)})
				case <-client.Errors():
					rejoin = ui.Party.ID
					selected = ui.Selected
					client.Close()
					client = nil
					retry("Connection lost")
					break drain
				default:
					break drain
				}
			}
		}
		if client == nil {
			loading := gameRender.Text(status)
			if now.Before(reconnectAt) {
				loading += fmt.Sprintf(gameRender.Text("  /  Retry in %ds"), 1+int(reconnectAt.Sub(now).Seconds()))
			}
			if !ui.NeedsServer() && rejoin == 0 {
				loading = ""
			}
			ui.Front(loading)
			continue
		}
		if !renderer.Ready() {
			ui.Front(gameRender.Text("Waiting for world data"))
			continue
		}
		active := notices[:0]
		for _, n := range notices {
			if n.expires.After(now) {
				active = append(active, n)
			}
		}
		notices = active
		localID := client.PlayerID()
		snapshot := renderer.Current(localID)
		local, hasLocal := gameRender.LocalPlayer(snapshot, localID)
		if ui.InSettings() {
			ui.Front("")
			continue
		}
		choosing := snapshot.RewardOpen(local)
		if rl.IsKeyPressed(rl.KeyEscape) && (menu || !choosing || !renderer.CancelReward(local)) {
			menu = !menu
			ui.ResetSkillSelection()
		}
		if !hasLocal {
			ui.Front(gameRender.Text("Waiting for hero"))
			continue
		}
		aim := renderer.MouseGround()
		move := protocol.Vec2{}
		if !menu && !choosing {
			move = renderer.Movement()
		}
		aimDirection := protocol.Vec2{Y: 1}
		if menu {
			aimDirection = local.Aim
			aim = local.Position.Add(local.Aim)
		} else {
			aimDirection = aim.Sub(local.Position).Normalize()
			if aimDirection == (protocol.Vec2{}) {
				aimDirection = local.Aim
			}
		}
		if now.Sub(lastInput) >= time.Second/30 {
			inputSequence++
			_ = client.SendInput(protocol.Input{Sequence: inputSequence, Move: move, Aim: aimDirection})
			lastInput = now
		}
		sendAction := func(action protocol.Action) {
			actionSequence++
			action.Sequence = actionSequence
			if err := client.SendAction(action); err != nil {
				status = err.Error()
			}
		}
		send := func(kind protocol.ActionKind, slot protocol.AbilitySlot, choice int) {
			sendAction(protocol.Action{Kind: kind, Slot: slot, Choice: choice, OfferToken: local.Offer.Token, HasAim: kind == protocol.ActionAbility, AimPoint: aim})
		}
		if !menu && snapshot.WaitingHost == 0 && !snapshot.Defeat && !snapshot.Victory && !local.Dead {
			if choosing {
				if slot, choice := renderer.RewardInput(local); choice != 0 {
					send(protocol.ActionUpgrade, slot, choice)
				}
			} else {
				if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
					send(protocol.ActionAttack, "", 0)
				}
				if rl.IsKeyPressed(rl.KeySpace) || rl.IsKeyPressed(rl.KeyLeftShift) || rl.IsKeyPressed(rl.KeyRightShift) {
					send(protocol.ActionDash, "", 0)
				}
				if rl.IsKeyPressed(rl.KeyQ) {
					send(protocol.ActionAbility, protocol.SlotQ, 0)
				}
				if rl.IsKeyPressed(rl.KeyE) {
					send(protocol.ActionAbility, protocol.SlotE, 0)
				}
				if rl.IsKeyPressed(rl.KeyR) {
					send(protocol.ActionAbility, protocol.SlotR, 0)
				}
				if rl.IsKeyPressed(rl.KeyF) {
					send(protocol.ActionFountain, "", 0)
				}
			}
		}
		var overlay func()
		if menu {
			overlay = func() { ui.Overlay(local, sendAction) }
		} else {
			renderer.UpdateCamera(snapshot, localID, rl.GetFrameTime())
			if snapshot.WaitingHost != 0 {
				overlay = func() { gameRender.StartPanel(snapshot, localID, func() { send(protocol.ActionStart, "", 0) }) }
			}
		}
		texts := make([]string, len(notices))
		for i, n := range notices {
			texts[i] = n.text
		}
		renderer.Draw(snapshot, localID, aim, texts, overlay, status)
	}
}
