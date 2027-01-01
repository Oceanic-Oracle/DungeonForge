package config

import "dungeonforge/internal/protocol"

const (
	DangerPair         = 2
	DangerBoardCover   = 5
	DangerSupport      = 2
	DangerEliteDivisor = 2
	DangerTrait        = 3
	DangerWaveDivisor  = 4
	DangerMedium       = 7
	DangerHigh         = 16
)

func DangerBase(kind protocol.EnemyKind) (int, bool) {
	switch kind {
	case protocol.Morgrave:
		return DangerHigh, true
	case protocol.Lich:
		return DangerHigh * 2, true
	case protocol.BoneGolem:
		return 20, true // body and two full-health warriors
	case protocol.PossessedKnight:
		return 7, true
	case protocol.Shieldbearer, protocol.SkeletonWarrior:
		return 4, true
	case protocol.SkeletonArcher:
		return 5, true
	case protocol.Ghoul, protocol.Spirit, protocol.Spearman, protocol.Gargoyle, protocol.CaveSpider:
		return 5, true
	case protocol.SkeletonCleric:
		return 4, true
	case protocol.Necromancer:
		return 7, true
	case protocol.Mimic:
		return 10, true
	case protocol.BoneRat:
		return 1, true
	case protocol.ExplodingSkull:
		return 3, true
	}
	return 0, false
}
