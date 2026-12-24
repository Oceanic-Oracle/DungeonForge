package network

import (
	"reflect"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestMorgraveQUIC(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	host, peer := connect(p.Guardian), connect(p.Ranger)
	if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	pause(host, func(room *party) {
		w := room.world
		for _, r := range w.Dungeon.Rooms {
			if r.Role == dungeon.RoleFinal {
				w.Players[host.PlayerID()].Position = r.Bounds.Center()
				break
			}
		}
		w.Step(config.FixedDelta)
		for _, e := range w.Enemies {
			if e.Kind == p.Morgrave {
				e.HP = e.MaxHP * .3
			}
		}
	})
	roar := func(s p.Snapshot) bool { return s.King != nil && s.King.Action == p.Roar }
	first := waitSnapshot(t, host, roar)
	if first.King.End-first.King.Start != config.KingRoarTicks || first.King.Phase != 3 {
		t.Fatal(first.King)
	}
	peer.Close()
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 1 })
	back := connect(p.Ranger)
	for range 2 {
		snap := waitSnapshot(t, back, roar)
		if !reflect.DeepEqual(snap.King, first.King) {
			t.Fatal("changed lock", first.King, snap.King)
		}
	}
	stunned := waitSnapshot(t, back, func(s p.Snapshot) bool { return s.King != nil && s.King.LastAction == p.Roar })
	for _, hero := range stunned.Players {
		if !hero.Conditions.Active(p.Stun, stunned.Tick) {
			t.Fatal("missing stun", hero.ID)
		}
	}
}
