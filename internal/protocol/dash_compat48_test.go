package protocol

import (
	"bytes"
	"encoding/gob"
	"reflect"
	"testing"
)

// Bend points are optional presentation data. Existing protocol-52 clients
// ignore them, and a new client accepts a straight route from an older host.
func TestDashBendsProtocol52Compatibility(t *testing.T) {
	type oldDash struct {
		Teleport  bool
		EntityID  EntityID
		From, To  Vec2
		StartTick uint64
	}
	type oldSnapshot struct {
		Tick   uint64
		Dashes []oldDash
	}
	const tick = uint64(123)
	route := DashEffect{EntityID: 5, StartTick: tick, From: Vec2{X: 1}, To: Vec2{X: 4, Y: 2}, Bends: []Vec2{{X: 3}, {X: 3, Y: 2}}}
	want := Snapshot{Tick: tick + 2, Dashes: []DashEffect{route, {EntityID: 8, Teleport: true, StartTick: tick, To: Vec2{Y: 4}}}}
	transfer := func(from, to any) {
		t.Helper()
		var b bytes.Buffer
		if err := gob.NewEncoder(&b).Encode(from); err != nil {
			t.Fatal(err)
		}
		if err := gob.NewDecoder(&b).Decode(to); err != nil {
			t.Fatal(err)
		}
	}
	var legacy oldSnapshot
	transfer(want, &legacy)
	if legacy.Tick != want.Tick || len(legacy.Dashes) != 2 || legacy.Dashes[0] != (oldDash{EntityID: 5, StartTick: tick, From: route.From, To: route.To}) || !legacy.Dashes[1].Teleport {
		t.Fatalf("legacy decode: %+v", legacy)
	}
	var newer Snapshot
	transfer(legacy, &newer)
	if len(newer.Dashes) != 2 || len(newer.Dashes[0].Bends) != 0 || newer.Dashes[0].To != route.To || !newer.Dashes[1].Teleport {
		t.Fatalf("modern decode: %+v", newer.Dashes)
	}
	raw, err := EncodeDatagram(Datagram{Snapshot: &want})
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeDatagram(raw)
	if err != nil || got.Snapshot == nil || !reflect.DeepEqual(got.Snapshot.Dashes, want.Dashes) {
		t.Fatalf("compressed snapshot route loss: %+v %v", got.Snapshot, err)
	}
	if Version < 53 {
		t.Fatal("solid columns and sloping passages require protocol 53 or later")
	}
}
