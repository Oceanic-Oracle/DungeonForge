package config

import (
	p "dungeonforge/internal/protocol"
	"slices"
)

func RelicBonus(r *p.Relics, kind p.Relic) float32 {
	if r == nil || !slices.Contains(r.Slots[:], kind) {
		return 0
	}
	return float32(RelicPercent[kind][r.Best[kind]]) / 100
}

const (
	SpursDuration     = 2
	RelicUpgradeCost  = 3
	RelicGoldLimit    = 5
	RelicSilverLimit  = 12
	FangHealthPercent = 30
)

// Indexed by rank, including zero for an absent relic.
var RelicPercent = [p.RelicCount][4]int{
	p.Feather:   {0, 4, 7, 10},
	p.Cloak:     {0, 5, 9, 13},
	p.Sundial:   {0, 4, 7, 10},
	p.StoneSeal: {0, 20, 30, 40}, p.AmberVessel: {0, 10, 15, 20}, p.WindSpurs: {0, 10, 15, 20}, p.HunterTip: {0, 20, 30, 40},
	p.Fang: {0, 8, 14, 20},
}
