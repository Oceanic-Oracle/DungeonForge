package simulation

import (
	"os"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Opt-in paired room benchmark, also runnable in a v14 checkout.
// Same room IDs, party, level, opening cards and policy. Each trial starts
// at the first doorway with full resources, with no mid-fight interventions.
func TestMazeBalanceRooms(t *testing.T) {
	mode := os.Getenv("DF_BALANCE_ROOMS")
	if mode != "1" && mode != "late" {
		t.Skip("set DF_BALANCE_ROOMS=1 or late to run the room benchmark")
	}
	g, r, c := p.Guardian, p.Ranger, p.Cleric
	for _, party := range [][]p.ClassID{{g}, {r}, {c}, {g, r}, {g, c}, {r, c}, {g, r, c}} {
		var times, losses []float32
		var trials, falls, control, infected, timeout int
		for _, seed := range []int64{1, 6, 15, 23, 42, 99, 128, 201} {
			layout, err := dungeon.GenerateMaze(seed)
			if err != nil || layout.Fallback {
				t.Fatal(seed, err)
			}
			// One light, medium and two heavy encounters per seed when available.
			quota := map[dungeon.DangerBand]int{dungeon.Low: 1, dungeon.Medium: 1, dungeon.High: 2}
			// Stress the late roster with the same level-one policy. Use
			// unweighted graph distance, regardless of the path taken.
			early := map[p.RoomID]bool{}
			if mode == "late" {
				quota = map[dungeon.DangerBand]int{dungeon.High: 2}
				d := (*dungeon.Dungeon)(&layout.Layout)
				frontier := []p.RoomID{"m02"}
				early["m02"] = true
				for range 7 {
					var next []p.RoomID
					for _, id := range frontier {
						for _, e := range d.Neighbors(id) {
							if !early[e.To] {
								early[e.To] = true
								next = append(next, e.To)
							}
						}
					}
					frontier = next
				}
			}
			for _, room := range layout.Layout.Rooms[6:] {
				if early[room.ID] || room.Role != dungeon.RoleCombat || len(room.Waves) > 0 {
					continue
				}
				z, err := room.InitialDanger()
				if err != nil {
					t.Fatal(err)
				}
				if quota[z.Band] == 0 {
					continue
				}
				quota[z.Band]--
				trials++
				w, err := NewWorldWithLayout(seed, layout.Layout)
				if err != nil {
					t.Fatal(err)
				}
				w.EnableCampaignProgression()
				for i, k := range party {
					if err = w.AddPlayer(p.EntityID(i+1), string(k), k); err != nil {
						t.Fatal(err)
					}
				}
				arena := w.Dungeon.Room(room.ID)
				gate := w.Dungeon.RoomDoors(arena)[0]
				heroes := w.sortedPlayers()
				for _, h := range heroes {
					want := map[p.ClassID]p.SkillID{g: p.ShieldBash, r: p.HareTurn, c: p.Heal}[h.Class]
					for j, card := range h.Offer.Choices {
						if card.Skill == want {
							acceptDraft47(t, w, h, j+1)
							break
						}
					}
					if h.Skills[p.SlotE] != want {
						t.Fatal("missing starter", want)
					}
				}
				// A pending offer seals every idle room and pushes earlier
				// entrants back out. Finish the entire draft before staging.
				for i, h := range heroes {
					h.Position = gate.Position.Add(gate.Inward.Mul(1.5)).Add(gate.Inward.Perp().Mul(float32(i)*1.2 - float32(len(heroes)-1)*.6))
					h.RoomID = arena.ID
				}
				arena.Visited = true
				w.startRoom(arena)
				for _, h := range heroes {
					if w.Dungeon.FindRoom(h.Position) != arena.ID || !w.Dungeon.CanOccupy(h.Position, config.PlayerRadius) {
						t.Fatal("bad starting position", seed, room.ID, h.Class)
					}
				}
				bitten := false
				for w.Tick < 60*p.TickRate && !w.Defeat && arena.State == dungeon.RoomActive {
					for _, h := range heroes {
						if h.Dead {
							continue
						}
						if w.incapacitated(h) {
							control++
						}
						bitten = bitten || h.conditions.Active(p.Infection, w.Tick)
						driveMazeFight(t, w, h, arena)
					}
					w.Step(config.FixedDelta)
				}
				if bitten {
					infected++
				}
				if arena.State == dungeon.RoomCleared {
					times = append(times, w.Time)
				} else if !w.Defeat {
					timeout++
				}
				var loss float32
				for _, h := range heroes {
					if h.Dead {
						falls++
					}
					loss += 1 - h.Resources.HP/h.Resources.MaxHP
				}
				losses = append(losses, loss*100/float32(len(heroes)))
			}
		}
		if trials == 0 {
			t.Fatal("no matching encounters", party)
		}
		slices.Sort(losses)
		if len(times) == 0 {
			t.Logf("%v cleared=0/%d seconds=n/a netLoss%%(p50/p90)=%.1f/%.1f falls=%d bittenRooms=%d controlSec/hero/room=%.2f timeout=%d", party, trials, losses[trials/2], losses[9*trials/10], falls, infected, float32(control)/float32(p.TickRate*len(party)*trials), timeout)
			continue
		}
		slices.Sort(times)
		t.Logf("%v cleared=%d/%d seconds(p50/p90)=%.1f/%.1f netLoss%%(p50/p90)=%.1f/%.1f falls=%d bittenRooms=%d controlSec/hero/room=%.2f timeout=%d", party, len(times), trials, times[len(times)/2], times[9*len(times)/10], losses[trials/2], losses[9*trials/10], falls, infected, float32(control)/float32(p.TickRate*len(party)*trials), timeout)
	}
}

func driveMazeFight(t *testing.T, w *World, h *Player, room *dungeon.Room) {
	var target *Enemy
	best := float32(1e6)
	for _, e := range w.Enemies {
		if !e.targetable() {
			continue
		}
		score := e.Position.Distance(h.Position)
		if !w.Dungeon.LineClear(h.Position, e.Position) {
			score += 25
		}
		if e.Kind == p.SkeletonCleric {
			score -= 3
		}
		if target == nil || score < best || score == best && e.ID < target.ID {
			target, best = e, score
		}
	}
	if target == nil {
		return
	}
	dir := target.Position.Sub(h.Position).Normalize()
	dist := target.Position.Distance(h.Position)
	offset := h.Position.Sub(room.Bounds.Center())
	move := offset.Normalize().Perp().Add(offset.Normalize().Mul((5 - offset.Length()) * .65)).Normalize()
	if h.Class == p.Guardian {
		move = dir
		if dist < 1.6 {
			move = dir.Perp()
		}
	} else if dist > 12 || best > 20 {
		move = dir
	}
	if err := w.ApplyInput(h.ID, p.Input{Sequence: h.Input.Sequence + 1, Move: move, Aim: dir}); err != nil {
		t.Fatal(err)
	}
	if w.incapacitated(h) {
		return
	}
	if w.Tick%6 == 0 && h.Cooldowns[h.Skills[p.SlotE]] <= 0 && (h.Class == p.Cleric || dist < 3.2) {
		_ = w.ApplyAction(h.ID, p.Action{Kind: p.ActionAbility, Sequence: h.LastActionSequence + 1, Slot: p.SlotE, HasAim: true, AimPoint: target.Position})
	}
	if h.AttackCooldown <= 0 && (h.Class != p.Guardian || dist < 3.1) {
		_ = w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Sequence: h.LastActionSequence + 1})
	}
}
