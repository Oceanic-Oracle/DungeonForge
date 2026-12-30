package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Advance the actual room clock across a missed deadline. The survivor
// budget and the size of the next wave stay fixed after a disconnect.
func TestCampaignHordeOverlap(t *testing.T) {
	for size := 1; size <= p.MaxParty; size++ {
		w := newDraft47(t, 15, size)
		for _, h := range w.sortedPlayers() {
			acceptDraft47(t, w, h, 1)
		}
		var room *d.Room
		for _, r := range w.Dungeon.Rooms {
			if len(r.Waves) > 0 {
				room = r
				break
			}
		}
		if room == nil {
			t.Fatal("missing campaign waves")
		}
		for i, h := range w.sortedPlayers() {
			h.RoomID = room.ID
			h.Position = room.Waves[0].Points[i]
		}
		w.startRoom(room)
		if size > 1 {
			w.RemovePlayer(p.EntityID(size))
		}
		for i, wave := range room.Waves {
			alive, fresh := 0, 0
			for _, e := range w.Enemies {
				if e.Dead {
					continue
				}
				alive++
				if e.PhaseTick == w.Tick {
					fresh++
				}
				for _, h := range w.Players {
					if h.Position.Distance(e.Position) < config.PlayerRadius+e.Radius {
						t.Fatal("wave on player")
					}
				}
				for _, other := range w.Enemies {
					if e != other && !other.Dead && other.Position.Distance(e.Position) < other.Radius+e.Radius {
						t.Fatal("stacked wave")
					}
				}
			}
			if fresh != len(wave.ForParty(size)) || alive > fresh+size || w.wave.Number != i+1 || room.State != d.RoomActive || len(w.chests) != 0 {
				t.Fatal(size, i, alive, fresh, w.wave)
			}
			if _, err := p.EncodeSnapshotPackets(w.Snapshot()); err != nil {
				t.Fatal(err)
			}
			if i+1 == len(room.Waves) {
				break
			}
			w.Tick += wave.Interval
			w.checkCombatEnd()
			if w.wave.Number != i+1 {
				t.Fatal("released while crowded", w.wave)
			}
			for _, e := range w.Enemies {
				if !e.Dead && alive > size {
					e.HP, e.Dead = 0, true
					alive--
				}
			}
			w.Tick++
			w.checkCombatEnd()
		}
		for _, e := range w.Enemies {
			e.HP, e.Dead = 0, true
		}
		w.checkCombatEnd()
		w.checkCombatEnd()
		if room.State != d.RoomCleared || len(w.chests) != 1 || w.wave.Phase != p.WaveComplete {
			t.Fatal("missing or duplicate payout", w.wave)
		}
	}
}

func rangedCampaign(t *testing.T, lead p.ClassID, size int) *World {
	t.Helper()
	g, err := d.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 15, g.Layout)
	w.EnableCampaignProgression()
	for i, class := range []p.ClassID{lead, p.Guardian}[:size] {
		id := p.EntityID(i + 1)
		if err := w.AddPlayer(id, string(class), class); err != nil {
			t.Fatal(err)
		}
		acceptDraft47(t, w, w.Players[id], 1)
	}
	w.LockExpeditionParty()
	return w
}

func TestCampaignSoloAttacksAndPartyLock(t *testing.T) {
	for _, tc := range []struct {
		class               p.ClassID
		solo, group, period float32
	}{
		{p.Cleric, 22, 13, .55}, {p.Ranger, 17, 15, .5},
	} {
		for _, size := range []int{1, 2} {
			w := rangedCampaign(t, tc.class, size)
			h := w.Players[1]
			damage, period := tc.solo, tc.period
			if size == 2 {
				w.RemovePlayer(2)
				damage, period = tc.group, config.Classes[tc.class].AttackCooldown
			}
			if err := w.attack(h); err != nil {
				t.Fatal(err)
			}
			if h.AttackDamage != damage || h.AttackDuration != period || h.AttackCooldown != period {
				t.Fatal(tc.class, size, h.AttackDamage, h.AttackDuration)
			}
			if config.Classes[tc.class].AttackDamage != tc.group {
				t.Fatal("class defaults were modified")
			}
		}
	}
}

func TestExpeditionPartyRecoveryAndBosses(t *testing.T) {
	for size := 1; size <= 3; size++ {
		w := newDraft47(t, 15, size)
		for _, h := range w.sortedPlayers() {
			acceptDraft47(t, w, h, 1)
			h.Resources.MaxOrdinary, h.Resources.Ordinary = 3, 0
		}
		clearCampaign47(t, w, campaignEncounter47(t, w, d.Low))
		want := 1
		if size == 1 {
			want = 2
		}
		if w.Players[1].Resources.Ordinary != want {
			t.Fatal("ordinary recovery", size)
		}
		for _, room := range w.Dungeon.Rooms {
			if room.Role != d.RoleMiniboss {
				continue
			}
			w.startRoom(room)
			checkValue(t, w.king.boss.MaxHP, []float32{1050, 1950, 2850}[size-1])
		}
		w, _ = lichCampaign47(t, size, false, true, 1)
		checkValue(t, w.lich.boss.MaxHP, []float32{1400, 2700, 4000}[size-1])
	}
}

func TestSoloHordeWithdraw(t *testing.T) {
	for _, party := range []int{1, 2} {
		for _, phase := range []p.WavePhase{p.WaveActive, p.WaveComplete} {
			w := rangedCampaign(t, p.Ranger, party)
			h := w.Players[1]
			room := w.Dungeon.Room("m01")
			h.Position, h.RoomID = room.Bounds.Center(), room.ID
			room.Spawns = []d.Spawn{{Kind: p.SkeletonWarrior, Position: h.Position.Add(p.Vec2{X: 2})}}
			w.startRoom(room)
			w.wave = p.WaveState{RoomID: h.RoomID, Phase: phase}
			footInput(t, w, h, p.Vec2{X: -1}, p.Vec2{X: 1})
			before := h.Resources.Mana
			footAction(t, w, h, p.ActionDash)
			refund := float32(6)
			if party == 1 && phase == p.WaveActive {
				refund = 10
			}
			checkValue(t, h.Resources.Mana, before-config.DashManaCost+refund)
		}
	}
}
