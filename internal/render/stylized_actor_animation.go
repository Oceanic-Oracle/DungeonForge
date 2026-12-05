package render

import "dungeonforge/internal/protocol"

func playerAnimation(player protocol.PlayerState) (string, bool) {
	if player.Dead {
		return "Death_A", false
	}
	if player.AttackPending {
		switch player.Class {
		case protocol.Guardian:
			return "1H_Melee_Attack_Slice_Diagonal", false
		case protocol.Ranger:
			return "2H_Ranged_Shoot", false
		default:
			return "Spellcast_Shoot", false
		}
	}
	if player.Velocity.Length() > .1 {
		return "Running_A", true
	}
	return "Idle", true
}

func enemyAnimation(enemy protocol.EnemyState) (string, bool) {
	if enemy.Dead {
		return "Death_A", false
	}
	switch enemy.State {
	case "attack", "stun_attack":
		return "1H_Melee_Attack_Slice_Diagonal", false
	case "shoot":
		if enemy.Kind == protocol.SkeletonArcher {
			return "2H_Ranged_Shoot", false
		}
		if enemy.Kind == protocol.SkeletonCleric {
			return "Spellcast_Shoot", false
		}
		return "1H_Ranged_Shoot", false
	case "heal":
		return "Spellcast_Summon", false
	case "throw_net":
		return "Throw", false
	case "place_trap":
		return "Interact", false
	}
	if enemy.Velocity.Length() > .1 {
		return "Running_A", true
	}
	return "Idle", true
}

func enemyModelName(kind protocol.EnemyKind) string {
	switch kind {
	case protocol.SkeletonArcher:
		return "skeleton_archer"
	case protocol.SkeletonCleric:
		return "skeleton_cleric"
	default:
		return "skeleton_warrior"
	}
}
