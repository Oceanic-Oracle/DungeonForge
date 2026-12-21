package simulation

import (
	"bytes"
	"reflect"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
)

func TestOpeningDanger(t *testing.T) {
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	for name, l := range map[string]dungeon.Layout{"graph": dungeon.GraphLayout(), "maze": g.Layout} {
		t.Run(name, func(t *testing.T) {
			w := layoutWorld(t, 15, l)
			if err := w.AddPlayer(1, "Tester", protocol.Ranger); err != nil {
				t.Fatal(err)
			}
			p, d := w.Players[1], w.Dungeon
			data, hash, err := d.Public().Encode()
			if err != nil {
				t.Fatal(err)
			}
			client, err := dungeon.DecodeMap(data)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range client.Rooms {
				if len(r.Spawns)+len(r.Waves) != 0 {
					t.Fatal("plan on client", r.ID)
				}
			}
			short, long, err := d.OpeningPaths()
			if err != nil {
				t.Fatal(err)
			}
			heavy := short[0]
			initial, err := heavy.InitialDanger()
			if err != nil || initial.Score != 21 {
				t.Fatal(initial, err)
			}
			for _, r := range long {
				x, err := r.InitialDanger()
				if err != nil || x.Score < 1 || x.Score >= initial.Score || x.Band != dungeon.Low {
					t.Fatal(r.ID, x, err)
				}
			}
			check := func(r *dungeon.Room, state string) {
				t.Helper()
				got, err := r.InitialDanger()
				if err != nil || !reflect.DeepEqual(got, initial) || r.State != state {
					t.Fatal(got, r.State, err)
				}
			}
			check(heavy, dungeon.RoomIdle)
			var spring *dungeon.Room
			for _, e := range d.Neighbors(heavy.ID) {
				if r := d.Room(e.To); r.Role == dungeon.RoleRest {
					spring = r
				}
			}
			if spring == nil {
				t.Fatal("missing spring")
			}
			for _, e := range d.Neighbors(p.RoomID) {
				if e.To == heavy.ID {
					gate := d.Doors[e.Entry]
					walkGraphHero(t, w, p, gate.Position.Add(gate.Inward.Mul(1.2)))
				}
			}
			check(heavy, dungeon.RoomActive)
			for _, e := range w.Enemies {
				w.damageEnemy(e, 10000, p.ID)
				check(heavy, dungeon.RoomActive)
			}
			w.Step(config.FixedDelta)
			check(heavy, dungeon.RoomCleared)
			mazeCross(t, w, p, spring)
			if err := w.ActivateFountain(1); err != nil {
				t.Fatal(err)
			}
			chooseFirstReward(t, w, p)
			mazeCross(t, w, p, heavy)
			check(heavy, dungeon.RoomCleared)
			other := layoutWorld(t, 15, l)
			check(other.Dungeon.Room(heavy.ID), dungeon.RoomIdle)
			snapshot := w.Snapshot()
			chart := view.Discover(client, snapshot, p.ID)
			for _, r := range d.Rooms {
				if r.Combat() {
					r.Spawns = nil
					r.Waves = []dungeon.Wave{{Kinds: []protocol.EnemyKind{protocol.BoneRat}}}
				}
			}
			check(other.Dungeon.Room(heavy.ID), dungeon.RoomIdle)
			after, h, err := d.Public().Encode()
			if err != nil || hash != h || !bytes.Equal(data, after) || !reflect.DeepEqual(chart, view.Discover(d, snapshot, p.ID)) {
				t.Fatal("private plans changed public data", err)
			}
		})
	}
}
