package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Isolated combat/passive tests intentionally bypass ordinary traversal;
// prepare the real unique predecessor explicitly as already cleared. This
// does not open a campaign seal by writing a door flag or alter production
// rewards. Actual route traversal has its own integration regressions.
func clearedBossApproachFixture(t *testing.T, w *World, arena *d.Room) {
	t.Helper()
	for _, edge := range w.Dungeon.Neighbors(arena.ID) {
		approach := w.Dungeon.Room(edge.To)
		if approach.Role == d.RoleAltar {
			continue
		}
		approach.Visited = true
		approach.State = d.RoomCleared
		w.Dungeon.SetRoomDoors(approach, false)
		w.Dungeon.SetCampaignBossLocks()
		// These older isolated final-room combat fixtures do not test
		// progression. Explicitly supply the already earned key in the
		// test only (including the historical King-in-final fixture).
		if arena.Role == d.RoleFinal {
			grantCryptKeyFixture(w)
		}
		if !w.Dungeon.CampaignBossReady(arena) {
			t.Fatal("cleared fixture approach could not unlock arena", arena.ID)
		}
		return
	}
	t.Fatal("missing fixture arena approach", arena.ID)
}
func grantCryptKeyFixture(w *World) {
	// Historical isolated combat/intro fixtures assume a completed
	// prerequisite; this helper is test-only. Real campaign/QUIC tests
	// exercise the genuine defeat, world drop and proximity pickup.
	if w.cryptKey == nil {
		room := w.Dungeon.Room("morgrave")
		if room != nil {
			w.cryptKey = &p.CryptKeyState{RoomID: room.ID, Position: room.Bounds.Center(), Collected: true, CollectTick: w.Tick}
		}
	}
	w.Dungeon.CollectCryptKey()
}
func clearedAltarGuardFixture(t *testing.T, w *World, altar *d.Room) {
	t.Helper()
	for _, edge := range w.Dungeon.Neighbors(altar.ID) {
		guard := w.Dungeon.Room(edge.To)
		if guard.Role == d.RoleMiniboss {
			clearedBossApproachFixture(t, w, guard)
		}
		guard.Visited = true
		guard.State = d.RoomCleared
		w.Dungeon.SetRoomDoors(guard, false)
		w.Dungeon.SetCampaignBossLocks()
		if !w.Dungeon.CampaignBossReady(altar) {
			t.Fatal("fixture guard did not release altar", altar.ID)
		}
		return
	}
	t.Fatal("missing fixture altar guard", altar.ID)
}

func TestCampaignBossSealsAndParty47a(t *testing.T) {
	generated, err := d.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []p.EnemyKind{p.Morgrave, p.Lich} {
		t.Run(string(kind), func(t *testing.T) {
			w := layoutWorld(t, 15, generated.Layout)
			if err := w.AddPlayer(1, "Guard", p.Guardian); err != nil {
				t.Fatal(err)
			}
			if err := w.AddPlayer(2, "Scout", p.Ranger); err != nil {
				t.Fatal(err)
			}
			var arena, approach, altar *d.Room
			var gate, altarGate *d.Door
			for _, r := range w.Dungeon.Rooms {
				if d.BossArenaTheme(r) == kind {
					arena = r
					break
				}
			}
			if arena == nil {
				t.Fatal("missing actual arena")
			}
			for _, edge := range w.Dungeon.Neighbors(arena.ID) {
				r := w.Dungeon.Room(edge.To)
				if r.Role == d.RoleAltar {
					altar = r
					altarGate = w.Dungeon.Doors[edge.Exit]
				} else {
					approach = r
					gate = w.Dungeon.Doors[edge.Exit]
				}
			}
			if approach == nil || gate == nil || !gate.BossSealed() || !gate.Blocked() || w.Dungeon.CampaignBossReady(arena) {
				t.Fatal("unsealed early entrance")
			}
			// An actual repeated walking/dash approach stops at solid
			// collision, never rubber-bands or starts a hidden boss.
			leader := w.Players[1]
			start := gate.Position.Sub(gate.Inward.Mul(2))
			leader.Position = start
			leader.RoomID = w.Dungeon.FindRoom(start)
			for i := 0; i < 30; i++ {
				leader.Position = w.moveHero(leader.Position, gate.Inward.Mul(.12))
			}
			stop := leader.Position
			if stop.Sub(gate.Position).Dot(gate.Inward) >= 0 || w.moveHero(stop, gate.Inward.Mul(.12)) != stop || !w.Dungeon.CanOccupy(stop, config.PlayerRadius) {
				t.Fatal("sealed wall leaked or rubber-banded", stop)
			}
			path := w.dashPath(stop, gate.Inward)
			if len(path) > 0 && path[len(path)-1].Sub(gate.Position).Dot(gate.Inward) >= 0 {
				t.Fatal("dash crossed a sealed door")
			}
			if w.Dungeon.LineClear(start, gate.Position.Add(gate.Inward.Mul(2))) {
				t.Fatal("projectile LOS crossed seal")
			}
			// Simulate a stale position from a saved connection, not an
			// allowed teleport command; server repairs before room activation.
			leader.Position = arena.Bounds.Center()
			leader.RoomID = arena.ID
			w.RemovePlayer(1)
			if err := w.AddPlayer(3, "Guard", p.Guardian); err != nil {
				t.Fatal(err)
			}
			leader = w.Players[3]
			if arena.Bounds.Contains(leader.Position) || w.king != nil || w.lich != nil {
				t.Fatal("reconnect bypassed boss seal")
			}
			if altar != nil {
				if !altarGate.BossSealed() || !altarGate.Blocked() || w.Dungeon.CampaignBossReady(altar) {
					t.Fatal("guarded altar exposed before victory")
				}
				leader.Position = altar.Bounds.Center()
				leader.RoomID = altar.ID
				if offer := w.awakeningFor(leader); offer != nil {
					t.Fatal("passive offered past unbroken knight seal", offer)
				}
				w.Step(config.FixedDelta)
				if altar.Bounds.Contains(leader.Position) || altar.Visited {
					t.Fatal("stale altar position was not repaired")
				}
			}
			// Completed but undiscovered rest rooms are not an entry token.
			approach.State = d.RoomCleared
			approach.Visited = false
			w.Dungeon.SetCampaignBossLocks()
			if !gate.BossSealed() {
				t.Fatal("unvisited predecessor unlocked boss")
			}
			approach.Visited = true
			w.Dungeon.SetCampaignBossLocks()
			if kind == p.Lich {
				if !gate.KeySealed() || !gate.Blocked() || w.Dungeon.CampaignBossReady(arena) {
					t.Fatal("cleared predecessor bypassed missing crypt key")
				}
				// Only this gate-layer fixture assumes an already collected
				// key; new campaign tests below use the genuine world drop.
				grantCryptKeyFixture(w)
			}
			if gate.BossSealed() || gate.Blocked() || !w.Dungeon.CampaignBossReady(arena) {
				t.Fatal("cleared actual predecessor did not open gate")
			}
			// Reward locks stay independent of the special seal.
			leader.Offer.Token = 901
			w.syncRewardLocks()
			if !gate.Blocked() || gate.BossSealed() {
				t.Fatal("reward lock confused with campaign seal")
			}
			leader.Offer.Token = 0
			w.syncRewardLocks()
			// Enter the real, safe threshold, gathering an ally from far
			// away. No premature aggro: arena starts only on actual entry.
			leader.Position = gate.Position.Add(gate.Inward.Mul(1.7))
			leader.RoomID = arena.ID
			w.Step(config.FixedDelta)
			if arena.State != d.RoomActive || !gate.Blocked() || !arena.Visited {
				t.Fatal("actual arena activation failed", arena.State)
			}
			for _, h := range w.Players {
				if h.RoomID != arena.ID || !w.Dungeon.CanOccupy(h.Position, config.PlayerRadius) || !w.clearOfDoors(h.Position, arena) {
					t.Fatal("party not safely gathered inside", h.ID, h.Position, h.RoomID)
				}
			}
			if kind == p.Morgrave {
				if w.king == nil || w.lich != nil || altarGate == nil || !altarGate.Blocked() {
					t.Fatal("wrong miniboss/guard state")
				}
				w.damageEnemy(w.king.boss, 999999, leader.ID)
				w.checkCombatEnd()
				if w.Victory || arena.State != d.RoomCleared || altarGate.Blocked() || !w.Dungeon.CampaignBossReady(altar) {
					t.Fatal("Morgrave victory did not release only the guarded altar")
				}
			} else if w.lich == nil || w.king != nil {
				t.Fatal("wrong final encounter")
			}
		})
	}
}
