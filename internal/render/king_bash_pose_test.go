package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"testing"
)

func TestKingBashUsesAuthoritativeFistAndTrailingSword(t *testing.T) {
	k := protocol.KingState{Action: protocol.KingBash, Phase: 1, Start: 100, End: 100 + config.KingBashTicks}
	at := func(age float64) protocol.Snapshot {
		whole := uint64(age)
		return protocol.Snapshot{King: &k, Tick: k.Start + whole, FrameOffset: float32(age-float64(whole)) / protocol.TickRate}
	}
	wind, hit := kingPose(at(12)), kingPose(at(config.KingBashTicks))
	socket := kingBashHand(at(config.KingBashTicks))
	world := rl.Vector3Scale(socket, morgraveScale)
	want := config.KingBashFist()
	if (protocol.Vec2{X: world.X, Y: world.Z}).Distance(want) > .00001 || world.Y < 1 || world.Y > 1.5 {
		t.Fatal("visible fist misses registered socket", world, want)
	}
	if wind.bashHand.Z >= 0 || wind.twist < .4 || hit.bashHand.Z < 1.8 || hit.twist >= -.35 || hit.bashPalm.Z > -.95 || hit.socket != 0 || hit.free != 1 {
		t.Fatal("missing heavy loaded free hand or contact", wind, hit)
	}
	for _, fps := range []float64{30, 60, 120, 144} {
		for age := float64(0); age <= config.KingBashTicks; age += 30 / fps {
			s := at(age)
			p := kingPose(s)
			if rl.Vector3LengthSqr(p.axis) < .999 || p.along(kingBlade).Y < -.00001 {
				t.Fatal("invalid weapon frame in bash", fps, age, p)
			}
			if age >= 12 && (p.along(kingBlade).Y < .1 || p.along(kingBlade).Z > -1.7) {
				t.Fatal("trailing sword should lift clear during fist strike")
			}
			next := kingPose(at(age + .001))
			if rl.Vector3Distance(p.along(kingBlade), next.along(kingBlade)) > .004 || rl.Vector3Distance(kingBashHand(s), kingBashHand(at(age+.001))) > .004 {
				t.Fatal("uncontinuous weapon or free hand", fps, age)
			}
		}
	}
	// The last four ticks alone deliver over a metre of physical forward
	// travel rather than a stationary fist with an invisible hit sector.
	if (hit.bashHand.Z-wind.bashHand.Z)*morgraveScale < 1.1 {
		t.Fatal("weak nonphysical bash")
	}
}
func TestKingBashTransitionsAndInterruption(t *testing.T) {
	chain := []protocol.KingState{
		{Phase: 1, Action: protocol.Sweep, Start: 80, End: 80 + config.KingSweepTicks, SwingSide: 1},
		{Phase: 1, Action: protocol.Recover, Start: 90, End: 90 + config.KingRecovery, Contact: 90, LastAction: protocol.Sweep, SwingSide: 1},
		{Phase: 1, Action: protocol.Approach, Start: 99, End: 100, Contact: 90, LastAction: protocol.Sweep, SwingSide: 1},
		{Phase: 1, Action: protocol.KingBash, Start: 100, End: 100 + config.KingBashTicks, Contact: 90, LastAction: protocol.Sweep, SwingSide: 1},
		{Phase: 1, Action: protocol.Recover, Start: 116, End: 116 + config.KingBashRecovery, Contact: 116, LastAction: protocol.KingBash, SwingSide: 1},
		{Phase: 1, Action: protocol.Approach, Start: 140, End: 141, Contact: 116, LastAction: protocol.KingBash, SwingSide: 1},
		{Phase: 1, Action: protocol.Sweep, Start: 141, End: 141 + config.KingSweepTicks, Contact: 116, LastAction: protocol.KingBash, SwingSide: -1},
	}
	check := func(a, b royalPose, tag string) {
		t.Helper()
		if rl.Vector3Distance(a.grip, b.grip) > .0001 || rl.Vector3Distance(a.along(kingBlade), b.along(kingBlade)) > .0001 || rl.Vector3Distance(a.edge, b.edge) > .0001 || a.bash != b.bash || rl.Vector3Distance(a.bashHand, b.bashHand) > .0001 {
			t.Fatalf("weapon/fist jump %s %+v %+v", tag, a, b)
		}
	}
	for i, k := range chain {
		if i > 0 {
			check(poseTime44(&chain[i-1], float64(k.Start)), poseTime44(&k, float64(k.Start)), string(k.Action))
		}
		if k.Action != protocol.KingBash && k.LastAction != protocol.KingBash {
			continue
		}
		for tick := k.Start; tick < k.End; tick++ {
			src := protocol.KingInterrupted{Action: k.Action, LastAction: k.LastAction, Start: k.Start, End: k.End, Contact: k.Contact, SwingSide: k.SwingSide}
			cry := protocol.KingState{Action: protocol.Roar, Phase: 2, Start: tick, End: tick + config.KingRoarTicks, Interrupted: &src}
			check(poseTime44(&k, float64(tick)), poseTime44(&cry, float64(tick)), "threshold interruption")
		}
	}
}
