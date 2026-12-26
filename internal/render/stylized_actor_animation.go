package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func (pose *actorPose) syncAttack(player protocol.PlayerState) {
	if player.Dead || player.Class != protocol.Guardian {
		pose.guardianSwing = 0
	}
	if !player.AttackPending || player.Dead || player.AttackDuration <= 0 {
		pose.attackLeft, pose.attackDuration, pose.restart = 0, 0, false
		return
	}
	// Consecutive attacks can arrive without an idle snapshot in between.
	newSwing := player.Class == protocol.Guardian && player.SwordStep != 0 && player.SwordStep != pose.guardianSwing
	if newSwing || pose.attackDuration == 0 || player.AttackStateLeft > pose.attackLeft+.001 {
		pose.restart = true
		if player.Class == protocol.Guardian {
			pose.guardianSwing = player.SwordStep
			if pose.guardianSwing == 0 {
				pose.guardianSwing = 1
			}
		}
	}
	pose.attackLeft, pose.attackDuration = player.AttackStateLeft, player.AttackDuration
}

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
	case "attack", "stun_attack", "lunge":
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
	case "throw_net", "recover_net":
		return "Throw", false
	case "place_trap":
		return "Throw", false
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

// Enemy snapshots carry an action name but no remaining time. Match the
// durations in simulation/enemies.go, simulation/cleric.go and ai/archer.go.
func enemyActionDuration(enemy protocol.EnemyState) float32 {
	if enemy.Dead {
		return 0
	}
	switch enemy.State {
	case "lunge":
		return config.LungeDuration
	case "stun_attack":
		return .85
	case "attack":
		return .65
	case "shoot":
		if enemy.Kind == protocol.SkeletonArcher {
			return .45
		}
		return .65
	case "heal":
		return .8
	case "throw_net", "recover_net":
		return config.NetWindup + config.NetRecovery
	case "place_trap":
		return config.ArcherTrapWindup
	}
	return 0
}

// Holy Fire is instant. Enter Spell1 at the release pose without
// delaying the projectile or changing the server's basic attack timer.
func clericCastPose(h protocol.PlayerState, tick uint64) protocol.PlayerState {
	if h.Class == protocol.Cleric && !h.Dead && h.HolyFireUntil > tick {
		h.AttackPending = true
		h.AttackDuration = .8
		h.AttackStateLeft = min(.4, float32(h.HolyFireUntil-tick)/protocol.TickRate)
	}
	return h
}
