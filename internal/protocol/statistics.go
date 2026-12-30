package protocol

// SkillStats counts health actually changed, after mitigation and caps.
type SkillStats struct {
	Casts, Kills             int
	Damage, Healing, Blocked float32
}

type HeroStats struct {
	ID    EntityID
	Name  string
	Class ClassID
	SkillStats
	BossDamage, Taken      float32
	Deaths, Relics, Mimics int
	Skills                 map[SkillID]SkillStats
}

// Only final snapshots contain these totals. Duration is fixed at the
// last simulation step even while the exit screen keeps receiving ticks.
type RunStats struct {
	Seconds, Rooms, Morgrave, Lich int
	Heroes                         []HeroStats
}
