package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"encoding/csv"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Paired combat-only fixture, NOT a walk-through: start each test at a
// fixed public doorway, level 1, same starter and full HP; after activation
// only normal ApplyInput, ApplyAction and World.Step can affect combat.
func TestCampaign50FPairedRooms(t *testing.T) {
	fn := os.Getenv("DF_50F_ROOMS_CSV")
	if fn == "" {
		t.Skip("DF_50F_ROOMS_CSV=output.csv")
	}
	f, err := os.Create(fn)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	wr := csv.NewWriter(f)
	defer wr.Flush()
	wr.Write(strings.Split("seed,room,party,class,waves,roster,duration_sec,cleared,wipe,dead,damage_dealt,damage_taken,healing,final_hp,max_hp,min_hp,control_sec,peak_living,first_wave,peak_hp_loss,won_while_critical", ","))
	trials := 0
	seeds := []int64{1, 15, 42}
	for _, seed := range seeds {
		gen, err := d.GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		for _, party := range [][]p.ClassID{{p.Guardian}, {p.Ranger}, {p.Cleric}, {p.Guardian, p.Ranger}, {p.Guardian, p.Cleric}, {p.Ranger, p.Cleric}, {p.Guardian, p.Ranger, p.Cleric}} {
			for ri, src := range gen.Layout.Rooms {
				if ri < 6 || src.Role != d.RoleCombat {
					continue
				}
				trials++
				w, err := NewWorldWithLayout(seed, gen.Layout)
				if err != nil {
					t.Fatal(err)
				}
				w.EnableCampaignProgression()
				for i, c := range party {
					if err = w.AddPlayer(p.EntityID(i+1), string(c), c); err != nil {
						t.Fatal(err)
					}
				}
				hs := w.sortedPlayers()
				for _, h := range hs {
					want := map[p.ClassID]p.SkillID{p.Guardian: p.ShieldBash, p.Ranger: p.HareTurn, p.Cleric: p.Heal}[h.Class]
					for j, card := range h.Offer.Choices {
						if card.Skill == want {
							acceptDraft47(t, w, h, j+1)
							break
						}
					}
					if h.Skills[p.SlotE] != want {
						t.Fatal("starter", h.Class)
					}
				}
				w.StartRunStats()
				w.LockExpeditionParty()
				r := w.Dungeon.Room(src.ID)
				gate := w.Dungeon.RoomDoors(r)[0]
				hpMin := make([]float32, len(hs))
				ctl := make([]int, len(hs))
				for i, h := range hs {
					h.Position = gate.Position.Add(gate.Inward.Mul(1.5)).Add(gate.Inward.Perp().Mul(float32(i)*1.2 - float32(len(hs)-1)*.6))
					h.RoomID = r.ID
					hpMin[i] = h.Resources.HP
					if !w.Dungeon.CanOccupy(h.Position, config.PlayerRadius) || w.Dungeon.FindRoom(h.Position) != r.ID {
						t.Fatal("bad start", seed, r.ID, h.Class)
					}
				}
				r.Visited = true
				w.startRoom(r)
				first, peak := 0, 0
				var kinds []string
				for _, e := range w.Enemies {
					if !e.Dead {
						kinds = append(kinds, string(e.Kind))
						first++
					}
				}
				slices.Sort(kinds)
				for w.Tick < 120*p.TickRate && !w.Defeat && r.State == d.RoomActive {
					for i, h := range hs {
						if !h.Dead {
							if w.incapacitated(h) {
								ctl[i]++
							}
							driveMazeFight(t, w, h, r)
						}
					}
					w.Step(config.FixedDelta)
					alive := 0
					for _, e := range w.Enemies {
						if !e.Dead {
							alive++
						}
					}
					peak = max(peak, alive)
					for i, h := range hs {
						hpMin[i] = min(hpMin[i], h.Resources.HP)
					}
				}
				for i, h := range hs {
					raw := []any{seed, r.ID, party, h.Class, len(r.Waves), strings.Join(kinds, "+"), float32(w.Tick) / p.TickRate, r.State == d.RoomCleared, w.Defeat, h.Dead, h.stats.Damage, h.stats.Taken, h.stats.Healing, h.Resources.HP, h.Resources.MaxHP, hpMin[i], float32(ctl[i]) / p.TickRate, max(first, peak), first, h.Resources.MaxHP - hpMin[i], r.State == d.RoomCleared && hpMin[i] < h.Resources.MaxHP*.3}
					row := make([]string, len(raw))
					for j, v := range raw {
						row[j] = fmt.Sprint(v)
					}
					if err := wr.Write(row); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	wr.Flush()
	if e := wr.Error(); e != nil {
		t.Fatal(e)
	}
	t.Logf("%d fixed room/party trials (%d seeds, every postfork ordinary or horde room, seven parties)", trials, len(seeds))
}

// Controlled scheduler/settlement invariant over >100 layouts. We advance to
// exact deadlines and explicitly clear scripted targets, not a balance result.
func TestCampaign50FScheduler(t *testing.T) {
	if os.Getenv("DF_50F_SCHED") == "" {
		t.Skip("DF_50F_SCHED=1")
	}
	var rooms, waves, pauses, overlaps, returns int
	peak := [3]int{}
	for seed := int64(1); seed <= 128; seed++ {
		for size := 1; size <= 3; size++ {
			w := newDraft47(t, seed, size)
			hs := w.sortedPlayers()
			for _, h := range hs {
				acceptDraft47(t, w, h, 1)
			}
			for ri, r := range w.Dungeon.Rooms {
				if len(r.Waves) == 0 {
					continue
				}
				rooms++
				oldChest, oldClear := len(w.chests), w.totals.Rooms
				p0 := hs[0]
				for i, h := range hs {
					h.RoomID = r.ID
					h.Position = w.Dungeon.RoomDoors(r)[0].Position.Add(w.Dungeon.RoomDoors(r)[0].Inward.Mul(1.6)).Add(w.Dungeon.RoomDoors(r)[0].Inward.Perp().Mul(float32(i) * 1.1))
					h.Resources.HP = 1
					h.Resources.Ordinary = 0
					h.Resources.MaxOrdinary = 4
				}
				w.Tick += 3
				w.startRoom(r)
				for i, plan := range r.Waves {
					n := 0
					var live []*Enemy
					for _, e := range w.Enemies {
						if e.Dead {
							continue
						}
						live = append(live, e)
						if e.PhaseTick == w.Tick {
							n++
						}
						if !w.Dungeon.CanOccupy(e.Position, e.Radius) {
							t.Fatalf("invalid release %d/%s", seed, r.ID)
						}
					}
					peak[size-1] = max(peak[size-1], len(live))
					waves++
					if n != len(plan.ForParty(size)) || len(live) > n+size || w.wave.Number != i+1 || r.State != d.RoomActive || len(w.chests) != oldChest || p0.Resources.HP != 1 || p0.Resources.Ordinary != 0 {
						t.Fatal("release/early payout", seed, size, ri, i, n, len(live), w.wave)
					}
					if i == 1 {
						last := hs[len(hs)-1]
						before := w.wave
						w.RemovePlayer(last.ID)
						if err := w.AddPlayer(last.ID, last.Name, last.Class); err != nil {
							t.Fatal(err)
						}
						if !reflect.DeepEqual(w.wave, before) || w.Players[last.ID] != last || w.expeditionSize() != size {
							t.Fatal("reconnect changed wave/hero", seed, size, r.ID)
						}
						returns++
					}
					if i%2 == 1 && i+1 < len(r.Waves) {
						w.Tick += plan.Interval
						w.checkCombatEnd()
						if w.wave.Number != i+1 {
							t.Fatal("spawn while crowded", w.wave)
						}
						slices.SortFunc(live, func(a, b *Enemy) int {
							if a.ID < b.ID {
								return -1
							}
							if a.ID > b.ID {
								return 1
							}
							return 0
						})
						for _, e := range live[size:] {
							e.Dead = true
							e.HP = 0
						}
						w.Tick++
						w.checkCombatEnd()
						overlaps++
					} else {
						for _, e := range live {
							e.Dead = true
							e.HP = 0
						}
						w.Tick++
						w.checkCombatEnd()
						if i+1 < len(r.Waves) {
							if w.wave.Phase != p.WavePause || w.wave.NextTick != w.Tick+plan.Pause || r.State != d.RoomActive {
								t.Fatal("empty pause", w.wave)
							}
							if w.wave.NextTick > w.Tick+1 {
								w.Tick = w.wave.NextTick - 1
								w.checkCombatEnd()
								if w.wave.Number != i+1 {
									t.Fatal("early release", w.wave)
								}
							}
							w.Tick++
							w.checkCombatEnd()
							pauses++
						}
					}
				}
				for range 4 {
					w.Tick++
					w.checkCombatEnd()
				}
				gain := [3]float32{.15, .10, .07}[size-1] * p0.Resources.MaxHP
				if len(w.chests) != oldChest+1 || w.totals.Rooms != oldClear+1 || w.wave.Phase != p.WaveComplete || p0.Resources.Ordinary != 2 || p0.Resources.HP != 1+gain || r.State != d.RoomCleared {
					t.Fatal("settlement mismatch", seed, size, r.ID, w.wave, p0.Resources, len(w.chests), w.totals.Rooms, oldChest, oldClear)
				}
				for _, h := range hs {
					pays := 0
					for _, a := range h.pending {
						if a.Room == r.ID {
							pays++
						}
					}
					if pays != 1 {
						t.Fatal("personal settlement", pays, seed, size, r.ID, h.Class)
					}
				}
			}
		}
	}
	t.Logf("scripted: %d hordes; %d releases; %d empty/deadline pairs; %d crowded deadline/limited overlaps; %d mid-wave disconnect/rejoin; peak live by party %v; one chest, each personal receipt and one allowed recovery per room", rooms, waves, pauses, overlaps, returns, peak)
}
