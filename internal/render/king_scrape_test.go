package render

import (
	"math"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestKingScrapeFollowsMovingPoint(t *testing.T) {
	k := p.KingState{ID: 9, Phase: 1, Action: p.Approach, Direction: p.Vec2{X: 1}}
	e := p.EnemyState{ID: 9, Kind: p.Morgrave, Position: p.Vec2{X: 4, Y: 2}, Velocity: k.Direction.Mul(config.KingSpeed)}
	s := p.Snapshot{King: &k, Tick: 150, SwarmTick: 120.5, Enemies: []p.EnemyState{e}}
	f := kingScrapeFrame(s)
	if f.speed != 1 || f.time != float32(120.5)/p.TickRate || f.point.X >= e.Position.X-1 {
		t.Fatal("wrong speed, clock or contact", f)
	}
	for step := float32(0); step < 6.28; step += .1 {
		pose := kingWalkSway(kingPose(s), step, 1)
		tip := pose.along(kingBlade)
		want := e.Position.Add(p.Vec2{X: tip.Z, Y: -tip.X}.Mul(morgraveScale))
		if f.point.Distance(want) > .00001 {
			t.Fatal("scrape detached from visible blade", step, f.point, want)
		}
	}
	var b kingWakeFX
	b.scrapeSparks(f, rl.Camera3D{Position: v3(6, 4, 3)})
	if b.count <= 24 || b.count > kingWakeVertices {
		t.Fatal("missing or overflowing spark spray", b.count)
	}
	for i := 0; i < b.count; i++ {
		if b.xyz[3*i+1] < 0 {
			t.Fatal("spark below floor", i)
		}
	}
	silent := func(reason string) {
		t.Helper()
		if got := kingScrapeFrame(s); got != (kingScrape{}) {
			t.Fatal(reason, got)
		}
	}
	s.Enemies[0].Velocity = p.Vec2{}
	silent("stationary")
	s.Enemies[0] = e
	s.Enemies[0].Dead = true
	silent("dead")
	s.Enemies[0] = e
	k.Phase = 2
	silent("phase two")
	k.Phase, k.Action = 1, p.Sweep
	silent("attack")
	k.Action, k.LastAction, k.Contact = p.Approach, p.Sweep, 115
	silent("still lowering blade on buffered clock")
}

func TestKingScrapePCM(t *testing.T) {
	pcm := effectPCM(scrapeCue, roomSamples{})
	if len(pcm) < sampleRate || pcm[0] != 0 || pcm[len(pcm)-1] != 0 {
		t.Fatal("short or abrupt scrape")
	}
	for start := 0; start < len(pcm); start += sampleRate / 10 {
		var energy float64
		for _, x := range pcm[start:min(len(pcm), start+sampleRate/10)] {
			if math.IsNaN(float64(x)) || x <= -1 || x >= 1 {
				t.Fatal("invalid scrape sample", x)
			}
			energy += float64(x * x)
		}
		if energy < 1 {
			t.Fatal("silent interval", start)
		}
	}
}
