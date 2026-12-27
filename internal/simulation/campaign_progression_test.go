package simulation

import (
	"fmt"
	"testing"

	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func newDraft47(t *testing.T, seed int64, size int) *World {
	t.Helper()
	layout, err := d.GenerateMaze(seed)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWorldWithLayout(seed, layout.Layout)
	if err != nil {
		t.Fatal(err)
	}
	w.EnableCampaignProgression()
	for i, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric}[:size] {
		if err := w.AddPlayer(p.EntityID(i+1), string(class), class); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

func acceptDraft47(t *testing.T, w *World, h *Player, choice int) {
	t.Helper()
	a := p.Action{Kind: p.ActionUpgrade, Sequence: h.LastActionSequence + 1, Choice: choice, Slot: p.SlotE, OfferToken: h.Offer.Token}
	if err := w.ApplyAction(h.ID, a); err != nil {
		t.Fatal(err)
	}
	a.Sequence++
	if err := w.ApplyAction(h.ID, a); err == nil {
		t.Fatal("duplicate/expired choice applied")
	}
}

func TestCampaignDraft47(t *testing.T) {
	for _, size := range []int{1, 2, 3} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			w := newDraft47(t, 42, size)
			locked := func(want bool) {
				if w.waitingForReward() != want {
					t.Fatal("party choice barrier", want)
				}
				for _, edge := range w.Dungeon.Neighbors(w.Dungeon.FindRoom(w.Dungeon.Start)) {
					if w.Dungeon.Doors[edge.Entry].Blocked() != want {
						t.Fatal("opening combat gate", edge.Entry, want)
					}
				}
			}
			locked(true)
			for i := 1; i <= size; i++ {
				h := w.Players[p.EntityID(i)]
				offer := h.Offer
				required := map[p.ClassID]p.SkillID{p.Guardian: p.ShieldBash, p.Ranger: p.HareTurn, p.Cleric: p.Heal}[h.Class]
				seen := map[p.SkillID]bool{}
				for _, r := range offer.Choices {
					if config.Classes[h.Class].Abilities[r.Skill].Rarity != "Common" || seen[r.Skill] || r.Upgrade.Ability != "" || r.Stat != "" {
						t.Fatal("not 3 unique active choices", offer)
					}
					seen[r.Skill] = true
				}
				if !seen[required] || offer.Fountain != p.StartingLoadout || offer.Token == 0 || len(h.Skills) != 0 {
					t.Fatal("bad draft", offer)
				}
				if i == size {
					// Reconnect under a new entity ID does not replace or lose a draft.
					w.RemovePlayer(h.ID)
					if err := w.AddPlayer(88, h.Name, h.Class); err != nil {
						t.Fatal(err)
					}
					h = w.Players[88]
					if h.Offer != offer {
						t.Fatal("draft rerolled")
					}
				}
				h.Resources.HP -= 13
				before := h.Resources
				acceptDraft47(t, w, h, i)
				if h.Level != 1 || h.Skills[p.SlotE] != offer.Choices[i-1].Skill || h.Resources != before || len(h.Used) != 0 || len(h.RewardHistory) != 0 || !w.springReady(h) {
					t.Fatal("draft granted a fountain or lost skill")
				}
				locked(i < size)
				w.RemovePlayer(h.ID)
				if err := w.AddPlayer(p.EntityID(100+i), h.Name, h.Class); err != nil {
					t.Fatal(err)
				}
				if h = w.Players[p.EntityID(100+i)]; h.Offer.Token != 0 || len(h.Skills) != 1 {
					t.Fatal("extra draft after reconnect")
				}
			}
		})
	}
}

func campaignEncounter47(t *testing.T, w *World, band d.DangerBand) *d.Room {
	t.Helper()
	for _, r := range w.Dungeon.AllRooms() {
		if r.Role == d.RoleCombat && r.State == d.RoomIdle && len(r.Waves) == 0 {
			z, err := r.PartyDanger(w.expeditionSize())
			if err == nil && z.Band == band {
				return r
			}
		}
	}
	t.Fatal("missing authored arena", band)
	return nil
}

func clearCampaign47(t *testing.T, w *World, room *d.Room) {
	t.Helper()
	w.startRoom(room)
	if len(w.Enemies) == 0 {
		t.Fatal("not a genuine encounter")
	}
	for _, e := range w.Enemies {
		if e.RoomID == room.ID {
			e.HP, e.Dead = 0, true
		}
	}
	w.checkCombatEnd()
	if room.State != d.RoomCleared {
		t.Fatal("did not clear")
	}
}

func TestCampaignHordeAndMorgraveRecovery(t *testing.T) {
	for size := 1; size <= 3; size++ {
		for _, horde := range []bool{true, false} {
			w := newDraft47(t, 15, size)
			for _, h := range w.sortedPlayers() {
				acceptDraft47(t, w, h, 1)
				h.Resources.HP = 1
			}
			var room *d.Room
			for _, r := range w.Dungeon.Rooms {
				if horde && len(r.Waves) > 0 || !horde && r.Role == d.RoleMiniboss {
					room = r
					break
				}
			}
			if room == nil {
				t.Fatal("missing campaign encounter")
			}
			fraction := [3]float32{.30, .15, .10}[size-1]
			if horde {
				fraction = [3]float32{.19, .10, .07}[size-1]
				w.startRoom(room)
				for i := range room.Waves {
					if w.wave.Number != i+1 || w.Players[1].Resources.HP != 1 {
						t.Fatal("early wave reward", size, i)
					}
					for _, e := range w.Enemies {
						e.HP, e.Dead = 0, true
					}
					w.checkCombatEnd()
					if i+1 < len(room.Waves) {
						w.Tick = w.wave.NextTick
						w.checkCombatEnd()
					}
				}
			} else {
				clearCampaign47(t, w, room)
			}
			if room.State != d.RoomCleared {
				t.Fatal("unfinished", size, room.ID)
			}
			w.checkCombatEnd()
			for _, h := range w.sortedPlayers() {
				want := float32(1)
				if h.Class != p.Cleric {
					want += fraction * h.Resources.MaxHP
				}
				if h.Resources.HP != want {
					t.Fatalf("size %d room %s class %s: got %.2f want %.2f", size, room.ID, h.Class, h.Resources.HP, want)
				}
			}
		}
	}
}

func TestCampaignSpringsAndTriage47(t *testing.T) {
	for _, size := range []int{1, 2, 3} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			w := newDraft47(t, 42, size)
			for _, h := range w.sortedPlayers() {
				acceptDraft47(t, w, h, 1)
			}
			h := w.Players[1]
			springs := w.Dungeon.Fountains
			if len(springs) < 3 {
				t.Fatal("not a campaign")
			}
			open := func(i int) error {
				h.Position = springs[i].Position
				return w.ActivateFountain(h.ID)
			}
			take := func() {
				a := p.Action{Choice: 1, OfferToken: h.Offer.Token}
				if h.Offer.Choices[0].Skill != "" {
					a.Slot = p.SlotQ
				}
				if err := w.ChooseUpgrade(h.ID, a); err != nil {
					t.Fatal(err)
				}
			}
			if err := open(0); err != nil {
				t.Fatal(err)
			}
			take()
			h.Resources.HP = 5
			if err := open(1); err == nil || h.Offer.Token != 0 || h.Used[springs[1].ID] || h.Resources.HP != 5 || h.Level != 2 || w.waitingForReward() {
				t.Fatal("idle spring awarded a level, heal or lock")
			}
			w.RemovePlayer(h.ID)
			if err := w.AddPlayer(90, h.Name, h.Class); err != nil {
				t.Fatal(err)
			}
			h = w.Players[90]
			if w.springReady(h) || !playerState(h).SpringExhausted {
				t.Fatal("reconnect rearmed empty spring")
			}
			clearCampaign47(t, w, campaignEncounter47(t, w, d.Low))
			if h.Resources.HP != 5 || !w.springReady(h) {
				t.Fatal("easy room farmed HP or did not recharge fountain")
			}
			if err := open(1); err != nil {
				t.Fatal(err)
			}
			take()
			for _, hero := range w.sortedPlayers() {
				hero.Resources.HP = 1
			}
			room := campaignEncounter47(t, w, d.High)
			clearCampaign47(t, w, room)
			for _, hero := range w.sortedPlayers() {
				want := float32(1)
				if hero.Class != p.Cleric {
					portion := [...]float32{.19, .10, .07}[size-1]
					want += hero.Resources.MaxHP * portion
				}
				if hero.Resources.HP != want {
					t.Fatalf("triage %s: got %.2f want %.2f", hero.Class, hero.Resources.HP, want)
				}
				if !w.springReady(hero) {
					t.Fatal("no charge after fight")
				}
			}
			hp := h.Resources.HP
			w.checkCombatEnd()
			if h.Resources.HP != hp {
				t.Fatal("replayed heal without another fight")
			}
			// More battles cannot bank a second level; existing reward choices
			// and normal refills remain unchanged once a charge is spent.
			clearCampaign47(t, w, campaignEncounter47(t, w, d.Low))
			if err := open(2); err != nil {
				t.Fatal(err)
			}
			take()
			if err := open(3); err == nil || h.Level != 4 || len(h.RewardHistory) != 3 || !h.Used[springs[2].ID] {
				t.Fatal("banked additional level")
			}
		})
	}
}

func TestCampaignTriageCapAndUninvolved47(t *testing.T) {
	w := newDraft47(t, 42, 3)
	for _, h := range w.sortedPlayers() {
		acceptDraft47(t, w, h, 2)
	}
	near, dead, away := w.Players[1], w.Players[2], w.Players[3]
	near.Resources.HP = near.Resources.MaxHP * .69
	dead.Dead = true
	dead.Resources.HP = 0
	away.springExhausted = true
	w.RemovePlayer(away.ID)
	clearCampaign47(t, w, campaignEncounter47(t, w, d.High))
	if near.Resources.HP != near.Resources.MaxHP*.70 || dead.Resources.HP != 0 || !dead.Dead || !away.springExhausted {
		t.Fatal("healed past cap, revived or paid nonparticipant")
	}
}

func TestFixedTrainingNoDraft47(t *testing.T) {
	for _, w := range []*World{NewWorld(42), func() *World {
		w, err := NewWorldWithLayout(p.TrainingSeed, d.TrainingLayout(p.TrainingSeed))
		if err != nil {
			t.Fatal(err)
		}
		w.EnableTraining("off")
		return w
	}()} {
		w.EnableCampaignProgression()
		if err := w.AddPlayer(1, "fixture", p.Ranger); err != nil {
			t.Fatal(err)
		}
		if w.campaignProgression || w.Players[1].Offer.Token != 0 {
			t.Fatal("scenario unexpectedly drafted")
		}
	}
}

func TestCampaignMorgraveMilestone47(t *testing.T) {
	for _, initial := range []float32{.1, .84, .93} {
		w := newDraft47(t, 15, 1)
		h := w.Players[1]
		acceptDraft47(t, w, h, 1)
		h.Resources.HP = initial * h.Resources.MaxHP
		before := h.Resources.HP
		var boss *d.Room
		for _, room := range w.Dungeon.AllRooms() {
			if room.Role == d.RoleMiniboss {
				boss = room
				break
			}
		}
		if boss == nil {
			t.Fatal("missing Morgrave")
		}
		clearCampaign47(t, w, boss)
		want := max(before, min(h.Resources.MaxHP*.85, before+h.Resources.MaxHP*.30))
		if h.Resources.HP != want {
			t.Fatalf("milestone HP %.2f want %.2f", h.Resources.HP, want)
		}
		w.checkCombatEnd()
		if h.Resources.HP != want {
			t.Fatal("replayed Morgrave recovery")
		}
	}
}
