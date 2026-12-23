package network

import (
	p "dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestTrainingSeedPolicy(t *testing.T) {
	const code = p.TrainingSeed
	for _, tc := range []struct {
		mode              string
		server, requested int64
		want              string
	}{
		{"maze", 0, code - 1, "maze"},
		{"maze", 0, code + 1, "maze"},
		{"maze", 15, code, "maze"},
		{"maze", code, 15, "training"},
		{"generated", 0, code, "generated"},
		{"standard", code, code, "standard"},
		{"graph", code, code, "graph"},
	} {
		s := NewServer("", tc.server)
		switch tc.mode {
		case "maze":
			s.UseMaze(tc.server == 0)
		case "generated":
			s.UseGenerated(true)
		case "graph":
			s.UseGraph()
		}
		room, err := s.prepareLobby(p.LobbyInfo{Limit: 3, Training: true, HasSeed: true, Seed: tc.requested})
		if err != nil {
			t.Fatal(tc, err)
		}
		wantSeed := tc.server
		if wantSeed == 0 {
			wantSeed = tc.requested
		}
		if room.meta.Mode != tc.want || room.meta.Seed != wantSeed {
			t.Fatal(tc, room.meta)
		}
		if s.autoSeed {
			s.nextSeed.Store(code - 1)
			auto, err := s.prepareLobby(p.LobbyInfo{Training: true, Seed: code, Limit: 1})
			if err != nil || auto.meta.Seed != code+1 || auto.meta.Mode != tc.mode {
				t.Fatal(tc, err)
			}
		}
	}
}

func TestTrainingQUIC(t *testing.T) {
	s, ctx, _, pause := mazeClockWithSeedPolicy(t, true)
	dial := func() *Lobby {
		l, err := Dial(ctx, s.Addr())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(l.Close)
		return l
	}
	l := dial()
	for _, info := range []p.LobbyInfo{{Limit: 4}, {Limit: 1, HasSeed: true}} {
		if _, err := l.Request(ctx, p.MessageCreate, "solo", info, ""); err == nil {
			t.Fatal("invalid lobby")
		}
	}
	res, err := l.Request(ctx, p.MessageCreate, "solo", p.LobbyInfo{Limit: 3, HasSeed: true, Seed: p.TrainingSeed}, "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Lobby.Seed != p.TrainingSeed || res.Lobby.Limit != 1 || !res.Lobby.Training {
		t.Fatal(res.Lobby)
	}
	normal := dial()
	public, err := normal.Request(ctx, p.MessageCreate, "normal", p.LobbyInfo{Training: true, Limit: 3, HasSeed: true, Seed: p.TrainingSeed + 1}, "")
	if err != nil || public.Lobby.Training || public.Lobby.Limit != 3 {
		t.Fatal(public.Lobby, err)
	}
	ordinary, err := normal.Join(ctx, "normal", p.Ranger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ordinary.Close)
	if ordinary.Run.Mode != "maze" || ordinary.Run.Seed != p.TrainingSeed+1 {
		t.Fatal(ordinary.Run)
	}
	pause(ordinary, func(room *party) {
		if err := room.world.ApplyAction(ordinary.PlayerID(), p.Action{Kind: p.ActionTraining, Sequence: 1, Command: "reset"}); err == nil {
			t.Fatal("ordinary reset accepted")
		}
	})
	checkList := func(name string, visible bool) {
		t.Helper()
		list, err := dial().Request(ctx, p.MessageList, name, p.LobbyInfo{}, "")
		if err != nil {
			t.Fatal(err)
		}
		var normal, solo bool
		for _, room := range list.Lobbies {
			normal = normal || room.ID == public.Lobby.ID
			solo = solo || room.ID == res.Lobby.ID
		}
		if !normal || solo != visible {
			t.Fatal(name, list.Lobbies)
		}
	}
	checkList("other", false)
	c, err := l.Join(ctx, "solo", p.Cleric)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if c.Run.Mode != "training" {
		t.Fatal(c.Run)
	}
	checkList("other", false)
	target := p.LobbyInfo{ID: res.Lobby.ID}
	if _, err = dial().Request(ctx, p.MessageEnter, "other", target, ""); err == nil {
		t.Fatal("second player")
	}
	if err = c.SendAction(p.Action{Sequence: 1, Kind: p.ActionStart}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, c, func(s p.Snapshot) bool { return s.WaitingHost == 0 && s.Training.Epoch == 1 })
	a := p.Action{Sequence: 2, Epoch: 1, Kind: p.ActionTraining, Command: "class", Class: p.Guardian}
	if err = c.SendAction(a); err != nil {
		t.Fatal(err)
	}
	if err = ordinary.SendAction(a); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, c, func(s p.Snapshot) bool { return s.Training.Epoch == 2 && s.Players[0].Class == p.Guardian })
	pause(ordinary, func(room *party) {
		if room.world.Players[ordinary.PlayerID()].Class != p.Ranger || room.snapshot().Training.Epoch != 0 {
			t.Fatal("isolation")
		}
	})
	if err := c.SendAction(p.Action{Sequence: 3, Epoch: 2, Kind: p.ActionTraining, Command: "conditions"}); err != nil {
		t.Fatal(err)
	}
	fear := waitSnapshot(t, c, func(s p.Snapshot) bool { return s.Players[0].Conditions.Active(p.Fear, s.Tick) })
	timers := fear.Players[0].Conditions
	if timers[p.Fear].End-timers[p.Fear].Start != 60 || timers[p.Infection].End-timers[p.Infection].Start != 1350 || !timers.Active(p.Weakness, fear.Tick) || !timers.Active(p.Silence, fear.Tick) {
		t.Fatal(timers)
	}
	c.Close()
	checkList("other", false)
	checkList("solo", true)
	if _, err = dial().Request(ctx, p.MessageEnter, "other", target, ""); err == nil {
		t.Fatal("stranger resumed")
	}
	l = dial()
	for i := 0; i < 60; i++ {
		_, err = l.Request(ctx, p.MessageEnter, "solo", target, "")
		if err == nil {
			break
		}
		time.Sleep(time.Second / 30)
	}
	if err != nil {
		t.Fatal(err)
	}
	back, err := l.Join(ctx, "solo", p.Cleric)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(back.Close)
	if back.Run.RunID != c.Run.RunID {
		t.Fatal("run changed")
	}
	restored := waitSnapshot(t, back, func(s p.Snapshot) bool { return s.Training.Epoch == 2 && s.Players[0].Class == p.Guardian })
	if got := restored.Players[0].Conditions; got == nil || got[p.Infection] != timers[p.Infection] || got[p.Weakness] != timers[p.Weakness] {
		t.Fatal("conditions changed on reconnect", got, timers)
	}
}
