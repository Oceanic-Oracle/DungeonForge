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

// A snapshot can dismiss a window before the click on it is processed.
type clickGuard struct{ captured bool }

func (g *clickGuard) update(captured bool) bool {
	allowed := !captured && !g.captured
	g.captured = captured
	return allowed
}

func main() {
	address := flag.String("server", "127.0.0.1:7777", "server address host:UDP-port (overrides client.json server)")
	name := flag.String("name", fmt.Sprintf("Player%d", os.Getpid()), "player name")
	classFlag := flag.String("class", "", "guardian, ranger or cleric; empty opens selection")
	configPath := flag.String("config", "client.json", "client settings file")
	rendererFlag := flag.String("renderer", "3d", "renderer: voxel or 3d")
	noShadows := flag.Bool("no-shadows", false, "skip the 3D shadow-map pass (preserves models, lighting and contact shadows)")
	debugFlag := flag.Bool("debug", false, "show renderer performance counters")
	assetRoot := flag.String("assets", "assets/stylized", "optional stylized renderer resource directory")
	mute := flag.Bool("mute", false, "disable game audio")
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
	if !provided["server"] && settings.Server != "" {
		*address = settings.Server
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
	var assetProblem error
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
	defer gameRender.CloseUI()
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
			if renderer.Run.RunID != meta.RunID {
				ui.ResetRewardHistory()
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
	var dealToken uint64
	var fountainRequested time.Time
	menu := false
	var epoch uint64
	dirty := false
	var inputSequence, actionSequence uint32
	var attackGuard clickGuard
	lastInput := time.Now()
	notices := make([]notice, 0, 8)
	retry := func(reason string) {
		attackGuard.captured = true
		ui.Party = protocol.LobbyInfo{}
		ui.Request = ""
		ui.Selected = ""
		ui.Lobbies = nil
		ui.Server = protocol.LobbySettings{}
		status = reason
		reconnectAt = time.Now().Add(3 * time.Second)
		dealToken = 0
		fountainRequested = time.Time{}
		menu = false
		ui.ResetOverlay()
		ui.ResetTrainingPassive()
		ui.TrainingOpen = false
		notices = notices[:0]
	}
	for !rl.WindowShouldClose() && !ui.Quit {
		now := time.Now()
		focused := rl.IsWindowFocused()
		ui.BeginUIFrame(now, focused)
		if ui.Retry && client == nil && results == nil {
			ui.Retry = false
			if lobby != nil {
				lobby.Close()
				lobby = nil
			}
			ui.Server = protocol.LobbySettings{}
			ui.LobbyError = ""
			reconnectAt = now
		}
		if ui.Leave && client != nil {
			client.Close()
			client = nil
			renderer.ResetSession()
			ui.Leave = false
			ui.Home()
			rejoin = 0
			selected = ""
			retry("")
			reconnectAt = now
		}
		if ui.Resume {
			dealToken = 0
			menu = false
			ui.Resume = false
		}
		if settings != ui.Settings {
			if settings.Fullscreen != ui.Settings.Fullscreen {
				rl.ToggleBorderlessWindowed()
			}
			if settings.Renderer != ui.Settings.Renderer {
				renderer.ToggleMode(settings.Assets)
				assetProblem = renderer.ActorLoadError()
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
			renderer = gameRender.New(gameRender.Options{DisableShadows: *noShadows, Renderer: settings.Renderer, Debug: settings.Debug, AssetRoot: settings.Assets})
			assetProblem = renderer.ActorLoadError()
			if assetProblem != nil {
				fmt.Fprintln(os.Stderr, "3D assets:", assetProblem)
			}
			if !*mute && settings.EffectsVolume > 0 {
				renderer.EnableAudio(settings.EffectsVolume)
			}
			continue
		}
		if assetProblem != nil {
			// Do not enter gameplay with primitive stand-ins. Leave the reason
			// on screen even when launched by double-click without a console.
			ui.AssetError(assetProblem.Error())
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
				epoch = 0
				ui.TrainingOpen = false
				inputSequence, actionSequence = 0, 0
				notices = notices[:0]
			case result.kind == "":
				lobby = result.lobby
				refreshAt = now
			default:
				lobby = result.lobby
				ui.Server = result.reply.Settings
				ui.Party = result.reply.Lobby
				if result.kind == protocol.MessageLeave && ui.AtHome() {
					ui.Home()
				}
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
					if event.Kind == protocol.EventRejected && event.PlayerID == client.PlayerID() {
						fountainRequested = time.Time{}
						switch event.Text {
						case "invalid relic upgrade", "invalid relic swap":
							ui.RejectRelic()
						case "expired chest offer", "invalid relic slot", "duplicate needs no slot":
							renderer.RefreshChest()
						case "you are stunned", "dead players cannot act":
							ui.RejectRelic()
							renderer.RejectChest()
						}
					}
					notices = append(notices, notice{text: event.Text, expires: now.Add(7 * time.Second)})
				case <-client.Errors():
					rejoin = ui.Party.ID
					selected = ui.Selected
					client.Close()
					client = nil
					renderer.ResetSession()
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
			ui.RetryAvailable = now.Before(reconnectAt)
			ui.Front(loading)
			if ui.AtHome() && rejoin != 0 {
				rejoin = 0
				selected = ""
			}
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
		training := snapshot.Training.Epoch != 0 && snapshot.WaitingHost == 0
		if epoch != snapshot.Training.Epoch {
			renderer.ResetRunWindows()
			attackGuard.captured = true
			fountainRequested = time.Time{}
			ui.ResetTrainingPassive()
			if epoch != 0 {
				menu = false
				ui.ResetOverlay()
				ui.TrainingOpen = false
			}
			epoch = snapshot.Training.Epoch
			notices = nil
			dealToken = 0
			ui.ResetRewardHistory()
			ui.CancelRelicSelection()
			ui.ResetSkillSelection()
		}
		choosing := snapshot.RewardOpen(local)
		captured := false
		ui.RunEnded = snapshot.Victory || snapshot.Defeat
		ui.InventoryBlocked = !gameRender.CanOpenInventory(snapshot, local, hasLocal, choosing, dealToken != 0)
		if menu && (snapshot.Defeat || snapshot.Victory || local.Dead) && ui.InventoryVisible() {
			ui.ResetOverlay()
			menu = false
			captured = true
		}
		esc := focused && rl.IsKeyPressed(rl.KeyEscape)
		if training && !menu && dealToken == 0 && !renderer.AwaitingChest() && (!choosing || ui.TrainingOpen) {
			if focused && rl.IsKeyPressed(rl.KeyT) || ui.TrainingOpen && esc {
				ui.ToggleTraining(esc)
				captured = true
			}
			if snapshot.Defeat || snapshot.Victory {
				ui.TrainingOpen = true
			}
		}
		practiceUI := ui.TrainingOpen || captured
		if !gameRender.DealOpen(snapshot, local, dealToken) {
			dealToken = 0
		}
		altarOpen := renderer.AltarOpen(snapshot, local)
		choiceOpen := renderer.ChestOpen(snapshot, local) || altarOpen
		mapBlocked := practiceUI || choiceOpen || !hasLocal || menu || choosing || dealToken != 0 || snapshot.WaitingHost != 0 || snapshot.Defeat || snapshot.Victory
		mapInput := renderer.MapInput(mapBlocked)
		if practiceUI {
			dealToken = 0
			renderer.CloseAltar()
			renderer.CloseChest()
			choiceOpen = false
		} else if choiceOpen && esc && !renderer.AwaitingChest() {
			renderer.CloseAltar()
			renderer.CloseChest()
			choiceOpen = false
			practiceUI = true
		} else if !mapInput && dealToken != 0 && esc {
			dealToken = 0
			practiceUI = true
		} else if !choiceOpen && !mapInput {
			keyI := focused && rl.IsKeyPressed(rl.KeyI)
			switch {
			case menu && esc:
				ui.Back()
			case menu && keyI:
				ui.InventoryKey()
			case esc:
				if !choosing || !renderer.CancelReward(local) {
					ui.ResetOverlay()
					menu = true
				} else {
					practiceUI = true
				}
			case keyI && !ui.InventoryBlocked:
				ui.ResetOverlay()
				ui.OpenInventory(true)
				menu = true
			}
		}
		if !hasLocal {
			ui.Front(gameRender.Text("Waiting for hero"))
			continue
		}
		aim := renderer.MouseGround()
		move := protocol.Vec2{}
		if focused && !practiceUI && !choiceOpen && !mapInput && !menu && !choosing && dealToken == 0 && !local.Dead && !snapshot.Defeat && !snapshot.Victory {
			move = renderer.Movement()
		}
		aimDirection := protocol.Vec2{Y: 1}
		if !focused || practiceUI || choiceOpen || choosing || menu || mapInput || dealToken != 0 {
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
			_ = client.SendInput(protocol.Input{Epoch: epoch, Sequence: inputSequence, Move: move, Aim: aimDirection})
			lastInput = now
		}
		sendAction := func(action protocol.Action) {
			actionSequence++
			action.Epoch = epoch
			action.Sequence = actionSequence
			if err := client.SendAction(action); err != nil {
				if action.Kind == protocol.ActionEquip || action.Kind == protocol.ActionImproveRelic {
					ui.RejectRelic()
				}
				if action.Kind == protocol.ActionClaim {
					renderer.RejectChest()
				}
				status = err.Error()
			}
		}
		send := func(kind protocol.ActionKind, slot protocol.AbilitySlot, choice int) {
			sendAction(protocol.Action{Kind: kind, Slot: slot, Choice: choice, OfferToken: local.Offer.Token, HasAim: kind == protocol.ActionAbility, AimPoint: aim})
		}
		interaction := renderer.Interaction(snapshot, local)
		if interaction != protocol.ActionFountain || now.Sub(fountainRequested) > 2*time.Second {
			fountainRequested = time.Time{}
		}
		controls := focused && fountainRequested.IsZero() && !practiceUI && !choiceOpen && !mapInput && !menu && snapshot.WaitingHost == 0 && !snapshot.Defeat && !snapshot.Victory && !local.Dead
		attackAllowed := attackGuard.update(!controls || choosing || dealToken != 0)
		if controls {
			if dealToken != 0 {
				choice := renderer.DealInput(local)
				if choice == 4 {
					dealToken = 0
				} else if choice != 0 {
					sendAction(protocol.Action{Kind: protocol.ActionDeal, Choice: choice, OfferToken: dealToken})
				}
			} else if choosing {
				if slot, choice := renderer.RewardInput(local); choice != 0 {
					send(protocol.ActionUpgrade, slot, choice)
				}
			} else if rl.IsKeyPressed(rl.KeyF) && interaction != "" {
				attackGuard.captured = true
				switch interaction {
				case protocol.ActionAwaken:
					renderer.OpenAltar(local)
					altarOpen, choiceOpen = true, true
				case protocol.ActionClaim:
					choiceOpen = renderer.OpenChest(local)
				case protocol.ActionDeal:
					dealToken = local.Deal.Token
					renderer.OpenDeal()
				case protocol.ActionFountain:
					fountainRequested = now
					send(protocol.ActionFountain, "", 0)
				}
			} else if !local.Conditions.Active(protocol.Fear, snapshot.Tick) && !local.Conditions.Active(protocol.Stun, snapshot.Tick) {
				if attackAllowed && !gameRender.UIBlocksAttack() && rl.IsMouseButtonPressed(rl.MouseButtonLeft) && !renderer.OverHotbar() && !gameRender.OverConditions(local, snapshot) {
					send(protocol.ActionAttack, "", 0)
				}
				if rl.IsKeyPressed(rl.KeySpace) || rl.IsKeyPressed(rl.KeyLeftShift) || rl.IsKeyPressed(rl.KeyRightShift) {
					send(protocol.ActionDash, "", 0)
				}
				if !local.Conditions.Active(protocol.Silence, snapshot.Tick) {
					if rl.IsKeyPressed(rl.KeyQ) {
						send(protocol.ActionAbility, protocol.SlotQ, 0)
					}
					if rl.IsKeyPressed(rl.KeyE) {
						send(protocol.ActionAbility, protocol.SlotE, 0)
					}
					if rl.IsKeyPressed(rl.KeyR) {
						send(protocol.ActionAbility, protocol.SlotR, 0)
					}
				}

			}
		}
		var overlay func()
		if ui.TrainingOpen {
			renderer.UpdateCamera(snapshot, localID, rl.GetFrameTime())
			overlay = func() { ui.TrainingPanel(snapshot, local, sendAction) }
		} else if menu {
			overlay = func() { ui.Overlay(local, sendAction) }
		} else if mapInput {
			overlay = renderer.MapOverlay(snapshot, localID)
		} else {
			renderer.UpdateCamera(snapshot, localID, rl.GetFrameTime())
			if altarOpen && choiceOpen {
				overlay = func() { renderer.DrawAltar(sendAction) }
			} else if choiceOpen && (renderer.LidRaised() || renderer.AwaitingChest()) {
				overlay = func() { renderer.DrawChest(local, sendAction) }
			} else if dealToken != 0 {
				renderer.DrawDealScene(snapshot, localID, nil)
				continue
			}
			if snapshot.WaitingHost != 0 {
				overlay = func() {
					ui.WaitingPanel(snapshot, localID, func() { send(protocol.ActionStart, "", 0) })
				}
			}
		}
		texts := make([]string, len(notices))
		for i, n := range notices {
			texts[i] = n.text
		}
		renderer.WaitingWithoutCopy = !ui.CanCopySeed()
		renderer.HideRunDialogs = menu || ui.TrainingOpen
		renderer.HideInteraction = !fountainRequested.IsZero() || menu || mapInput || practiceUI || choiceOpen || dealToken != 0
		renderer.Draw(snapshot, localID, aim, texts, overlay, status)
	}
}
