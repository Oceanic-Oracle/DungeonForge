package dungeon

import (
	"bytes"
	"dungeonforge/internal/protocol"
	"reflect"
	"testing"
)

func TestPublicMap(t *testing.T) {
	d := Standard()
	encode := func() ([]byte, [32]byte) {
		b, h, e := d.Public().Encode()
		if e != nil {
			t.Fatal(e)
		}
		return b, h
	}
	_, base := encode()
	for i := 0; i < 2; i++ {
		if i == 1 {
			d.Rooms[0].Bounds.Max.X++
			d.Corridors[0].Max.X += 1
			d.Doors["warrior_in"].Width = 5
			d.Doors["warrior_in"].Position.X = .5
			d.Doors["start_out"].Width = 5
			d.Doors["start_out"].Position.X = .5
			d.Props[0].Position.X += .13
		}
		data, h := encode()
		if i == 1 && base == h {
			t.Fatal("geometry ignored")
		}
		for _, key := range []string{"Spawns", "Offer", "Visited", "Closed", "Active", "State", "Elite"} {
			if bytes.Contains(data, []byte(key)) {
				t.Fatal(key)
			}
		}
		view, e := DecodeMap(data)
		if e != nil || !reflect.DeepEqual(view.Public(), d.Public()) {
			t.Fatal(e)
		}
		for _, p := range d.Props {
			for _, off := range []float32{0, .9, 1.3, 1.83} {
				v := p.Position.Add(protocol.Vec2{X: off})
				if view.CanOccupy(v, .55) != d.CanOccupy(v, .55) {
					t.Fatal(v)
				}
			}
		}
		doors := d.Doors
		d.Doors = map[string]*Door{}
		for id, g := range doors {
			d.Doors[id] = g
			g.Closed = false
		}
		for _, c := range d.Corridors {
			v := protocol.Vec2{X: c.Center().X, Y: c.Min.Y - 1}
			delta := protocol.Vec2{Y: 3}
			if d.Move(v, delta, .55) != view.Move(v, delta, .55) {
				t.Fatal(v)
			}
		}
		d.Rooms[0].Visited = false
		d.Fountains[0].Active = true
		if _, after := encode(); after != h {
			t.Fatal("unstable hash")
		}
		var frame bytes.Buffer
		if e := protocol.WriteMessage(&frame, protocol.Message{Kind: protocol.MessageMap, RunID: 1 << 63, Map: data}); e != nil {
			t.Fatal(e)
		}
		t.Logf("variant %d JSON %d framed %d", i, len(data), frame.Len())
	}
}
