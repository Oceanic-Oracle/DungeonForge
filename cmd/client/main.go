package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	gameConfig "dungeonforge/internal/config"
	"dungeonforge/internal/network"
	"dungeonforge/internal/protocol"
	gameRender "dungeonforge/internal/render"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type connectResult struct {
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
	rendererFlag := flag.String("renderer", "voxel", "renderer: voxel or 3d")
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
	settings = gameConfig.ClientSettings{Renderer: *rendererFlag, Debug: *debugFlag, Assets: *assetRoot}
	var selected protocol.ClassID
	if *classFlag != "" {
		class, err := protocol.ParseClass(*classFlag)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		selected = class
	}
	rl.SetConfigFlags(rl.FlagWindowResizable | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "DungeonForge - cooperative dungeon")
	rl.SetExitKey(0)
	rl.SetTargetFPS(60)
	renderer := gameRender.New(gameRender.Options{Renderer: *rendererFlag, Debug: *debugFlag, AssetRoot: *assetRoot})
	defer func() { renderer.Close(); rl.CloseWindow() }()
	var client *network.Client
	defer func() {
		if client != nil {
			client.Close()
		}
	}()
	var results chan connectResult
	connecting := false
	reconnectAt := time.Now()
	status := "Choose a class to connect."
	menu := false
	var inputSequence, actionSequence uint32
	lastInput := time.Now()
	notices := make([]notice, 0, 8)
	startConnect := func() {
		if connecting || selected == "" {
			return
		}
		connecting = true
		status = "Connecting to " + *address + " ..."
		results = make(chan connectResult, 1)
		channel := results
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			connection, err := network.Connect(ctx, *address, *name, selected)
			channel <- connectResult{client: connection, err: err}
		}()
	}
	if selected != "" {
		startConnect()
	}
	for !rl.WindowShouldClose() {
		now := time.Now()
		if selected == "" {
			switch {
			case rl.IsKeyPressed(rl.KeyOne):
				selected = protocol.Guardian
			case rl.IsKeyPressed(rl.KeyTwo):
				selected = protocol.Ranger
			case rl.IsKeyPressed(rl.KeyThree):
				selected = protocol.Cleric
			}
			if selected != "" {
				startConnect()
			}
		}
		if results != nil {
			select {
			case result := <-results:
				connecting = false
				results = nil
				if result.err != nil {
					status = "Connection failed: " + result.err.Error() + ". Retrying..."
					reconnectAt = now.Add(3 * time.Second)
				} else {
					client = result.client
					status = "Connected"
					inputSequence = 0
					actionSequence = 0
				}
			default:
			}
		}
		if client != nil {
			drain := true
			for drain {
				select {
				case snapshot := <-client.Snapshots():
					renderer.AddSnapshot(snapshot)
				case event := <-client.Events():
					notices = append(notices, notice{text: event.Text, expires: now.Add(7 * time.Second)})
					if event.Kind == protocol.EventRejected {
						status = event.Text
					}
				case err := <-client.Errors():
					status = "Disconnected: " + err.Error() + ". Reconnecting..."
					client.Close()
					client = nil
					reconnectAt = now.Add(2 * time.Second)
					drain = false
				default:
					drain = false
				}
			}
		}
		if client == nil && !connecting && selected != "" && now.After(reconnectAt) {
			startConnect()
		}
		active := notices[:0]
		for _, n := range notices {
			if n.expires.After(now) {
				active = append(active, n)
			}
		}
		notices = active
		if !renderer.Ready() {
			renderer.DrawClassSelection(status)
			continue
		}
		snapshot := renderer.Current(0)
		localID := protocol.EntityID(0)
		if client != nil {
			localID = client.PlayerID()
			snapshot = renderer.Current(localID)
		}
		local, hasLocal := gameRender.LocalPlayer(snapshot, localID)
		if rl.IsKeyPressed(rl.KeyEscape) {
			menu = !menu
		}
		if menu && rl.IsKeyPressed(rl.KeyR) {
			settings.Renderer = string(renderer.ToggleMode(*assetRoot))
			*rendererFlag = settings.Renderer
			if err := gameConfig.SaveClientSettings(*configPath, settings); err != nil {
				status = "Renderer switched, but settings were not saved: " + err.Error()
			} else {
				status = "Renderer: " + settings.Renderer + " (saved to " + *configPath + ")"
			}
		}
		if menu && rl.IsKeyPressed(rl.KeyX) {
			break
		}
		aim := renderer.MouseGround()
		move := protocol.Vec2{}
		if !menu {
			move = renderer.Movement()
		}
		aimDirection := protocol.Vec2{Y: 1}
		if hasLocal {
			aimDirection = aim.Sub(local.Position).Normalize()
			if aimDirection == (protocol.Vec2{}) {
				aimDirection = local.Aim
			}
		}
		if client != nil && now.Sub(lastInput) >= time.Second/30 {
			inputSequence++
			_ = client.SendInput(protocol.Input{Sequence: inputSequence, Move: move, Aim: aimDirection})
			lastInput = now
		}
		send := func(kind protocol.ActionKind, slot protocol.AbilitySlot, choice int) {
			if client == nil {
				return
			}
			actionSequence++
			if err := client.SendAction(protocol.Action{Sequence: actionSequence, Kind: kind, Slot: slot, Choice: choice}); err != nil {
				status = err.Error()
			}
		}
		if client != nil && !menu && hasLocal {
			if local.PendingUpgrade {
				if rl.IsKeyPressed(rl.KeyOne) {
					send(protocol.ActionUpgrade, "", 1)
				}
				if rl.IsKeyPressed(rl.KeyTwo) {
					send(protocol.ActionUpgrade, "", 2)
				}
				if rl.IsKeyPressed(rl.KeyThree) {
					send(protocol.ActionUpgrade, "", 3)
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
		renderer.UpdateCamera(snapshot, localID, rl.GetFrameTime())
		texts := make([]string, len(notices))
		for i, n := range notices {
			texts[i] = n.text
		}
		renderer.Draw(snapshot, localID, aim, texts, menu, status)
	}
}
