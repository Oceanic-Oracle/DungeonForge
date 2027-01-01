package network

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

const journalPlayer = "JournalProbe"

// A narrow test-only fixture skips walking to the first suitable spring. It
// resolves the actual opening draft, activates a genuine discovered fountain,
// and leaves its actual deterministic offer unclaimed for the wire action.
// This neither grants an upgrade nor changes any pool/weight/eligibility rule.
func journalFountain(t *testing.T, w *simulation.World, index int) {
	t.Helper()
	if err := w.AddPlayer(1, journalPlayer, p.Ranger); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	offer := h.Offer
	if offer.Fountain != p.StartingLoadout || offer.Token == 0 {
		t.Fatal("missing opening draft", offer)
	}
	if err := w.ChooseUpgrade(1, p.Action{Choice: 1, Slot: p.SlotQ, OfferToken: offer.Token}); err != nil {
		t.Fatal(err)
	}
	w.Dungeon.SetStartLocked(false)
	f := w.Dungeon.Fountains[index]
	for _, off := range []p.Vec2{{Y: 2}, {X: 2}, {Y: -2}, {X: -2}, {X: 1.5, Y: 1.5}} {
		pos := f.Position.Add(off)
		if w.Dungeon.CanOccupy(pos, config.PlayerRadius) && w.Dungeon.FindRoom(pos) == w.Dungeon.FindRoom(f.Position) {
			h.Position, h.RoomID = pos, w.Dungeon.FindRoom(pos)
			w.Step(config.FixedDelta)
			if w.Dungeon.Fountains[index].Active {
				return
			}
		}
	}
	t.Fatal("fixture did not discover fountain", f.ID)
}

func setupJournalServer(t *testing.T) (*Server, *party, int, p.Upgrade) {
	t.Helper()
	s := NewServer("127.0.0.1:0", 15)
	s.UseMaze(false)
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	room, err := s.prepareParty()
	if err != nil {
		t.Fatal(err)
	}
	for i := range room.world.Dungeon.Fountains {
		probe, err := s.prepareParty()
		if err != nil {
			t.Fatal(err)
		}
		journalFountain(t, probe.world, i)
		if err = probe.world.ActivateFountain(1); err != nil {
			t.Fatal(err)
		}
		for j, r := range probe.world.Players[1].Offer.Choices {
			u := r.Upgrade
			if u.Ability == "" || (u.Rarity != "Epic" && u.Rarity != "Legendary") {
				continue
			}
			journalFountain(t, room.world, i)
			room.world.RemovePlayer(1)
			room.id, room.started, room.limit, room.emptySince = 1, true, 1, time.Now()
			room.roster[journalPlayer] = p.Ranger
			s.nextLobby = 1
			s.rooms[1] = room
			return s, room, j + 1, u
		}
	}
	t.Fatal("seed has no high-rarity spring modifier")
	return nil, nil, 0, p.Upgrade{}
}

func TestUpgradeJournalQUIC(t *testing.T) {
	server, room, choice, expected := setupJournalServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	go func() { _ = server.Serve(ctx) }()
	connect := func() *Client {
		for {
			l, err := Dial(ctx, server.Addr())
			if err != nil {
				t.Fatal(err)
			}
			if _, err = l.Request(ctx, p.MessageEnter, journalPlayer, p.LobbyInfo{ID: room.id}, ""); err != nil {
				l.Close()
				if err.Error() == "Lobby full" {
					time.Sleep(50 * time.Millisecond)
					continue
				}
				t.Fatal(err)
			}
			c, err := l.Join(ctx, journalPlayer, p.Ranger)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(c.Close)
			return c
		}
	}
	c := connect()
	if c.Run.Mode != "maze" || c.Run.RunID != room.meta.RunID {
		t.Fatal(c.Run)
	}
	if err := c.SendAction(p.Action{Kind: p.ActionFountain, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	var offer p.Offer
	s := waitSnapshot(t, c, func(s p.Snapshot) bool {
		for _, h := range s.Players {
			if h.ID == c.PlayerID() && h.Offer.Token != 0 {
				offer = h.Offer
				return true
			}
		}
		return false
	})
	if offer.Choices[choice-1].Upgrade != expected || len(config.JournalEntriesFromSnapshot(c.Run, s)) != 0 {
		t.Fatal("unconfirmed offer recorded or unexpected card", offer)
	}
	if err := c.SendAction(p.Action{Kind: p.ActionUpgrade, Sequence: 2, OfferToken: offer.Token, Choice: choice}); err != nil {
		t.Fatal(err)
	}
	confirmed := func(s p.Snapshot) bool {
		for _, h := range s.Players {
			if h.ID == c.PlayerID() && h.Upgrades[expected] && h.Offer.Token == 0 {
				return true
			}
		}
		return false
	}
	s = waitSnapshot(t, c, confirmed)
	entries := config.JournalEntriesFromSnapshot(c.Run, s)
	if len(entries) != 1 || entries[0].Key.Ability != expected.Ability || entries[0].Key.Rarity != expected.Rarity || s.Victory || s.Defeat {
		t.Fatal("wrong live journal entry", entries)
	}
	dir := t.TempDir()
	j := config.UpgradeJournal{}
	if err := j.Save(dir, entries[0]); err != nil {
		t.Fatal(err)
	}
	old := c.PlayerID()
	c.Close()
	c = connect()
	if c.Run.RunID != room.meta.RunID || c.PlayerID() == old {
		t.Fatal("did not reconnect", c.Run, old)
	}
	s = waitSnapshot(t, c, confirmed)
	entries = config.JournalEntriesFromSnapshot(c.Run, s)
	if len(entries) != 1 {
		t.Fatal(entries)
	}
	if err := j.Save(dir, entries[0]); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.LoadUpgradeJournal(dir)
	if err != nil || len(loaded) != 1 {
		t.Fatal(loaded, err)
	}
	t.Logf("accepted actual %s %s over QUIC in unfinished maze; rejoin did not duplicate", expected.Ability, expected.Rarity)
}

// Manual opt-in desktop smoke fixture. It advertises a real pre-start co-op
// lobby, not a private already-started rejoin. The independent host starts
// it once the desktop's Ranger joins, both pick the real opening skill, and
// a test-only relocation takes them to the genuine deterministic spring.
func TestUpgradeJournalDesktopFixture(t *testing.T) {
	path := os.Getenv("DUNGEONFORGE_JOURNAL_FIXTURE")
	if path == "" {
		t.Skip("manual desktop journal fixture")
	}
	server := NewServer("127.0.0.1:0", 15)
	server.UseMaze(false)
	if err := server.Listen(); err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	var index, choice int
	var expected p.Upgrade
	var expectedSkill p.SkillID
	var observedRarity string
	wantSkill := os.Getenv("DUNGEONFORGE_JOURNAL_FIXTURE_KIND") == "skill"
	probe, err := server.prepareParty()
	if err != nil {
		t.Fatal(err)
	}
search:
	for i := range probe.world.Dungeon.Fountains {
		trial, err := server.prepareParty()
		if err != nil {
			t.Fatal(err)
		}
		journalFountain(t, trial.world, i)
		if err = trial.world.ActivateFountain(1); err != nil {
			t.Fatal(err)
		}
		for k, r := range trial.world.Players[1].Offer.Choices {
			if wantSkill {
				a, ok := config.Classes[p.Ranger].Abilities[r.Skill]
				if ok && (a.Rarity == "Epic" || a.Rarity == "Legendary") {
					index, choice, expectedSkill, observedRarity = i, k+1, r.Skill, a.Rarity
					break search
				}
				continue
			}
			if r.Upgrade.Ability != "" && (r.Upgrade.Rarity == "Epic" || r.Upgrade.Rarity == "Legendary") {
				index, choice, expected = i, k+1, r.Upgrade
				break search
			}
		}
	}
	if choice == 0 {
		t.Fatal("no matching high-rarity spring reward")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	go server.acceptLoop(ctx)
	mutate := make(chan func())
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second / p.TickRate)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case fn := <-mutate:
				fn()
			case <-ticker.C:
				server.processCommands(ctx)
				for _, room := range server.rooms {
					room.world.Step(config.FixedDelta)
					server.broadcastEvents(room)
					if room.world.Tick%p.SnapshotEvery == 0 {
						server.broadcastSnapshot(room)
					}
				}
			}
		}
	}()
	defer func() { cancel(); <-done }()
	l, err := Dial(ctx, server.Addr())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = l.Request(ctx, p.MessageCreate, "JournalHost", p.LobbyInfo{Limit: 2}, ""); err != nil {
		t.Fatal(err)
	}
	host, err := l.Join(ctx, "JournalHost", p.Guardian)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	data, err := json.Marshal(struct {
		Address, Name  string
		Choice         int
		Upgrade        p.Upgrade
		Skill          p.SkillID
		ObservedRarity string
		RunID          uint64
	}{server.Addr(), journalPlayer, choice, expected, expectedSkill, observedRarity, host.Run.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	wait := func(pred func(p.Snapshot) bool) p.Snapshot {
		for {
			select {
			case snap := <-host.Snapshots():
				if pred(snap) {
					return snap
				}
			case err := <-host.Errors():
				t.Fatal(err)
			case <-ctx.Done():
				t.Fatal("desktop fixture timed out")
			}
		}
	}
	wait(func(s p.Snapshot) bool {
		for _, h := range s.Players {
			if h.Class == p.Ranger && h.Name == journalPlayer {
				return true
			}
		}
		return false
	})
	if err = host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	started := wait(func(s p.Snapshot) bool { return s.WaitingHost == 0 })
	for _, h := range started.Players {
		if h.ID == host.PlayerID() {
			if err = host.SendAction(p.Action{Kind: p.ActionUpgrade, Sequence: 2, Choice: 1, Slot: p.SlotQ, OfferToken: h.Offer.Token}); err != nil {
				t.Fatal(err)
			}
		}
	}
	wait(func(s p.Snapshot) bool {
		if len(s.Players) != 2 {
			return false
		}
		for _, h := range s.Players {
			if h.Offer.Token != 0 || h.Skills[p.SlotQ] == "" {
				return false
			}
		}
		return true
	})
	ready := make(chan error, 1)
	select {
	case mutate <- func() {
		room := server.membership[host.PlayerID()]
		if room == nil {
			ready <- fmt.Errorf("missing live room")
			return
		}
		w := room.world
		f := w.Dungeon.Fountains[index]
		spots := []p.Vec2{}
		for _, off := range []p.Vec2{{Y: 2}, {X: 2}, {Y: -2}, {X: -2}, {X: 1.5, Y: 1.5}} {
			pos := f.Position.Add(off)
			if w.Dungeon.CanOccupy(pos, config.PlayerRadius) && w.Dungeon.FindRoom(pos) == w.Dungeon.FindRoom(f.Position) {
				spots = append(spots, pos)
			}
		}
		if len(spots) < 2 {
			ready <- fmt.Errorf("not enough fountain approach positions")
			return
		}
		place := func() {
			for _, h := range w.Players {
				i := 1
				if h.Name == journalPlayer {
					i = 0
				}
				h.Position, h.RoomID, h.Input.Move, h.Velocity = spots[i], w.Dungeon.FindRoom(spots[i]), p.Vec2{}, p.Vec2{}
			}
		}
		place()
		w.Step(config.FixedDelta)
		if !w.Dungeon.Fountains[index].Active {
			ready <- fmt.Errorf("spring not active")
			return
		}
		// Gathering co-op members on first discovery can move one outside F
		// range. Now that the actual spring is discovered, use the same two
		// legal approach spots and verify the desktop can interact normally.
		place()
		w.Step(config.FixedDelta)
		for _, h := range w.Snapshot().Players {
			if h.Name == journalPlayer && (h.Position.Distance(f.Position) > config.InteractionRange || h.Portal != 0 || h.SpringExhausted || h.Offer.Token != 0) {
				ready <- fmt.Errorf("invalid desktop spring position or state: distance %.2f portal %d exhausted %v offer %d", h.Position.Distance(f.Position), h.Portal, h.SpringExhausted, h.Offer.Token)
				return
			}
		}
		ready <- nil
	}:
	case <-ctx.Done():
		t.Fatal("fixture clock unavailable")
	}
	if err = <-ready; err != nil {
		t.Fatal(err)
	}
	t.Log("actual co-op draft resolved; desktop moved to the real spring")
	wait(func(s p.Snapshot) bool {
		for _, h := range s.Players {
			if h.Name != journalPlayer || h.Offer.Token != 0 {
				continue
			}
			if wantSkill {
				// A teammate's personal reward history is intentionally hidden.
				// The independent host verifies the actual assigned skill; the
				// desktop itself can prove the accepted history and marker.
				for _, id := range h.Skills {
					if id == expectedSkill {
						return true
					}
				}
			} else if h.Upgrades[expected] {
				return true
			}
		}
		return false
	})
	t.Log("desktop's actual server-confirmed choice", expected, expectedSkill, observedRarity)
	<-ctx.Done()
}
