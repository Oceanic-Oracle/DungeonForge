package dungeon

import (
	"math"
	"testing"

	p "dungeonforge/internal/protocol"
)

func TestGroundReach(t *testing.T) {
	d := &Dungeon{Rooms: []*Room{{ID: "arena", Bounds: Rect{Min: p.Vec2{X: -10, Y: -10}, Max: p.Vec2{X: 10, Y: 10}}}}, Doors: map[string]*Door{}}
	ray := func(y float32) float32 { return d.GroundReach("arena", p.Vec2{Y: y}, p.Vec2{X: 3}, 15) }
	near := func(got, want float32) {
		t.Helper()
		if math.Abs(float64(got-want)) > .003 {
			t.Fatalf("got %.6f want %.6f", got, want)
		}
	}
	near(ray(0), 10)
	near(ray(12), 0)
	d.Props = []Prop{{Position: p.Vec2{X: 3.055}, Half: p.Vec2{X: .005, Y: .8}, Yaw: .7}}
	near(ray(0), 3.055-.005/float32(math.Cos(.7))-.001)
	near(ray(2), 10)
	d.Props = []Prop{{Position: p.Vec2{X: 5}, Radius: .5}, {Position: p.Vec2{X: 3}, Radius: .8}}
	near(ray(0), 2.199)
	near(ray(.55), 3-float32(math.Sqrt(.8*.8-.55*.55))-.001)
	d.Doors["gate"] = &Door{Inward: p.Vec2{X: 1}, Position: p.Vec2{X: 1.75}, Width: 3, Closed: true}
	near(ray(0), 1.529)
	d.Doors["gate"].Closed = false
	near(ray(0), 2.199)
}
