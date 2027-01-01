package network

import (
	"fmt"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Physical local QUIC clients; legal starter actions and a real generated
// horde with the new member. Stage travel and enemy defeats only (this is
// an event/wire/settlement test, not a balance result).
func TestCampaignMobileWaveQUIC(t *testing.T) {
	for size := 1; size <= 3; size++ {
		t.Run(fmt.Sprintf("%d", size), func(t *testing.T) {
			s, _, connect, pause := mazeClock(t)
			classes := []p.ClassID{p.Cleric, p.Ranger, p.Guardian}
			var clients []*Client
			for _, class := range classes[:size] {
				clients = append(clients, connect(class))
			}
			host := clients[0]
			if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
				t.Fatal(err)
			}
			waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == size && s.WaitingHost == 0 })
			finishOpeningQUIC(t, clients...)
			var room *d.Room
			index := 0
			var who p.EnemyKind
			wantKind := p.CaveSpider
			if size == 2 {
				wantKind = p.PossessedKnight
			}
			var id p.EntityID
			pause(host, func(roomParty *party) {
				w := roomParty.world
				for _, r := range w.Dungeon.Rooms {
					for j, wv := range r.Waves {
						if slices.Contains(wv.ForParty(size), wantKind) {
							room, index, who = r, j, wantKind
							break
						}
					}
					if room != nil {
						break
					}
				}
				if room == nil || index < 2 {
					t.Fatal("no post-warmup specialist on seed 15", size)
				}
				h := w.Players[host.PlayerID()]
				h.Resources.MaxOrdinary, h.Resources.Ordinary = 5, 0
				h.Position = w.Dungeon.RoomDoors(room)[0].Position.Add(w.Dungeon.RoomDoors(room)[0].Inward.Mul(2))
				w.Step(config.FixedDelta)
				for steps := 0; w.Snapshot().Wave.Number < index+1 && steps < 900; steps++ {
					v := w.Snapshot().Wave
					if v.Phase == p.WaveActive {
						for _, e := range w.Enemies {
							if !e.Dead && e.RoomID == room.ID {
								e.Dead = true
								e.HP = 0
							}
						}
					}
					w.Step(config.FixedDelta)
				}
				for _, e := range w.Enemies {
					if e.RoomID == room.ID && !e.Dead && e.Kind == who {
						id = e.ID
					}
				}
				if id == 0 || room.State != d.RoomActive || len(w.Snapshot().Chests) != 0 || h.Resources.Ordinary != 0 {
					t.Fatal(room.ID, index, who, id)
				}
				s.broadcastSnapshot(roomParty)
				s.broadcastSnapshot(roomParty)
			})
			seen := func(v p.Snapshot) bool {
				if v.Wave.RoomID != room.ID || v.Wave.Number != index+1 || v.Wave.Phase != p.WaveActive || len(v.Chests) != 0 {
					return false
				}
				n := 0
				for _, e := range v.Enemies {
					if e.ID == id && e.Kind == who && !e.Dead {
						n++
					}
				}
				return n == 1
			}
			for _, c := range clients {
				waitSnapshot(t, c, seen)
			}
			if size > 1 {
				idx := len(clients) - 1
				old := clients[idx]
				old.Close()
				waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == size-1 && seen(s) })
				clients[idx] = connect(classes[idx])
				if clients[idx].Run.RunID != host.Run.RunID {
					t.Fatal("rejoined another expedition")
				}
				waitSnapshot(t, clients[idx], seen)
			}
			pause(host, func(roomParty *party) {
				w := roomParty.world
				for tick := 0; tick < 1600 && room.State == d.RoomActive; tick++ {
					v := w.Snapshot().Wave
					if v.Phase == p.WaveActive {
						for _, e := range w.Enemies {
							if !e.Dead && e.RoomID == room.ID {
								e.Dead = true
								e.HP = 0
							}
						}
					}
					w.Step(config.FixedDelta)
				}
				for range 4 {
					w.Step(config.FixedDelta)
				}
				if w.Players[host.PlayerID()].Resources.Ordinary != 2 {
					t.Fatal("expected one cell recovery")
				}
				s.broadcastSnapshot(roomParty)
			})
			for _, c := range clients {
				out := waitSnapshot(t, c, func(s p.Snapshot) bool { return s.Wave.Phase == p.WaveComplete })
				if len(out.Chests) != 1 || out.Chests[0].Room != room.ID {
					t.Fatal("missing or duplicate horde chest")
				}
			}
			t.Log("seed 15", room.ID, "wave", index+1, who, "same live ID", id, "one chest and one cell recovery")
		})
	}
}
