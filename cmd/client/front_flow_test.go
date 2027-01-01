package main

import (
	"context"
	"dungeonforge/internal/network"
	p "dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestFront47aEndpointsAndSoloStart(t *testing.T) {
	local, remote := "127.0.0.1:41000", "26.4.3.2:7777"
	room := p.LobbyInfo{ID: 1, Endpoint: remote}
	if got := frontEndpoint(local, "", 0, p.MessageEnter, room, p.LobbyInfo{}); got != remote {
		t.Fatal(got)
	}
	if got := frontEndpoint(local, "", 0, p.MessageCreate, room, p.LobbyInfo{}); got != local {
		t.Fatal(got)
	}
	if got := frontEndpoint(local, "", 0, p.MessageHello, p.LobbyInfo{}, room); got != remote {
		t.Fatal(got)
	}
	if got := frontEndpoint(local, remote, room.ID, "", p.LobbyInfo{}, p.LobbyInfo{}); got != remote {
		t.Fatal(got)
	}
	for _, tc := range []struct {
		host       p.EntityID
		limit      int
		sent, want bool
	}{
		{1, 1, false, true},
		{1, 1, true, false},
		{2, 1, false, false},
		{1, 2, false, false},
		{1, 3, false, false},
		{0, 1, false, false},
	} {
		s := p.Snapshot{WaitingHost: tc.host, LobbyLimit: tc.limit}
		if got := shouldAutoStartSolo(s, 1, tc.sent); got != tc.want {
			t.Fatalf("%+v => %v", tc, got)
		}
	}
}

func Test47aAutoStartQUIC(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	host, err := startLocalHostOn(ctx, "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	for _, tc := range []struct {
		name     string
		limit    int
		training bool
	}{
		{"solo", 1, false}, {"training", 1, true}, {"coop", 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lobby, err := network.Dial(ctx, host.Address)
			if err != nil {
				t.Fatal(err)
			}
			defer lobby.Close()
			seed := int64(15)
			if tc.training {
				seed = p.TrainingSeed
			}
			_, err = lobby.Request(ctx, p.MessageCreate, tc.name, p.LobbyInfo{Limit: tc.limit, HasSeed: true, Seed: seed, Training: tc.training}, "")
			if err != nil {
				t.Fatal(err)
			}
			client, err := lobby.Join(ctx, tc.name, p.Guardian)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			var sent bool
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case s := <-client.Snapshots():
				if shouldAutoStartSolo(s, client.PlayerID(), sent) {
					if err = client.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1, Epoch: s.Training.Epoch}); err != nil {
						t.Fatal(err)
					}
					sent = true
				}
				if sent != (tc.limit == 1) || s.WaitingHost != client.PlayerID() {
					t.Fatal("bad waiting/start", s.WaitingHost, s.LobbyLimit, sent)
				}
			}
			if !sent {
				select {
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				case s := <-client.Snapshots():
					if s.WaitingHost != client.PlayerID() || shouldAutoStartSolo(s, client.PlayerID(), false) {
						t.Fatal("coop began without host")
					}
				}
				if err = client.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
					t.Fatal(err)
				}
			}
			for {
				select {
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				case s := <-client.Snapshots():
					if s.WaitingHost == 0 {
						if (s.Training.Epoch != 0) != tc.training {
							t.Fatal("wrong world type")
						}
						return
					}
				}
			}
		})
	}
}

func TestOccupiedRejoinRetryIsBounded(t *testing.T) {
	now := time.Unix(100, 0)
	until := now.Add(rejoinSlotRetryWindow)
	for _, tc := range []struct {
		now, until time.Time
		occupied   bool
		want       bool
	}{
		{now, until, true, true},
		{now, until, false, false},
		{now, time.Time{}, true, false},
		{until.Add(-rejoinSlotRetryCadence - time.Second), until, true, true},
		{until.Add(-rejoinSlotRetryCadence), until, true, false},
		{until, until, true, false},
		{until.Add(time.Second), until, true, false},
	} {
		if got := shouldRetryOccupiedRejoin(tc.now, tc.until, tc.occupied); got != tc.want {
			t.Fatalf("retry decision %+v: %v", tc, got)
		}
	}
}
