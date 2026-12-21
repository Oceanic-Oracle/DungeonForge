package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"testing"
)

func TestCleaveSocket(t *testing.T) {
	for _, span := range []float32{math.Pi, 2 * math.Pi} {
		m := bladeMotion{start: -math.Pi / 2, span: span, attack: p.Area{Radius: 4.5}}
		for i := 0; i <= 12; i++ {
			age := m.duration() * float32(i) / 12
			yaw, _ := m.angles(age)
			hand, axis := m.grip(age)
			grip := rl.Transform{Translation: hand, Rotation: rl.QuaternionFromVector3ToVector3(v3(-1, 0, 0), axis)}
			world := rl.MatrixMultiply(socketMatrix(grip, v3(0, 0, 1), math.Pi/2), modelTransform(point3{}, v3(1, 1, 1), yaw))
			root, tip, edge := m.edge(age)
			if rl.Vector3Distance(root, rl.Vector3Transform(v3(0, .147, 0), world)) > .001 || rl.Vector3Distance(tip, rl.Vector3Transform(v3(0, 1.139, 0), world)) > .001 {
				t.Fatal("trail missed socket", tip, rl.Vector3Transform(v3(0, 1.139, 0), world))
			}
			if math.Abs(math.Hypot(float64(edge.X), float64(edge.Z))-4.5) > .001 {
				t.Fatal(edge)
			}
		}
	}
}
func TestVolleyTimeline(t *testing.T) {
	a := p.Area{Skill: p.Rain, CastTick: 30, VolleyCount: 10, Until: 6}
	if volleyTime(a, 10) != a.Until {
		t.Fatal(a)
	}
	f := skillFrame{}
	f.update(p.Snapshot{Tick: 178, Areas: []p.Area{a}})
	f.update(p.Snapshot{Tick: 180})
	f.update(p.Snapshot{Tick: 180})
	if len(f.landed) != 1 {
		t.Fatal(f.landed)
	}
	f.update(p.Snapshot{Tick: 181, RunID: 1})
	if len(f.landed) != 0 {
		t.Fatal("stale arrows")
	}
	h := p.PlayerState{AvatarStart: 30, AvatarUntil: 11}
	if heatLevel(h, 11) != 0 {
		t.Fatal("expired")
	}
	h.AvatarUntil++
	if heatLevel(h, 11) != 1 {
		t.Fatal("extension")
	}
	h.Dead = true
	if heatLevel(h, 11) != 0 {
		t.Fatal("dead")
	}
}

func TestArmorFireLifecycle(t *testing.T) {
	var f skillFrame
	h := p.PlayerState{ID: 1, Class: p.Guardian, AvatarStart: 30, AvatarUntil: 4, Velocity: p.Vec2{X: 4}}
	step := func(tick uint64) {
		f.update(p.Snapshot{Tick: tick, RunID: 1, Players: []p.PlayerState{h}})
	}
	step(60)
	step(62)
	wind := f.aura.wind.X
	if wind <= 0 || armorHeat(h, 1) != 0 || armorHeat(h, 2) != 1 || armorHeat(h, 4) != 0 {
		t.Fatal("timing")
	}
	h.Velocity = p.Vec2{}
	h.AvatarUntil = 8
	step(64)
	if f.aura.wind.X <= 0 || f.aura.wind.X >= wind || armorHeat(h, 4) != 1 {
		t.Fatal("extension or deceleration")
	}
	h.Dead = true
	step(65)
	if f.aura.owner != 0 || f.aura.wind.X != 0 {
		t.Fatal("death")
	}
	h.Dead = false
	h.Class = p.Ranger
	step(66)
	if f.aura.owner != 0 {
		t.Fatal("class change")
	}
}
