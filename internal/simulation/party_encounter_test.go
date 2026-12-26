package simulation

import (
	"slices"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Set up at an unvisited encounter's threshold; enter with normal movement,
// gathering, the actual combat trigger, spawn routine and replicated snapshot.
func TestPartyRosterOnDoorEntry(t *testing.T) {
	for _, seed := range []int64{15, 42} {
		g, err := dungeon.GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		for _, classes := range [][]p.ClassID{{p.Guardian}, {p.Cleric}, {p.Ranger}, {p.Guardian, p.Ranger}, {p.Cleric, p.Guardian}, {p.Ranger, p.Cleric}, {p.Guardian, p.Cleric, p.Ranger}} {
			w := layoutWorld(t, seed, g.Layout)
			w.EnableCampaignProgression()
			for i, c := range classes {
				if err := w.AddPlayer(p.EntityID(i+1), string(c), c); err != nil {
					t.Fatal(err)
				}
			}
			for _, h := range w.sortedPlayers() {
				if h.Offer.Token != 0 {
					chooseFirstReward(t, w, h)
				}
			}
			var room *dungeon.Room
			for _, r := range w.Dungeon.Rooms {
				if len(r.PartySpawns(3)) > len(r.Spawns)+2 {
					room = r
					break
				}
			}
			if room == nil {
				t.Fatal("missing scaled room")
			}
			gate := w.Dungeon.RoomDoors(room)[0]
			h := w.Players[1]
			h.Position = gate.Position.Sub(gate.Inward.Mul(.5))
			h.RoomID = w.Dungeon.FindRoom(h.Position)
			for tick := 0; tick < 50 && room.State == dungeon.RoomIdle; tick++ {
				if err := w.ApplyInput(h.ID, p.Input{Sequence: h.Input.Sequence + 1, Move: gate.Inward, Aim: gate.Inward}); err != nil {
					t.Fatal(err)
				}
				w.Step(config.FixedDelta)
			}
			plan := room.PartySpawns(len(classes))
			enemies := w.Snapshot().Enemies
			if room.State != dungeon.RoomActive || len(enemies) != len(plan) || w.roomParty[room.ID] != len(classes) {
				t.Fatalf("seed %d %v wrong encounter: %s %d/%d", seed, classes, room.State, len(enemies), len(plan))
			}
			for i, mob := range enemies {
				maxHP := config.Monsters[plan[i].Kind].MaxHP
				if plan[i].Elite {
					maxHP *= 1.6
				}
				if mob.Kind != plan[i].Kind || mob.MaxHP != maxHP || !w.Dungeon.CanOccupy(mob.Position, w.Enemies[mob.ID].Radius) {
					t.Fatal(seed, classes, i, mob, plan[i])
				}
			}
			if len(classes) > 1 {
				w.Players[2].Dead = true
				w.RemovePlayer(2)
				if w.expeditionSize() != len(classes) {
					t.Fatal("down/disconnect shrank party", classes)
				}
				if err := w.AddPlayer(88, string(classes[1]), classes[1]); err != nil {
					t.Fatal(err)
				}
				if w.roomParty[room.ID] != len(classes) || !slices.EqualFunc(enemies, w.Snapshot().Enemies, func(a, b p.EnemyState) bool { return a.ID == b.ID && a.Kind == b.Kind }) {
					t.Fatal("reconnect rerolled encounter", classes)
				}
			}
		}
	}
}

func TestWingSpawnAvoidsStandingHeroes(t *testing.T) {
	g, err := dungeon.GenerateMaze(42)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 42, g.Layout)
	for i, c := range []p.ClassID{p.Guardian, p.Cleric, p.Ranger} {
		if err := w.AddPlayer(p.EntityID(i+1), string(c), c); err != nil {
			t.Fatal(err)
		}
	}
	var r *dungeon.Room
	for _, room := range w.Dungeon.Rooms {
		if len(room.PartySpawns(3)) > len(room.Spawns)+2 {
			r = room
			break
		}
	}
	plan := r.PartySpawns(3)
	for i, h := range w.sortedPlayers() {
		h.RoomID, h.Position = r.ID, plan[len(plan)-1-i].Position
	}
	w.startRoom(r)
	if len(w.Enemies) != len(plan) {
		t.Fatal("lost enemies")
	}
	for _, e := range w.Enemies {
		if !w.Dungeon.CanOccupy(e.Position, e.Radius) {
			t.Fatal("blocked spawn", e.Kind)
		}
		for _, h := range w.Players {
			if h.Position.Distance(e.Position) < e.Radius+config.PlayerRadius {
				t.Fatal("spawned on hero")
			}
		}
		for _, other := range w.Enemies {
			if e != other && e.Position.Distance(other.Position) < e.Radius+other.Radius {
				t.Fatal("overlap")
			}
		}
	}
}

func TestExpeditionHasNoPhantomLobbySlot(t *testing.T) {
	g, err := dungeon.GenerateMaze(42)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 42, g.Layout)
	for i, c := range []p.ClassID{p.Guardian, p.Cleric, p.Ranger} {
		if err := w.AddPlayer(p.EntityID(i+1), string(c), c); err != nil {
			t.Fatal(err)
		}
	}
	w.RemovePlayer(2) // left before launch; the lobby no longer lists this name
	w.RemovePlayer(3)
	w.LockExpeditionParty()
	if w.expeditionSize() != 1 {
		t.Fatal("pre-launch ghosts made a solo run harder", w.expeditionSize())
	}
	w.RemovePlayer(1)
	if err := w.AddPlayer(88, string(p.Guardian), p.Guardian); err != nil {
		t.Fatal(err)
	}
	if w.expeditionSize() != 1 {
		t.Fatal("reconnect changed launch roster")
	}
}
