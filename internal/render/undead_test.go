package render

import (
	"testing"

	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestUndeadLegsKeepPlantedFootAndToeOffset(t *testing.T) {
	rig := undeadRig{legs: [2][4]int{{1, 2, 3, 4}, {5, 6, 7, 8}}}
	p := make([]rl.Transform, 9)
	for i, y := range []float32{1.24, .52, .29, .15, .03, .52, .29, .15, .03} {
		p[i].Translation.Y = y
	}
	p[6].Translation.Z = .1
	p[7].Translation.Y = .25
	p[8].Translation.Y = .13
	rig.stretch(p, 1)
	if p[0].Translation.Y < 1.7 || absDiff(p[3].Translation.Y, .15) > .0001 || absDiff(p[4].Translation.Y, .03) > .0001 {
		t.Fatal("stance moved grounded foot")
	}
	if p[6].Translation.Z <= .1 || absDiff(p[7].Translation.Y-p[8].Translation.Y, .12) > .0001 {
		t.Fatal("leg extension lost knee direction or toe offset")
	}
}

func absDiff(a, b float32) float32 { return max(a-b, b-a) }

func TestConsecutiveAttacksRestartOnlyOnce(t *testing.T) {
	pose := actorPose{}
	player := protocol.PlayerState{AttackPending: true, AttackDuration: .6, AttackStateLeft: .1}
	pose.syncAttack(player)
	pose.restart = false
	pose.syncAttack(player)
	if pose.restart {
		t.Fatal("shadow and color passes restarted same clip")
	}
	player.AttackStateLeft = .55
	pose.syncAttack(player)
	if !pose.restart {
		t.Fatal("missed next attack without idle snapshot")
	}
	player.Dead = true
	pose.syncAttack(player)
	if pose.restart || pose.attackDuration != 0 {
		t.Fatal("attack timer leaked into death")
	}
}

func TestSegmentFollowsBothEndpoints(t *testing.T) {
	a, b := rl.Vector3{X: 1, Y: 2}, rl.Vector3{Y: 3, Z: 2}
	matrix := segmentTransform(a, b, .12)
	for y, want := range map[float32]rl.Vector3{-.5: a, .5: b} {
		if got := rl.Vector3Transform(rl.Vector3{Y: y}, matrix); rl.Vector3Distance(got, want) > .0001 {
			t.Fatalf("endpoint %v, want %v", got, want)
		}
	}
}

func TestOriginalClipWhenAliasMissing(t *testing.T) {
	clips := map[string]rl.ModelAnimation{"idle": namedAnimation("Idle", 1), "running_a": namedAnimation("Running_A", 42)}
	if c, ok := actorAnimation(clips, "guardian", "Running_A"); !ok || c.FrameCount != 42 {
		t.Fatal("native movement clip was skipped")
	}
}
