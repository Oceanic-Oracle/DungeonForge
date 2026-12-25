package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"dungeonforge/internal/network"
	p "dungeonforge/internal/protocol"
)

// Opt-in smoke test of the actual desktop executable, not merely the
// server constructor. The offscreen Linux test mirrors the packaged
// GUI startup, opens a real independent QUIC peer and uses game APIs.
func TestStandaloneExecutable47a(t *testing.T) {
	exe := os.Getenv("DUNGEONFORGE_EXEC_SMOKE")
	if exe == "" || runtime.GOOS != "linux" {
		t.Skip("requires separately built offscreen desktop executable")
	}
	// The production app prefers 7777 and falls back on a free port.
	// Keep this smoke test deterministic without touching another server.
	reservation, err := net.ListenPacket("udp4", "0.0.0.0:7777")
	if err != nil {
		t.Skipf("preferred port in use: %v", err)
	}
	reservation.Close()
	assets, err := filepath.Abs("../../assets/stylized")
	if err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(t.TempDir(), "standalone.log")
	out, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	cmd := exec.Command(exe, "-config", filepath.Join(t.TempDir(), "client.json"), "-assets", assets, "-mute", "-no-shadows", "-name", "Embedded owner")
	cmd.Env = append(os.Environ(), "GODEBUG=cgocheck=0", "SDL_VIDEODRIVER=offscreen", "SDL_AUDIODRIVER=dummy", "EGL_PLATFORM=surfaceless")
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { finished <- cmd.Wait() }()
	stopped := false
	defer func() {
		if !stopped {
			_ = cmd.Process.Kill()
			<-finished
		}
		if t.Failed() {
			if data, err := os.ReadFile(logPath); err == nil {
				if len(data) > 16000 {
					data = data[len(data)-16000:]
				}
				t.Logf("desktop output:\n%s", data)
			}
		}
	}()
	const addr = "127.0.0.1:7777"
	var host *network.Lobby
	for until := time.Now().Add(10 * time.Second); time.Now().Before(until); {
		select {
		case err := <-finished:
			stopped = true
			t.Fatalf("desktop exited before local server was available: %v", err)
		default:
		}
		ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
		host, err = network.Dial(ctx, addr)
		cancel()
		if err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if host == nil || err != nil {
		t.Fatalf("desktop did not start a local game server: %v", err)
	}
	defer host.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	reply, err := host.Request(ctx, p.MessageCreate, "Smoke host", p.LobbyInfo{Limit: 2, HasSeed: true, Seed: 15}, "")
	if err != nil || reply.Lobby.ID == 0 || reply.Lobby.Limit != 2 || reply.Settings.Mode != "maze" {
		t.Fatalf("local embedded server create failed: %v, %+v", err, reply.Lobby)
	}
	peer, err := network.Dial(ctx, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	list, err := peer.Request(ctx, p.MessageList, "Smoke peer", p.LobbyInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, lobby := range list.Lobbies {
		if lobby.ID == reply.Lobby.ID && lobby.Host == "Smoke host" && lobby.Limit == 2 && lobby.Count == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("second peer did not see actual lobby: %+v", list.Lobbies)
	}
	join, err := peer.Request(ctx, p.MessageEnter, "Smoke peer", p.LobbyInfo{ID: reply.Lobby.ID}, "")
	if err != nil || join.Lobby.Count != 2 {
		t.Fatalf("second peer join failed: %v %+v", err, join.Lobby)
	}
	// Optional proc listing when the host exposes CONFIG_CHECKPOINT_RESTORE.
	// Independently assert that terminating the desktop releases its actual
	// listening port: no background server owns the game endpoint.
	tasks, err := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", cmd.Process.Pid))
	if err == nil && len(tasks) > 0 {
		for _, path := range tasks {
			children, err := os.ReadFile(path)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil || strings.TrimSpace(string(children)) != "" {
				t.Fatalf("expected no background server subprocess, children %q: %v", children, err)
			}
		}
	} else {
		t.Log("proc child listing unavailable on this host")
	}
	peer.Close()
	host.Close()
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-finished
	stopped = true
	reservation, err = net.ListenPacket("udp4", "0.0.0.0:7777")
	if err != nil {
		t.Fatalf("desktop termination left its game port occupied: %v", err)
	}
	reservation.Close()
	t.Log("real desktop embedded QUIC create/list/second peer join; desktop termination releases game port")
}
