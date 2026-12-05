package render

import (
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func namedAnimation(name string, frames int32) rl.ModelAnimation {
	clip := rl.ModelAnimation{FrameCount: frames}
	copy(clip.Name[:], name)
	return clip
}

func TestLocomotionMaskSupportsBothRigs(t *testing.T) {
	for _, name := range []string{"root", "hips", "upperleg.l", "Foot.L", "PoleTarget.R", "control-foot-roll.l"} {
		if !lowerBodyBone(name) {
			t.Errorf("bone %q should use the locomotion layer", name)
		}
	}
	for _, name := range []string{"chest", "hand.r", "Fist.R", "Head", "Cleric_Staff"} {
		if lowerBodyBone(name) {
			t.Errorf("bone %q should keep the attack animation", name)
		}
	}
}

func TestQuaterniusAnimationAliases(t *testing.T) {
	clips := map[string]rl.ModelAnimation{
		"idle":         namedAnimation("Idle", 1),
		"idle_weapon":  namedAnimation("Idle_Weapon", 2),
		"run":          namedAnimation("Run", 3),
		"run_weapon":   namedAnimation("Run_Weapon", 4),
		"run_holding":  namedAnimation("Run_Holding", 5),
		"death":        namedAnimation("Death", 6),
		"spell1":       namedAnimation("Spell1", 7),
		"sword_attack": namedAnimation("Sword_Attack", 8),
		"bow_shoot":    namedAnimation("Bow_Shoot", 9),
	}
	for _, test := range []struct {
		model, requested string
		want             int32
	}{
		{"cleric", "Idle", 2}, {"cleric", "Running_A", 3}, {"cleric", "Death_A", 6}, {"cleric", "Spellcast_Shoot", 7},
		{"guardian", "Running_A", 4}, {"guardian", "1H_Melee_Attack_Slice_Diagonal", 8},
		{"ranger", "Running_A", 5}, {"ranger", "2H_Ranged_Shoot", 9},
	} {
		clip, ok := actorAnimation(clips, test.model, test.requested)
		if !ok || clip.FrameCount != test.want {
			t.Fatalf("%s alias %q resolved to %+v, want marker %d", test.model, test.requested, clip, test.want)
		}
	}
}

func TestQuaterniusSkeletonAnimationAliases(t *testing.T) {
	clips := map[string]rl.ModelAnimation{
		"skeleton_idle":    namedAnimation("Skeleton_Idle", 10),
		"skeleton_running": namedAnimation("Skeleton_Running", 11),
		"skeleton_death":   namedAnimation("Skeleton_Death", 12),
		"skeleton_attack":  namedAnimation("Skeleton_Attack", 13),
	}
	for _, model := range []string{"skeleton_warrior", "skeleton_archer", "skeleton_cleric"} {
		for requested, want := range map[string]int32{
			"Idle": 10, "Running_A": 11, "Death_A": 12,
			"1H_Melee_Attack_Slice_Diagonal": 13, "1H_Ranged_Shoot": 13, "2H_Ranged_Shoot": 13,
			"Spellcast_Shoot": 13, "Spellcast_Summon": 13, "Throw": 13, "Interact": 13,
		} {
			clip, ok := actorAnimation(clips, model, requested)
			if !ok || clip.FrameCount != want {
				t.Errorf("%s alias %q resolved to %+v, want marker %d", model, requested, clip, want)
			}
		}
	}
}

func TestAttackAnimationsFitServerRecovery(t *testing.T) {
	for _, test := range []struct {
		model, clip string
		frames      int32
		want        float32
	}{
		{"guardian", "Sword_Attack", 61, 60.0 / 60 / .6},
		{"ranger", "Bow_Shoot", 65, 64.0 / 60 / .5},
		{"cleric", "Spell1", 73, 72.0 / 60 / .65},
		{"skeleton_warrior", "Skeleton_Attack", 59, 58.0 / 60 / .6},
		{"skeleton_archer", "Skeleton_Attack", 59, 58.0 / 60 / .5},
		{"skeleton_cleric", "Skeleton_Attack", 59, 58.0 / 60 / .65},
	} {
		rate := attackPlaybackRate(test.model, namedAnimation(test.clip, test.frames))
		if rate < test.want-.001 || rate > test.want+.001 {
			t.Fatalf("%s playback rate = %f, want %f", test.model, rate, test.want)
		}
	}
}
