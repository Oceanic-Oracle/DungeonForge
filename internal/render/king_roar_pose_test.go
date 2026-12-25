package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"testing"
)

func TestKingCryHoldsExactlyThroughStunThenRegrips(t *testing.T) {
	prep := protocol.KingState{ID: 99, Phase: 2, Action: protocol.Roar, Start: 100, End: 100 + config.KingRoarTicks}
	held := protocol.KingState{ID: 99, Phase: 2, Action: protocol.Recover, LastAction: protocol.Roar, Start: prep.End, End: prep.End + config.KingRoarRecover, Contact: prep.End}
	run := protocol.KingState{ID: 99, Phase: 2, Action: protocol.Pounce, Pass: 1, Start: held.End, End: held.End + 12}
	plant := plantedKing()
	if config.KingRoarRecover-config.KingStun != kingRoarPickupTicks {
		t.Fatal("roar/pickup timing drift")
	}
	if poseTime44(&prep, float64(prep.End)) != poseTime44(&held, float64(held.Start)) {
		t.Fatal("pose jump at stun impact")
	}
	if poseTime44(&held, float64(held.Start)+config.KingStun) != plant {
		t.Fatal("arms closed before stun expires")
	}
	if poseTime44(&held, float64(held.End)) != poseTime44(&run, float64(run.Start)) {
		t.Fatal("pickup ends in different beast pose")
	}
	for _, fps := range []float64{30, 60, 120, 144} {
		var peak float32
		for age := float64(0); age <= config.KingRoarRecover; age += 30 / fps {
			now := float64(held.Start) + age
			p := poseTime44(&held, now)
			if age <= config.KingStun {
				if p.grip != plant.grip || p.axis != plant.axis || p.edge != plant.edge || p.spread != 1 || p.socket != 0 || p.beast != 0 || p.along(kingBlade).Y > 0 {
					t.Fatal("moved planted weapon or closed arms during cry", fps, age, p)
				}
				peak = max(peak, p.cry)
				s := protocol.Snapshot{King: &held, Tick: held.Start, SwarmTick: now}
				mouth := rl.Vector3Scale(kingRoarMouthModel(s), morgraveScale)
				if mouth.Y < 1.6 || mouth.Y > 2.3 || math.Abs(float64(mouth.X)) > .12 || math.Abs(float64(mouth.Z)) > .95 {
					t.Fatal("roar emission detached from helmet", age, mouth)
				}
			}
			if p.spread > 0 && p.grip != plant.grip {
				t.Fatal("lifting before closing hands on sword", fps, age, p)
			}
			next := poseTime44(&held, now+.001)
			if rl.Vector3Distance(p.along(kingBlade), next.along(kingBlade)) > .004 || math.Abs(float64(p.spread-next.spread)) > .002 {
				t.Fatal("roar pickup jumped", fps, age)
			}
		}
		if peak < .95 {
			t.Fatal("cry did not visibly expand chest and raise helmet", fps, peak)
		}
	}
}
