package render

import (
	"testing"

	"dungeonforge/internal/protocol"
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
