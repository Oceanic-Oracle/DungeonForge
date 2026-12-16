package render

import (
	"testing"

	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestDeadActorsPlayFullDeathAnimation(t *testing.T) {
	for _, class := range []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric} {
		clip, loop := playerAnimation(protocol.PlayerState{Class: class, Dead: true})
		if clip != "Death_A" || loop {
			t.Fatalf("%s death clip=%q loop=%v", class, clip, loop)
		}
	}
	for _, kind := range []protocol.EnemyKind{protocol.SkeletonWarrior, protocol.SkeletonArcher, protocol.SkeletonCleric} {
		clip, loop := enemyAnimation(protocol.EnemyState{Kind: kind, Dead: true})
		if clip != "Death_A" || loop {
			t.Fatalf("%s death clip=%q loop=%v", kind, clip, loop)
		}
	}
}

func TestSkeletonArcherUsesTwoHandedCrossbowAnimation(t *testing.T) {
	clip, loop := enemyAnimation(protocol.EnemyState{Kind: protocol.SkeletonArcher, State: "shoot"})
	if clip != "2H_Ranged_Shoot" || loop {
		t.Fatalf("archer shoot clip=%q loop=%v", clip, loop)
	}
	clip, loop = enemyAnimation(protocol.EnemyState{Kind: protocol.SkeletonCleric, State: "shoot"})
	if clip != "Spellcast_Shoot" || loop {
		t.Fatalf("skeleton cleric shoot clip=%q loop=%v", clip, loop)
	}
}

func TestPlayerRunsDuringCooldownAfterAttackRecovery(t *testing.T) {
	player := protocol.PlayerState{Class: protocol.Guardian, AttackPending: true, Velocity: protocol.Vec2{Y: 1}}
	clip, loop := playerAnimation(player)
	if clip != "1H_Melee_Attack_Slice_Diagonal" || loop {
		t.Fatalf("pending attack clip=%q loop=%v", clip, loop)
	}
	player.AttackPending = false
	player.AttackCooldown = .3
	clip, loop = playerAnimation(player)
	if clip != "Running_A" || !loop {
		t.Fatalf("post-attack movement clip=%q loop=%v", clip, loop)
	}
}

func TestGuardianSwingSequence(t *testing.T) {
	var pose actorPose
	p := protocol.PlayerState{Class: protocol.Guardian, AttackPending: true, AttackDuration: .6, AttackStateLeft: .5}
	for _, want := range []uint8{1, 2, 3, 1} {
		pose.syncAttack(p)
		pose.syncAttack(p)
		if pose.guardianSwing != want {
			t.Fatalf("swing %d, want %d", pose.guardianSwing, want)
		}
		p.AttackPending = false
		pose.syncAttack(p)
		p.AttackPending = true
	}
}

func TestGuardianSwingMotion(t *testing.T) {
	r := cryptRig{hip: 0, chest: 1, head: 2, grip: 3,
		arms: [2][3]int{{4, 5, 6}, {7, 8, 9}}, legs: [2][3]int{{10, 11, 12}, {13, 14, 15}}}
	var guard [16]rl.Transform
	for i := range guard {
		guard[i].Rotation.W = 1
	}
	guard[4].Translation = v3(.25, .8, 0)
	guard[7].Translation = v3(-.25, .8, 0)
	guard[3].Translation = v3(-.25, .5, 1)
	for _, swing := range []uint8{2, 3} {
		for _, t0 := range []float32{0, .36, .6, 1} {
			pose := guard
			r.swingPose(pose[:], swing, t0, true)
			if (t0 == 0 || t0 == 1) && pose != guard {
				t.Fatal("swing does not start and finish in guard")
			}
			for _, i := range []int{0, 10, 11, 12, 13, 14, 15} {
				if pose[i] != guard[i] {
					t.Fatalf("swing %d moved running joint %d", swing, i)
				}
			}
			blade := rl.Vector3RotateByQuaternion(v3(-1, 0, 0), pose[3].Rotation)
			if t0 == .6 && blade.Z < .99 {
				t.Fatalf("swing %d missed contact: %v", swing, blade)
			}
			if t0 == .36 && ((swing == 2 && blade.X > -.9) || (swing == 3 && blade.Y < .75)) {
				t.Fatalf("unexpected windup %d: %v", swing, blade)
			}
		}
	}
}
