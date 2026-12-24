package render

import (
	"math"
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
	for _, kind := range []protocol.EnemyKind{protocol.SkeletonWarrior, protocol.SkeletonArcher, protocol.SkeletonCleric, protocol.Spearman} {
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
	for _, want := range []uint8{1, 2, 3, 1, 1, 3} {
		p.SwordStep = want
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

func TestGuardianSwingRestartAndDeath(t *testing.T) {
	var pose actorPose
	p := protocol.PlayerState{Class: protocol.Guardian, AttackPending: true, AttackDuration: .7, AttackStateLeft: .28, SwordStep: 2}
	pose.syncAttack(p)
	pose.restart = false
	p.SwordStep = 3
	pose.syncAttack(p)
	if !pose.restart || pose.guardianSwing != 3 {
		t.Fatal("missed new step without an idle snapshot")
	}
	pose.restart = false
	pose.syncAttack(p)
	if pose.restart {
		t.Fatal("duplicate snapshot restarted the cut")
	}
	p.Dead = true
	pose.syncAttack(p)
	if pose.guardianSwing != 0 || pose.attackDuration != 0 || pose.restart {
		t.Fatal("death retained sword pose")
	}
}

func TestGuardianVoxelAim(t *testing.T) {
	for step := uint8(1); step <= 3; step++ {
		cut := swordArc(step, swordTempo(.6))
		hand, blade, right := cut.voxelSwordPose(math.Pi / 2)
		if hand.X < .65 || blade.X < .99 || math.Abs(float64(rl.Vector3DotProduct(blade, right))) > .001 {
			t.Fatalf("step %d: hand %v, blade %v, guard %v", step, hand, blade, right)
		}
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
	windup, follow := guard, guard
	r.swingPose(windup[:], 3, .38, false)
	r.swingPose(follow[:], 3, .75, false)
	for _, joint := range []int{r.hip, r.chest} {
		if windup[joint].Rotation.Y >= 0 || follow[joint].Rotation.Y <= 0 {
			t.Fatalf("joint %d did not turn into the sweep", joint)
		}
	}
	for _, swing := range []uint8{1, 2, 3} {
		for _, t0 := range []float32{0, .36, .50, .6, .70, .77, 1} {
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
			tip := rl.Vector3Add(pose[3].Translation, rl.Vector3Scale(blade, 1.139))
			if t0 == .50 || t0 == .70 {
				side := float32(1)
				if t0 == .50 {
					side = -1
				}
				if swing == 2 {
					side = -side
				}
				if tip.X*side < .65 {
					t.Fatalf("step %d tip at %g: %v", swing, t0, tip)
				}
			}
			if t0 == .6 && blade.Z < .99 {
				t.Fatalf("swing %d missed contact: %v", swing, blade)
			}
			if t0 == .36 || t0 == .77 {
				sign := float32(1)
				if t0 == .77 {
					sign = -1
				}
				if (swing == 1 && blade.Y*sign < .42) || (swing == 2 && blade.Y*sign > -.42) || (swing == 3 && (blade.X*sign > -.83 || blade.Y != 0)) {
					t.Fatalf("unexpected arc %d: %v", swing, blade)
				}
			}
		}
	}
}
