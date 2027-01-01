package network

import (
	"maps"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

// Probe a distinct simulation with the same accepted hero and IDs, to find a
// deterministic real fountain offering a base skill. The live world never
// gets a fabricated card or a modified reward pool.
func skillJournalSpring(t *testing.T, w *simulation.World, h *simulation.Player, high bool) (int, int, p.SkillID) {
	t.Helper()
	g, err := dungeon.GenerateMaze(w.Seed())
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range w.Dungeon.Fountains {
		if h.Used[f.ID] {
			continue
		}
		probe, err := simulation.NewWorldWithLayout(w.Seed(), g.Layout)
		if err != nil {
			t.Fatal(err)
		}
		if err = probe.AddPlayer(1, h.Name, h.Class); err != nil {
			t.Fatal(err)
		}
		v := probe.Players[1]
		// These are inputs to the deterministic offer probe, not the live hero.
		v.Skills = maps.Clone(h.Skills)
		v.Upgrades = maps.Clone(h.Upgrades)
		for _, spring := range probe.Dungeon.Fountains {
			if spring.ID != f.ID {
				continue
			}
			v.Position = spring.Position
			if err = probe.ActivateFountain(1); err != nil {
				t.Fatal(err)
			}
			for j, r := range v.Offer.Choices {
				a, ok := config.Classes[h.Class].Abilities[r.Skill]
				if ok && r.Skill != "" && (!high || a.Rarity == "Epic" || a.Rarity == "Legendary") {
					return i, j + 1, r.Skill
				}
			}
		}
	}
	t.Fatal("could not find a genuine base skill offer", h.Class, high)
	return 0, 0, ""
}

func skillJournalSpringPose(t *testing.T, w *simulation.World, h *simulation.Player, index int) {
	t.Helper()
	f := w.Dungeon.Fountains[index]
	for _, off := range []p.Vec2{{Y: 2}, {X: 2}, {Y: -2}, {X: -2}, {X: 1.5, Y: 1.5}} {
		pos := f.Position.Add(off)
		if w.Dungeon.CanOccupy(pos, config.PlayerRadius) && w.Dungeon.FindRoom(pos) == w.Dungeon.FindRoom(f.Position) {
			h.Position, h.RoomID, h.Input.Move, h.Velocity = pos, w.Dungeon.FindRoom(pos), p.Vec2{}, p.Vec2{}
			w.Step(config.FixedDelta)
			if w.Dungeon.Fountains[index].Active && h.Position.Distance(f.Position) <= config.InteractionRange {
				return
			}
		}
	}
	t.Fatal("no actual fountain approach", f.ID)
}

// The journal test is about reward selection, not the HP grind. Engage a
// genuine low encounter through the world and abbreviate its enemies' HP;
// the normal active-to-cleared transition must actually rearm the spring.
func rechargeSkillJournalSpring(t *testing.T, w *simulation.World, h *simulation.Player) {
	t.Helper()
	for _, room := range w.Dungeon.Rooms {
		if room.Role != dungeon.RoleCombat || room.Visited || len(room.Waves) > 0 || len(room.Spawns) == 0 {
			continue
		}
		danger, err := room.PartyDanger(1)
		if err != nil || danger.Band != dungeon.Low {
			continue
		}
		for _, off := range []p.Vec2{{}, {X: 2}, {X: -2}, {Y: 2}, {Y: -2}} {
			pos := room.Bounds.Center().Add(off)
			if !w.Dungeon.CanOccupy(pos, config.PlayerRadius) {
				continue
			}
			h.Position, h.RoomID, h.Input.Move, h.Velocity = pos, room.ID, p.Vec2{}, p.Vec2{}
			w.Step(config.FixedDelta)
			if room.State == dungeon.RoomActive {
				break
			}
		}
		if room.State != dungeon.RoomActive {
			continue
		}
		found := false
		for _, e := range w.Enemies {
			if e.RoomID == room.ID && !e.Dead {
				found = true
				e.HP, e.Dead = 0, true
			}
		}
		if !found {
			t.Fatal("empty test encounter")
		}
		for range 12 {
			w.Step(config.FixedDelta)
			if room.State == dungeon.RoomCleared {
				break
			}
		}
		for _, hero := range w.Snapshot().Players {
			if hero.ID == h.ID && room.State == dungeon.RoomCleared && !hero.SpringExhausted {
				return
			}
		}
		t.Fatal("genuine fight did not recharge fountain")
	}
	t.Fatal("missing low encounter to recharge actual fountain")
}

func TestSkillJournalActualQUICSelectionReplacementRejoin(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	c := connect(p.Ranger)
	if err := c.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, c, func(s p.Snapshot) bool { return s.WaitingHost == 0 })
	finishOpeningQUIC(t, c)
	send := func(a p.Action) {
		t.Helper()
		if err := c.SendAction(a); err != nil {
			t.Fatal(err)
		}
	}
	var choice int
	var first, second p.SkillID
	pause(c, func(room *party) {
		h := room.world.Players[c.PlayerID()]
		i, j, skill := skillJournalSpring(t, room.world, h, true)
		choice, first = j, skill
		skillJournalSpringPose(t, room.world, h, i)
	})
	findLocal := func(s p.Snapshot) (p.PlayerState, bool) {
		for _, h := range s.Players {
			if h.ID == c.PlayerID() {
				return h, true
			}
		}
		return p.PlayerState{}, false
	}
	send(p.Action{Kind: p.ActionFountain, Sequence: 2})
	var offer p.Offer
	s := waitSnapshot(t, c, func(s p.Snapshot) bool {
		h, ok := findLocal(s)
		if ok && h.Offer.Token != 0 {
			offer = h.Offer
			return true
		}
		return false
	})
	if offer.Choices[choice-1].Skill != first || len(config.SkillJournalEntriesFromSnapshot(c.Run, s)) != 0 {
		t.Fatal("offer or preview recorded", offer, first)
	}
	send(p.Action{Kind: p.ActionUpgrade, Sequence: 3, OfferToken: offer.Token, Choice: choice, Slot: p.SlotQ})
	selected := func(id p.SkillID) func(p.Snapshot) bool {
		return func(s p.Snapshot) bool {
			h, ok := findLocal(s)
			return ok && h.Offer.Token == 0 && h.Skills[p.SlotQ] == id
		}
	}
	s = waitSnapshot(t, c, selected(first))
	entries := config.SkillJournalEntriesFromSnapshot(c.Run, s)
	if len(entries) != 1 || entries[0].Key.Skill != first || len(config.JournalEntriesFromSnapshot(c.Run, s)) != 0 {
		t.Fatal("wrong base skill confirmation", entries)
	}
	dir := t.TempDir()
	j := config.SkillJournal{}
	if err := j.Save(dir, entries[0]); err != nil {
		t.Fatal(err)
	}
	pause(c, func(room *party) {
		h := room.world.Players[c.PlayerID()]
		rechargeSkillJournalSpring(t, room.world, h)
		i, k, skill := skillJournalSpring(t, room.world, h, false)
		choice, second = k, skill
		if first == second {
			t.Fatal("replacement not distinct")
		}
		skillJournalSpringPose(t, room.world, h, i)
	})
	send(p.Action{Kind: p.ActionFountain, Sequence: 4})
	s = waitSnapshot(t, c, func(s p.Snapshot) bool {
		h, ok := findLocal(s)
		if ok && h.Offer.Token != 0 {
			offer = h.Offer
			return true
		}
		return false
	})
	if offer.Choices[choice-1].Skill != second {
		t.Fatal("unexpected replacement", offer, second)
	}
	send(p.Action{Kind: p.ActionUpgrade, Sequence: 5, OfferToken: offer.Token, Choice: choice, Slot: p.SlotQ})
	s = waitSnapshot(t, c, selected(second))
	h, _ := findLocal(s)
	for _, id := range h.Skills {
		if id == first {
			t.Fatal("old skill still equipped")
		}
	}
	entries = config.SkillJournalEntriesFromSnapshot(c.Run, s)
	if len(entries) < 1 || entries[0].Key.Skill != first {
		t.Fatal("accepted history lost replaced skill", entries)
	}
	for _, e := range entries {
		if err := j.Save(dir, e); err != nil {
			t.Fatal(err)
		}
	}
	old, runID := c.PlayerID(), c.Run.RunID
	c.Close()
	for until := time.Now().Add(4 * time.Second); ; {
		removed := false
		pause(c, func(room *party) { removed = room == nil })
		if removed {
			break
		}
		if time.Now().After(until) {
			t.Fatal("old connection not removed")
		}
		time.Sleep(50 * time.Millisecond)
	}
	c = connect(p.Ranger)
	if c.PlayerID() == old || c.Run.RunID != runID {
		t.Fatal("did not rejoin the original campaign", c.Run, old)
	}
	s = waitSnapshot(t, c, selected(second))
	for _, e := range config.SkillJournalEntriesFromSnapshot(c.Run, s) {
		if err := j.Save(dir, e); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := config.LoadSkillJournal(dir)
	if err != nil || len(loaded) != len(entries) || loaded[config.SkillJournalKey{Class: p.Ranger, Skill: first}].Key.Skill != first {
		t.Fatal("rejoin duplicated or lost marker", loaded, err)
	}
	if s.Victory || s.Defeat {
		t.Fatal("fixture unexpectedly ended run")
	}
	t.Logf("actual base skill %s, then replaced by %s via QUIC; obtained journal retained after rejoin", first, second)
}
