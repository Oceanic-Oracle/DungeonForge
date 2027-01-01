package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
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
	generation uint64
	endpoint   string
	reply      protocol.Message
	kind       protocol.MessageKind
	lobby      *network.Lobby
	client     *network.Client
	err        error
}
type discoveryResult struct {
	generation uint64
	manual     string
	rooms      []protocol.LobbyInfo
	err        error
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

// A mouse button held when a menu or HUD captured it cannot turn into a
// movement/dash/ability bind as the overlay disappears. Require release;
// keyboard controls and fresh gameplay clicks remain unaffected.
type mouseControlGuard struct{ latched bool }

func (g *mouseControlGuard) allow(blocked, held bool) bool {
	if blocked && held {
		g.latched = true
	}
	if !held {
		g.latched = false
	}
	return !blocked && !g.latched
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
	provided := make(map[string]bool)
	flag.Visit(func(current *flag.Flag) { provided[current.Name] = true })
	// A packaged Windows client may be launched from a shortcut whose
	// working directory is not the package. Explicit flags win.
	if runtime.GOOS == "windows" && !provided["config"] {
		if _, err := os.Stat(*configPath); os.IsNotExist(err) {
			if exe, err := os.Executable(); err == nil {
				candidate := filepath.Join(filepath.Dir(exe), *configPath)
				if _, err := os.Stat(candidate); err == nil {
					*configPath = candidate
				}
			}
		}
	}
	settings, settingsErr := gameConfig.LoadClientSettings(*configPath)
	if settingsErr != nil {
		fmt.Fprintln(os.Stderr, "Settings:", settingsErr)
	}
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
	// Only resolve an asset path for this launch; keep explicit settings
	// intact so packages remain movable.
	if runtime.GOOS == "windows" && !provided["assets"] && !filepath.IsAbs(*assetRoot) {
		if _, err := os.Stat(*assetRoot); os.IsNotExist(err) {
			candidate := filepath.Join(filepath.Dir(*configPath), *assetRoot)
			if _, err := os.Stat(candidate); err == nil {
				*assetRoot = candidate
			}
		}
	}
	settings.Renderer, settings.Debug = *rendererFlag, *debugFlag
	if provided["assets"] {
		settings.Assets = *assetRoot
	}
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
	var display displayWindow
	display.apply(settings.DisplayMode())
	rl.SetTargetFPS(int32(settings.FPS))
	progressPath := gameConfig.ProgressionPath(*configPath)
	progress, progressErr := gameConfig.LoadProgression(progressPath)
	ui := gameRender.Menu{Settings: settings, Progression: progress}
	var progressHistoryErr error
	ui.History, progressHistoryErr = gameConfig.LoadHistory(progressPath)
	if progressHistoryErr != nil {
		fmt.Fprintln(os.Stderr, "Statistics:", progressHistoryErr)
	}
	var retryHistoryAt time.Time
	if progressErr != nil {
		fmt.Fprintln(os.Stderr, "Progression:", progressErr)
		ui.Warning = "Could not read progression"
	}
	appCtx, cancelApp := context.WithCancel(context.Background())
	defer cancelApp()
	primaryAddress, primaryError := "", ""
	if provided["server"] {
		var err error
		primaryAddress, err = network.NormalizeAddress(*address)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Server address:", err)
			primaryError = "Invalid server address"
		}
	} else {
		host, err := startLocalHost(appCtx)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Embedded server:", err)
			primaryError = "Local server unavailable"
		} else {
			primaryAddress = host.Address
			defer host.Close()
		}
	}
	if provided["server"] || *address != "127.0.0.1:7777" {
		ui.SetManualAddress(*address)
	}
	discovery, discoveryErr := network.StartDiscovery(appCtx)
	if discoveryErr != nil {
		fmt.Fprintln(os.Stderr, "LAN discovery:", discoveryErr)
	}
	defer discovery.Close()
	gameRender.SetActiveBindings(settings.Bindings)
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
	var rejoinAddress, clientEndpoint, lobbyEndpoint string
	var discoveryResults chan discoveryResult
	var cancelConnect context.CancelFunc
	var pendingGeneration uint64
	var refreshDiscoveryAt time.Time
	var soloStartSent, enteredGameplay bool
	var results chan connectResult
	installs := make(chan func())
	install := func(ctx context.Context, generation uint64, meta protocol.Welcome, d *dungeon.Dungeon) error {
		done := make(chan error, 1)
		select {
		case installs <- func() {
			if ctx.Err() != nil || generation != ui.FrontGeneration() || !ui.NeedsServer() && rejoin == 0 {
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
	settingsSaves := settingsSaveGate{latest: settings}
	flushSettings := func(now time.Time, final bool) {
		attempted, err := settingsSaves.flush(now, !final && rl.IsMouseButtonDown(rl.MouseButtonLeft), final, func(value gameConfig.ClientSettings) error {
			return gameConfig.SaveClientSettings(*configPath, value)
		})
		if !attempted {
			return
		}
		if err != nil {
			ui.Warning = "Could not save settings"
			fmt.Fprintln(os.Stderr, "Settings:", err)
		} else if ui.Warning == "Could not save settings" {
			ui.Warning = ""
		}
	}
	defer func() {
		// The last draw may have changed a setting just before a window
		// close. Save the latest value once, without reapplying display/audio.
		settingsSaves.observe(ui.Settings)
		flushSettings(time.Now(), true)
	}()
	var inputSequence, actionSequence uint32
	var attackGuard clickGuard
	var mouseGuard mouseControlGuard
	var gameplay gameRender.GameplayInput
	var inputClock inputCadence
	notices := make([]notice, 0, 8)
	var failedCompletion gameConfig.Completion
	var retryCompletionAt time.Time
	var completionStatus string
	recordCompletion := func(c gameConfig.Completion) {
		if ui.Progression.Completed(c.Class) || c == failedCompletion && time.Now().Before(retryCompletionAt) {
			return
		}
		wasUnlocked := ui.TrainingUnlocked()
		next, err := gameConfig.RecordCompletion(progressPath, c)
		// RecordCompletion can return valid class markers and an error
		// from a different marker. Never discard independently completed
		// classes because of an unrelated corrupt file.
		ui.Progression.Guardian = ui.Progression.Guardian || next.Guardian
		ui.Progression.Ranger = ui.Progression.Ranger || next.Ranger
		ui.Progression.Cleric = ui.Progression.Cleric || next.Cleric
		if err != nil {
			fmt.Fprintln(os.Stderr, "Progression:", err)
			if !next.Completed(c.Class) {
				failedCompletion, retryCompletionAt = c, time.Now().Add(10*time.Second)
				completionStatus = "Could not save completion"
				notices = append(notices, notice{text: "Could not save completion", expires: time.Now().Add(10 * time.Second)})
				return
			}
			notices = append(notices, notice{text: "Could not read progression", expires: time.Now().Add(10 * time.Second)})
		}
		completionStatus = fmt.Sprintf(gameRender.Text("Class completion saved (%d/3)"), ui.Progression.Count())
		if !wasUnlocked && ui.TrainingUnlocked() {
			completionStatus = "Training unlocked"
			notices = append(notices, notice{text: "Training unlocked", expires: time.Now().Add(7 * time.Second)})
		}
	}
	retry := func(reason string) {
		attackGuard.captured = true
		ui.Party = protocol.LobbyInfo{}
		ui.Request = ""
		ui.Selected = ""
		soloStartSent = false
		ui.Server = protocol.LobbySettings{}
		status = reason
		completionStatus = ""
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
		if renderer != nil {
			ui.HandleDisplayShortcut()
		}
		if results != nil && pendingGeneration != ui.FrontGeneration() && cancelConnect != nil {
			cancelConnect()
		}
		if ui.BrowserOpen() && discoveryResults == nil && (ui.DiscoveryRefresh || !now.Before(refreshDiscoveryAt)) {
			ui.DiscoveryRefresh = false
			ui.DiscoveryBusy = true
			discoveryResults = make(chan discoveryResult, 1)
			go func(ch chan discoveryResult, generation uint64, manual string) {
				ctx, cancel := context.WithTimeout(appCtx, 4*time.Second)
				defer cancel()
				rooms, err := discovery.Lobbies(ctx, *name, primaryAddress, manual)
				ch <- discoveryResult{generation: generation, manual: manual, rooms: rooms, err: err}
			}(discoveryResults, ui.FrontGeneration(), ui.ManualEndpoint)
		}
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
			rejoinAddress = ""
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
			if renderer != nil {
				renderer.ConfigureAudio(&ui, *mute)
			}
			display.apply(ui.Settings.DisplayMode())
			if settings.Renderer != ui.Settings.Renderer {
				renderer.ToggleMode(*assetRoot)
				assetProblem = renderer.ActorLoadError()
			}
			renderer.SetDebug(ui.Settings.Debug)
			renderer.SetSaturation(ui.Settings.Saturation)
			rl.SetTargetFPS(int32(ui.Settings.FPS))
			settings = ui.Settings
			gameRender.SetActiveBindings(settings.Bindings)
			gameRender.SetLanguage(settings.Language)
			settingsSaves.observe(settings)
		}
		flushSettings(now, false)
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
		desired := frontEndpoint(primaryAddress, rejoinAddress, rejoin, ui.Request, ui.Target, ui.Party)
		if client == nil && (ui.NeedsServer() || rejoin != 0) && desired == "" {
			status = ""
			ui.Request = ""
			ui.LobbyError = primaryError
		}
		if client == nil && results == nil && desired != "" && (ui.NeedsServer() || rejoin != 0) && !now.Before(reconnectAt) {
			kind, target := ui.Request, ui.Target
			if lobby != nil && ui.Party.ID == 0 && lobbyEndpoint != desired {
				lobby.Close()
				lobby = nil
			}
			switch {
			case lobby == nil:
				kind = ""
				status = "Connecting to server"
			case rejoin != 0:
				kind = protocol.MessageEnter
				target = protocol.LobbyInfo{ID: rejoin, Endpoint: desired}
			case kind == "" && ui.Party.ID != 0 && ui.Selected != "":
				kind = protocol.MessageHello
			case kind == "" && !now.Before(refreshAt) && (ui.Server.Mode == "" || ui.Party.ID != 0):
				kind = protocol.MessageList
			}
			if lobby == nil || kind != "" {
				results = make(chan connectResult, 1)
				pending := lobby
				lobby = nil
				pendingGeneration = ui.FrontGeneration()
				ctx, cancel := context.WithTimeout(appCtx, 15*time.Second)
				cancelConnect = cancel
				if kind == protocol.MessageCreate {
					switch {
					case target.Training:
						status = "Preparing training"
					case target.Limit == 1:
						status = "Preparing solo game"
					default:
						status = "Creating lobby"
					}
				} else if kind != "" && kind != protocol.MessageList {
					status = "Joining the party"
				}
				if kind != "" && kind != protocol.MessageList {
					ui.LobbyError = ""
				}
				go func(ch chan connectResult, class protocol.ClassID, generation uint64, endpoint string) {
					defer cancel()
					res := connectResult{kind: kind, lobby: pending, generation: generation, endpoint: endpoint}
					switch kind {
					case "":
						res.lobby, res.err = network.Dial(ctx, endpoint)
					case protocol.MessageHello:
						res.client, res.err = pending.JoinWithInstaller(ctx, *name, class, func(ctx context.Context, meta protocol.Welcome, d *dungeon.Dungeon) error {
							return install(ctx, generation, meta, d)
						})
					default:
						stop := context.AfterFunc(ctx, pending.Close)
						res.reply, res.err = pending.Request(ctx, kind, *name, target, "")
						stop()
					}
					ch <- res
				}(results, ui.Selected, pendingGeneration, desired)
			}
		}
		if renderer == nil {
			ui.Front(gameRender.Text("Preparing the dungeon"))
			rl.ClearWindowState(rl.FlagWindowHidden)
			if ui.Quit {
				break
			}
			renderer = gameRender.New(gameRender.Options{DisableShadows: *noShadows, Renderer: settings.Renderer, Debug: settings.Debug, AssetRoot: *assetRoot})
			renderer.SetSaturation(settings.Saturation)
			assetProblem = renderer.ActorLoadError()
			if assetProblem != nil {
				fmt.Fprintln(os.Stderr, "3D assets:", assetProblem)
			}
			renderer.ConfigureAudio(&ui, *mute)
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
		case found := <-discoveryResults:
			discoveryResults = nil
			if found.generation == ui.FrontGeneration() && found.manual == ui.ManualEndpoint && ui.BrowserOpen() {
				ui.DiscoveryBusy = false
				ui.DiscoveryError = ""
				ui.Lobbies = found.rooms
				if found.err != nil {
					fmt.Fprintln(os.Stderr, "Discovery:", found.err)
					ui.DiscoveryError = "Network search incomplete"
				}
				refreshDiscoveryAt = now.Add(2 * time.Second)
			} else if ui.BrowserOpen() {
				ui.DiscoveryRefresh = true
			}
		case result := <-results:
			results = nil
			cancelConnect = nil
			if result.generation != ui.FrontGeneration() || !ui.NeedsServer() && rejoin == 0 {
				if result.client != nil {
					result.client.Close()
				} else if result.lobby != nil {
					result.lobby.Close()
				}
				break
			}
			if result.kind != "" && result.kind != protocol.MessageList {
				ui.Request = ""
			}
			status = ""
			switch {
			case result.err != nil:
				if result.lobby == nil {
					if ui.Request == protocol.MessageCreate || ui.Request == protocol.MessageEnter {
						ui.Request = ""
						ui.LobbyError = "Server unavailable"
						reconnectAt = now.Add(time.Second)
						break
					}
					retry("Server unavailable")
					break
				}
				if result.kind == protocol.MessageEnter && rejoin == 0 {
					result.lobby.Close()
					ui.LobbyError = result.err.Error()
					ui.DiscoveryRefresh = true
					break
				}
				lobby, lobbyEndpoint = result.lobby, result.endpoint
				ui.Selected = ""
				ui.LobbyError = result.err.Error()
				rejoin, rejoinAddress = 0, ""
				selected = ""
				refreshAt = now
			case result.client != nil:
				client = result.client
				clientEndpoint = result.lobby.Address()
				epoch = 0
				soloStartSent, enteredGameplay = false, false
				ui.TrainingOpen = false
				inputSequence, actionSequence = 0, 0
				notices = notices[:0]
			case result.kind == "":
				lobby, lobbyEndpoint = result.lobby, result.endpoint
				refreshAt = now
			default:
				lobby, lobbyEndpoint = result.lobby, result.endpoint
				ui.Server = result.reply.Settings
				ui.Party = result.reply.Lobby
				if result.kind == protocol.MessageLeave {
					ui.LeftParty()
				}
				refreshAt = now.Add(time.Second)
				if result.kind != protocol.MessageList {
					rejoin, rejoinAddress = 0, ""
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
					if record, ok := gameConfig.RunRecordFromSnapshot(client.Run, snapshot); ok && !now.Before(retryHistoryAt) {
						if err := ui.History.Save(progressPath, record); err != nil {
							fmt.Fprintln(os.Stderr, "Statistics:", err)
							retryHistoryAt = now.Add(10 * time.Second)
						}
					}
					if c, ok := gameConfig.CompletionFromSnapshot(client.Run, snapshot); ok {
						recordCompletion(c)
					}
					renderer.AddSnapshot(snapshot)
				case event := <-client.Events():
					if c, ok := gameConfig.CompletionFromEvent(client.Run, event); ok {
						recordCompletion(c)
					}
					if event.Kind == protocol.EventRejected && event.PlayerID == client.PlayerID() {
						fountainRequested = time.Time{}
						switch event.Text {
						case "invalid relic upgrade", "invalid relic swap", "invalid relic dismantle":
							ui.RejectRelic()
						case "expired chest offer", "invalid relic slot", "duplicate needs no slot":
							renderer.RefreshChest()
						case "you are stunned", "you are afraid", "dead players cannot act":
							ui.RejectRelic()
							renderer.RejectChest()
						}
					}
					notices = append(notices, notice{text: event.Text, expires: now.Add(7 * time.Second)})
				case <-client.Errors():
					rejoin = ui.Party.ID
					rejoinAddress = clientEndpoint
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
			renderer.FrontAudio()
			ui.Front(loading)
			if ui.AtHome() && rejoin != 0 {
				rejoin = 0
				rejoinAddress = ""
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
		if snapshot.WaitingHost != 0 && snapshot.LobbyLimit == 1 {
			if shouldAutoStartSolo(snapshot, localID, soloStartSent) {
				actionSequence++
				soloStartSent = client.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: actionSequence, Epoch: snapshot.Training.Epoch}) == nil
			}
			ui.Front(gameRender.Text("Starting the dungeon"))
			continue
		}
		if !enteredGameplay {
			// A stale front-end render texture must never fade back on
			// top of a freshly entered world (notably Training).
			ui.EnterGameplay()
			attackGuard.captured = true
			enteredGameplay = true
		}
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
		esc := focused && !ui.BindingCaptureActive() && gameRender.PausePressed()
		choiceEsc := focused && !ui.BindingCaptureActive() && gameRender.ChoicePausePressed()
		if training && !menu && dealToken == 0 && !renderer.AwaitingChest() && (!choosing || ui.TrainingOpen) {
			if focused && gameRender.BindPressed(gameConfig.BindTraining, false) || ui.TrainingOpen && esc {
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
		mapInput := renderer.MapInput(mapBlocked || renderer.InTransit())
		if practiceUI {
			dealToken = 0
			renderer.CloseAltar()
			renderer.CloseChest()
			choiceOpen = false
		} else if choiceOpen && choiceEsc && !renderer.AwaitingChest() {
			renderer.CloseAltar()
			renderer.CloseChest()
			choiceOpen = false
			practiceUI = true
		} else if !mapInput && dealToken != 0 && choiceEsc {
			dealToken = 0
			practiceUI = true
		} else if !choiceOpen && !mapInput {
			keyI := focused && !ui.BindingCaptureActive() && gameRender.BindPressed(gameConfig.BindInventory, false)
			switch {
			case menu && esc:
				ui.Back()
			case menu && keyI:
				ui.InventoryKey()
			case !choosing && esc || choosing && choiceEsc:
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
		mouseBlocked := !focused || menu || practiceUI || choiceOpen || mapInput || choosing || dealToken != 0 || local.Dead || snapshot.Defeat || snapshot.Victory || gameRender.UIBlocksAttack() || renderer.OverHotbar() || gameRender.OverConditions(local, snapshot)
		mouseAllowed := mouseGuard.allow(mouseBlocked, gameRender.AnyBindMouseDown())
		inventoryMovement := menu && ui.InventoryMovementAllowed()
		movementOnly := inventoryMovement || mapInput
		worldBlocked := !focused || (menu && !inventoryMovement) || practiceUI || choiceOpen || choosing || dealToken != 0 || !fountainRequested.IsZero() || local.Dead || snapshot.WaitingHost != 0 || snapshot.Defeat || snapshot.Victory
		keys := gameplay.Sample(worldBlocked || renderer.PortalBusy(), movementOnly, mouseAllowed)
		move := renderer.Movement(keys)
		aimDirection := protocol.Vec2{Y: 1}
		if keys.Blocked || keys.MovementOnly {
			aimDirection = local.Aim
			aim = local.Position.Add(local.Aim)
		} else {
			aimDirection = aim.Sub(local.Position).Normalize()
			if aimDirection == (protocol.Vec2{}) {
				aimDirection = local.Aim
			}
		}
		if inputClock.due(now, keys.Blocked) {
			inputSequence++
			_ = client.SendInput(protocol.Input{Epoch: epoch, Sequence: inputSequence, Move: move, Aim: aimDirection})
		}
		sendAction := func(action protocol.Action) {
			actionSequence++
			action.Epoch = epoch
			action.Sequence = actionSequence
			if err := client.SendAction(action); err != nil {
				if action.Kind == protocol.ActionEquip || action.Kind == protocol.ActionImproveRelic || action.Kind == protocol.ActionDismantleRelic {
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
		if dest := renderer.PortalInput(snapshot, local, focused && !mapBlocked); dest != 0 {
			send(protocol.ActionPortal, "", dest)
		}
		if interaction != protocol.ActionFountain || now.Sub(fountainRequested) > 2*time.Second {
			fountainRequested = time.Time{}
		}
		controls := focused && !renderer.PortalBusy() && fountainRequested.IsZero() && !practiceUI && !choiceOpen && !mapInput && !menu && snapshot.WaitingHost == 0 && !snapshot.Defeat && !snapshot.Victory && !local.Dead
		attackAllowed := attackGuard.update(!controls || choosing || dealToken != 0 || keys.MovementOnly)
		// These two overlays do not pause locomotion. Use the same server
		// dash action and condition checks as normal gameplay, without
		// dispatching attacks, ability casts or world interactions.
		if keys.MovementOnly && !renderer.PortalBusy() && keys.Pressed(gameConfig.BindDash) && !local.Conditions.Active(protocol.Fear, snapshot.Tick) && !local.Conditions.Active(protocol.Stun, snapshot.Tick) {
			send(protocol.ActionDash, "", 0)
		}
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
			} else if keys.Pressed(gameConfig.BindInteract) && interaction != "" {
				attackGuard.captured = true
				switch interaction {
				case protocol.ActionPortal:
					renderer.OpenPortalMap(local.Portal)
					mapInput = true
				case protocol.ActionOpenCrypt:
					send(protocol.ActionOpenCrypt, "", 0)
				case protocol.ActionAwaken:
					renderer.OpenAltar(local)
					altarOpen, choiceOpen = true, true
				case protocol.ActionInspect:
					send(protocol.ActionInspect, "", 0)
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
				if attackAllowed && !gameRender.UIBlocksAttack() && keys.Pressed(gameConfig.BindAttack) {
					send(protocol.ActionAttack, "", 0)
				}
				if !keys.MovementOnly && keys.Pressed(gameConfig.BindDash) {
					send(protocol.ActionDash, "", 0)
				}
				if !local.Conditions.Active(protocol.Silence, snapshot.Tick) {
					if keys.Pressed(gameConfig.BindSkillQ) {
						send(protocol.ActionAbility, protocol.SlotQ, 0)
					}
					if keys.Pressed(gameConfig.BindSkillE) {
						send(protocol.ActionAbility, protocol.SlotE, 0)
					}
					if keys.Pressed(gameConfig.BindSkillR) {
						send(protocol.ActionAbility, protocol.SlotR, 0)
					}
				}

			}
		}
		var overlay func()
		if ui.TrainingOpen {
			renderer.UpdateTrainingCamera(snapshot, localID, rl.GetFrameTime())
			overlay = func() { ui.TrainingPanel(snapshot, local, sendAction) }
		} else if menu {
			if inventoryMovement {
				renderer.UpdateCamera(snapshot, localID, rl.GetFrameTime())
			}
			overlay = func() { ui.Overlay(local, sendAction) }
		} else if mapInput {
			renderer.UpdateTrainingCamera(snapshot, localID, rl.GetFrameTime())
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
		drawStatus := status
		if snapshot.Victory && completionStatus != "" {
			drawStatus = completionStatus
		}
		renderer.Draw(snapshot, localID, aim, texts, overlay, drawStatus)
	}
}
